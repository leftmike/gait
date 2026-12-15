package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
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
	s, err := makeInitialContext(initialContext)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(s, "<context>\n<environment>\n") ||
		!strings.HasSuffix(s, "</environment>\n</context>\n") {
		t.Errorf("makeInitialContext: missing context or environment tags: %q", s)
	}
	for _, want := range []string{
		"cwd: " + sub + "\n",
		"\nos: ",
		"shell: zsh (commands run in bash -lc)\n",
		"date: " + date + "\n",
		"git repository: " + repo + "\n",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("makeInitialContext: %q not in %q", want, s)
		}
	}

	os.Unsetenv("SHELL")
	s, err = makeInitialContext(initialContext)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(s, "shell: sh (commands run in bash -lc)\n") {
		t.Errorf("makeInitialContext: default shell not in %q", s)
	}

	if gitRootDir(tmp) == "" {
		t.Chdir(tmp)
		s, err = makeInitialContext(initialContext)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(s, "git repository:") {
			t.Errorf("makeInitialContext: unexpected git repository in %q", s)
		}
	}
}
