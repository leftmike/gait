package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func mkdirs(t *testing.T, dirs ...string) {
	t.Helper()
	for _, dir := range dirs {
		err := os.MkdirAll(dir, 0755)
		if err != nil {
			t.Fatal(err)
		}
	}
}

func writeFile(t *testing.T, path, s string) {
	t.Helper()
	mkdirs(t, filepath.Dir(path))
	err := os.WriteFile(path, []byte(s), 0644)
	if err != nil {
		t.Fatal(err)
	}
}

func makeGitDir(t *testing.T, dir string) {
	t.Helper()
	mkdirs(t, filepath.Join(dir, "objects"), filepath.Join(dir, "refs"))
	writeFile(t, filepath.Join(dir, "HEAD"), "ref: refs/heads/main\n")
}

func TestIsGitDir(t *testing.T) {
	tmp := t.TempDir()

	full := filepath.Join(tmp, "full")
	makeGitDir(t, full)

	noHead := filepath.Join(tmp, "no-head")
	mkdirs(t, filepath.Join(noHead, "objects"), filepath.Join(noHead, "refs"))

	noObjects := filepath.Join(tmp, "no-objects")
	mkdirs(t, filepath.Join(noObjects, "refs"))
	writeFile(t, filepath.Join(noObjects, "HEAD"), "ref: refs/heads/main\n")

	noRefs := filepath.Join(tmp, "no-refs")
	mkdirs(t, filepath.Join(noRefs, "objects"))
	writeFile(t, filepath.Join(noRefs, "HEAD"), "ref: refs/heads/main\n")

	relCommon := filepath.Join(full, "worktrees", "rel")
	writeFile(t, filepath.Join(relCommon, "HEAD"), "ref: refs/heads/feature\n")
	writeFile(t, filepath.Join(relCommon, "commondir"), "../..\n")

	absCommon := filepath.Join(full, "worktrees", "abs")
	writeFile(t, filepath.Join(absCommon, "HEAD"), "ref: refs/heads/feature\n")
	writeFile(t, filepath.Join(absCommon, "commondir"), full+"\n")

	badCommon := filepath.Join(full, "worktrees", "bad")
	writeFile(t, filepath.Join(badCommon, "HEAD"), "ref: refs/heads/feature\n")
	writeFile(t, filepath.Join(badCommon, "commondir"), "../missing\n")

	cases := []struct {
		dir string
		ok  bool
	}{
		{dir: full, ok: true},
		{dir: noHead},
		{dir: noObjects},
		{dir: noRefs},
		{dir: relCommon, ok: true},
		{dir: absCommon, ok: true},
		{dir: badCommon},
		{dir: filepath.Join(tmp, "missing")},
	}

	for _, c := range cases {
		ok := isGitDir(c.dir)
		if ok != c.ok {
			t.Errorf("isGitDir(%s): got %v want %v", c.dir, ok, c.ok)
		}
	}
}

func TestIsDotGit(t *testing.T) {
	tmp := t.TempDir()

	makeGitDir(t, filepath.Join(tmp, "repo", ".git"))

	mkdirs(t, filepath.Join(tmp, "empty", ".git"))

	wtGitDir := filepath.Join(tmp, "repo", ".git", "worktrees", "wt")
	writeFile(t, filepath.Join(wtGitDir, "HEAD"), "ref: refs/heads/feature\n")
	writeFile(t, filepath.Join(wtGitDir, "commondir"), "../..\n")

	writeFile(t, filepath.Join(tmp, "abs", ".git"), "gitdir: "+wtGitDir+"\n")
	writeFile(t, filepath.Join(tmp, "rel", ".git"), "gitdir: ../repo/.git/worktrees/wt\n")
	writeFile(t, filepath.Join(tmp, "no-prefix", ".git"), wtGitDir+"\n")
	writeFile(t, filepath.Join(tmp, "dangling", ".git"), "gitdir: ../nowhere\n")

	cases := []struct {
		name string
		ok   bool
	}{
		{name: "repo", ok: true},
		{name: "empty"},
		{name: "abs", ok: true},
		{name: "rel", ok: true},
		{name: "no-prefix"},
		{name: "dangling"},
		{name: "missing"},
	}

	for _, c := range cases {
		ok := isDotGit(filepath.Join(tmp, c.name, ".git"))
		if ok != c.ok {
			t.Errorf("isDotGit(%s): got %v want %v", c.name, ok, c.ok)
		}
	}
}

func TestGitRootDir(t *testing.T) {
	tmp := t.TempDir()

	repo := filepath.Join(tmp, "repo")
	makeGitDir(t, filepath.Join(repo, ".git"))
	mkdirs(t, filepath.Join(repo, "a", "b", "c"))

	nested := filepath.Join(repo, "a", "nested")
	makeGitDir(t, filepath.Join(nested, ".git"))
	mkdirs(t, filepath.Join(nested, "d"))

	wt := filepath.Join(tmp, "wt")
	wtGitDir := filepath.Join(repo, ".git", "worktrees", "wt")
	writeFile(t, filepath.Join(wtGitDir, "HEAD"), "ref: refs/heads/feature\n")
	writeFile(t, filepath.Join(wtGitDir, "commondir"), "../..\n")
	writeFile(t, filepath.Join(wt, ".git"), "gitdir: "+wtGitDir+"\n")
	mkdirs(t, filepath.Join(wt, "sub"))

	outside := filepath.Join(tmp, "outside", "x")
	mkdirs(t, outside)
	above := gitRootDir(tmp)

	cases := []struct {
		dir  string
		root string
	}{
		{dir: repo, root: repo},
		{dir: filepath.Join(repo, "a", "b", "c"), root: repo},
		{dir: nested, root: nested},
		{dir: filepath.Join(nested, "d"), root: nested},
		{dir: wt, root: wt},
		{dir: filepath.Join(wt, "sub"), root: wt},
		{dir: outside, root: above},
	}

	for _, c := range cases {
		root := gitRootDir(c.dir)
		if root != c.root {
			t.Errorf("gitRootDir(%s): got %q want %q", c.dir, root, c.root)
		}
	}
}

func TestMakeInitialContext(t *testing.T) {
	tmp, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	repo := filepath.Join(tmp, "repo")
	makeGitDir(t, filepath.Join(repo, ".git"))
	sub := filepath.Join(repo, "sub")
	mkdirs(t, sub)

	t.Setenv("SHELL", "/usr/bin/zsh")
	date := time.Now().Format("2006-01-02")

	t.Chdir(sub)
	s, _, err := initialize(initialContext)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(s, "<context>\n<environment>\n") ||
		!strings.Contains(s, "\n</environment>\n") ||
		!strings.HasSuffix(s, "\n</context>") {
		t.Errorf("initialize: missing context or environment tags: %q", s)
	}
	for _, want := range []string{
		"cwd: " + sub + "\n",
		"\nos: ",
		"shell: zsh (commands run in bash -lc)\n",
		"date: " + date + "\n",
		"git repository: " + repo + "\n",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("initialize: %q not in %q", want, s)
		}
	}

	os.Unsetenv("SHELL")
	s, _, err = initialize(initialContext)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(s, "shell: sh (commands run in bash -lc)\n") {
		t.Errorf("initialize: default shell not in %q", s)
	}

	if gitRootDir(tmp) == "" {
		t.Chdir(tmp)
		s, _, err = initialize(initialContext)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(s, "git repository:") {
			t.Errorf("initialize: unexpected git repository in %q", s)
		}
	}
}

func writeSkill(t *testing.T, dir, name, desc string, noModel bool) {
	t.Helper()
	s := fmt.Sprintf("---\nname: %s\ndescription: %s\n", name, desc)
	if noModel {
		s += "disable-model-invocation: true\n"
	}
	writeFile(t, filepath.Join(dir, name, "SKILL.md"), s+"---\n# "+name+"\n")
}

func TestInitialContextSkills(t *testing.T) {
	tmp, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	home := filepath.Join(tmp, "home")
	repo := filepath.Join(tmp, "repo")
	sub := filepath.Join(repo, "sub")
	makeGitDir(t, filepath.Join(repo, ".git"))
	mkdirs(t, home, sub)
	t.Setenv("HOME", home)

	homeSkills := filepath.Join(home, ".gait", "skills")
	repoAgents := filepath.Join(repo, ".agents", "skills")
	repoGait := filepath.Join(repo, ".gait", "skills")
	subGait := filepath.Join(sub, ".gait", "skills")

	writeSkill(t, homeSkills, "user-skill", "from home", false)
	writeSkill(t, homeSkills, "shared", "from home", false)
	writeSkill(t, repoAgents, "agents-skill", "from repo agents", false)
	writeSkill(t, repoGait, "hidden", "not for the model", true)
	writeSkill(t, repoGait, "shared", "from repo gait", false)
	writeSkill(t, subGait, "sub-skill", "from sub <gait>", false)
	writeFile(t, filepath.Join(repoGait, "broken", "SKILL.md"), "no frontmatter\n")

	t.Chdir(sub)
	s, skills, err := initialize(initialContext)
	if err != nil {
		t.Fatal(err)
	}

	want := `
<skills>
Instructions the person keeps for particular kinds of task, one file each. Read a file when your task matches its description.
- user-skill: from home (` + filepath.Join(homeSkills, "user-skill") + `)
- agents-skill: from repo agents (` + filepath.Join(repoAgents, "agents-skill") + `)
- shared: from repo gait (` + filepath.Join(repoGait, "shared") + `)
- sub-skill: from sub <gait> (` + filepath.Join(subGait, "sub-skill") + `)
</skills>
</context>`
	if !strings.HasSuffix(s, want) {
		t.Errorf("initialize: got %q\nwant suffix %q", s, want)
	}

	var names []string
	for _, sk := range skills {
		names = append(names, sk.name)
	}
	wantNames := []string{"user-skill", "agents-skill", "hidden", "shared", "sub-skill"}
	if !slices.Equal(names, wantNames) {
		t.Errorf("initialize: skills got %v want %v", names, wantNames)
	}

	t.Chdir(repo)
	s, _, err = initialize(initialContext)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(s, "sub-skill") {
		t.Errorf("initialize: unexpected sub-skill in %q", s)
	}

	os.RemoveAll(homeSkills)
	os.RemoveAll(filepath.Join(repo, ".agents"))
	os.RemoveAll(filepath.Join(repoGait, "shared"))
	s, skills, err = initialize(initialContext)
	if err != nil {
		t.Fatal(err)
	}
	if len(skills) != 1 || skills[0].name != "hidden" {
		t.Errorf("initialize: skills got %v want [hidden]", skills)
	}
	if strings.Contains(s, "<skills>") {
		t.Errorf("initialize: unexpected skills in %q", s)
	}
}

func TestInitialContextInstructions(t *testing.T) {
	tmp, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	home := filepath.Join(tmp, "home")
	repo := filepath.Join(tmp, "repo")
	a := filepath.Join(repo, "a")
	b := filepath.Join(a, "b")
	makeGitDir(t, filepath.Join(repo, ".git"))
	mkdirs(t, home, b)
	t.Setenv("HOME", home)

	writeFile(t, filepath.Join(tmp, "AGENTS.md"), "above repo\n")
	writeFile(t, filepath.Join(home, ".gait", "CLAUDE.md"), "user claude\n")
	writeFile(t, filepath.Join(repo, "AGENTS.md"), "repo agents\n")
	writeFile(t, filepath.Join(repo, "CLAUDE.md"), "repo claude\n")
	writeFile(t, filepath.Join(b, "CLAUDE.md"), "\n\n  b claude\nline two  \n\n")

	t.Chdir(b)
	s, _, err := initialize(initialContext)
	if err != nil {
		t.Fatal(err)
	}

	want := `</environment>
<user_instructions path="` + filepath.Join(home, ".gait", "CLAUDE.md") + `">
user claude
</user_instructions>
<project_instructions path="` + filepath.Join(repo, "AGENTS.md") + `">
repo agents
</project_instructions>
<project_instructions path="` + filepath.Join(b, "CLAUDE.md") + `">
b claude
line two
</project_instructions>
</context>`
	if !strings.HasSuffix(s, want) {
		t.Errorf("initialize: got %q\nwant suffix %q", s, want)
	}

	writeFile(t, filepath.Join(home, ".gait", "AGENTS.md"), "user agents\n")
	writeFile(t, filepath.Join(a, "AGENTS.md"), "a agents\n")
	t.Chdir(a)
	s, _, err = initialize(initialContext)
	if err != nil {
		t.Fatal(err)
	}

	want = `</environment>
<user_instructions path="` + filepath.Join(home, ".gait", "AGENTS.md") + `">
user agents
</user_instructions>
<project_instructions path="` + filepath.Join(repo, "AGENTS.md") + `">
repo agents
</project_instructions>
<project_instructions path="` + filepath.Join(a, "AGENTS.md") + `">
a agents
</project_instructions>
</context>`
	if !strings.HasSuffix(s, want) {
		t.Errorf("initialize: got %q\nwant suffix %q", s, want)
	}

	os.RemoveAll(filepath.Join(home, ".gait"))
	os.Remove(filepath.Join(repo, "AGENTS.md"))
	os.Remove(filepath.Join(repo, "CLAUDE.md"))
	os.Remove(filepath.Join(a, "AGENTS.md"))
	s, _, err = initialize(initialContext)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(s, "</environment>\n</context>") {
		t.Errorf("initialize: unexpected instructions in %q", s)
	}

	if gitRootDir(tmp) == "" {
		t.Chdir(tmp)
		s, _, err = initialize(initialContext)
		if err != nil {
			t.Fatal(err)
		}
		want = `</environment>
<project_instructions path="` + filepath.Join(tmp, "AGENTS.md") + `">
above repo
</project_instructions>
</context>`
		if !strings.HasSuffix(s, want) {
			t.Errorf("initialize: got %q\nwant suffix %q", s, want)
		}
	}
}

func TestReadInstruction(t *testing.T) {
	tmp := t.TempDir()

	inst, err := readInstruction(tmp, "tag", instructionNames)
	if inst != nil || err != nil {
		t.Errorf("readInstruction(empty): got %v, %v want nil, nil", inst, err)
	}

	long := strings.Repeat("x", maxInstructionText+10)
	path := filepath.Join(tmp, "CLAUDE.md")
	writeFile(t, path, long)
	inst, err = readInstruction(tmp, "tag", instructionNames)
	if err != nil {
		t.Fatal(err)
	}
	want := long[:maxInstructionText] + "\n…[truncated; full file: " + path + "]"
	if inst.tag != "tag" || inst.path != path || inst.text != want {
		t.Errorf("readInstruction(long): got %+v", inst)
	}

	writeFile(t, path, strings.Repeat("x", maxInstructionText-1)+"é and more")
	inst, err = readInstruction(tmp, "tag", instructionNames)
	if err != nil {
		t.Fatal(err)
	}
	want = strings.Repeat("x", maxInstructionText-1) + "\n…[truncated; full file: " + path + "]"
	if inst.text != want || !utf8.ValidString(inst.text) {
		t.Errorf("readInstruction(split rune): got %q", inst.text[maxInstructionText-10:])
	}

	if os.Geteuid() == 0 {
		return
	}
	writeFile(t, filepath.Join(tmp, "AGENTS.md"), "unreadable\n")
	err = os.Chmod(filepath.Join(tmp, "AGENTS.md"), 0)
	if err != nil {
		t.Fatal(err)
	}
	inst, err = readInstruction(tmp, "tag", instructionNames)
	if inst != nil || !errors.Is(err, os.ErrPermission) {
		t.Errorf("readInstruction(unreadable): got %v, %v want nil, permission error", inst, err)
	}

	sub := filepath.Join(tmp, "sub")
	writeFile(t, filepath.Join(sub, "AGENTS.md"), "sub agents\n")
	insts, errs := readInstructions(sub, tmp, "tag", instructionNames)
	if len(insts) != 1 || insts[0].text != "sub agents" || len(errs) != 1 ||
		!errors.Is(errs[0], os.ErrPermission) {
		t.Errorf("readInstructions(unreadable root): got %v, %v", insts, errs)
	}
}
