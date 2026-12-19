package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"text/template"
	"time"
	"unicode/utf8"

	"github.com/leftmike/gait/util"
	"golang.org/x/sys/unix"
)

var (
	initialContext = `<context>
<environment>
cwd: {{cwd}}
os: {{os_name}} {{os_release}} ({{machine}})
shell: {{shell}} (commands run in bash -lc)
date: {{date}}
{{- with git_repository}}
git repository: {{.}}
{{- end}}
</environment>
</context>
{{- range instructions}}
<{{instruction_tag .}} path="{{instruction_path .}}">
{{instruction_text .}}
</{{instruction_tag .}}>
{{- end}}
{{- with skills}}
<skills>
Instructions the person keeps for particular kinds of task, one file each. Read a file when your task matches its description.
{{- range .}}
- {{skill_name .}}: {{skill_description .}} ({{skill_path .}})
{{- end}}
</skills>
{{- end}}`
	/*
		<context>
		{{- with .MCPServers}}
		<mcp_servers>
		MCP servers the person has set up, reached from bash: `{{$.Command}} tools <server>` lists a server's tools, `{{$.Command}} tools <server> <tool>` shows one with its input schema, and `{{$.Command}} call <server> <tool> '<JSON arguments>'` calls it.
		{{- range .}}
		- {{.}}
		{{- end}}
		</mcp_servers>
		{{- end}}
		</context>
	*/

	instructionNames = []string{"AGENTS.md", "CLAUDE.md"}
)

const (
	maxInstructionText = 40000
)

func initialize(ic string) (string, []*skill, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return "", nil, err
	}
	cwd, err = filepath.EvalSymlinks(cwd)
	if err != nil {
		return "", nil, err
	}

	var uts unix.Utsname
	unix.Uname(&uts)

	shell := "sh"
	s, ok := os.LookupEnv("SHELL")
	if ok {
		shell = filepath.Base(s)
	}

	gitDir := gitRootDir(cwd)

	skillDirs := []string{util.ExpandHome("~/.gait/skills")}
	if gitDir != "" {
		skillDirs = append(skillDirs, filepath.Join(gitDir, ".agents/skills"))
		skillDirs = append(skillDirs, filepath.Join(gitDir, ".gait/skills"))
	}
	if cwd != gitDir {
		skillDirs = append(skillDirs, filepath.Join(cwd, ".agents/skills"))
		skillDirs = append(skillDirs, filepath.Join(cwd, ".gait/skills"))
	}

	var skills []*skill
	for _, dir := range skillDirs {
		dir = util.ExpandHome(dir)
		var err error
		skills, err = readSkills(dir, skills)
		if err != nil && verbose {
			fmt.Printf("%s: %s\n", os.Args[0], err)
		}
	}

	inst, err := readInstruction(util.ExpandHome("~/.gait"), "user_instructions",
		instructionNames)
	if err != nil && verbose {
		fmt.Printf("%s: %s\n", os.Args[0], err)
	}

	insts, errs := readInstructions(cwd, gitDir, "project_instructions", instructionNames)
	if errs != nil && verbose {
		for _, err := range errs {
			fmt.Printf("%s: %s\n", os.Args[0], err)
		}
	}
	if inst != nil {
		insts = append([]*instruction{inst}, insts...)
	}

	tmpl, err := template.New("context").Funcs(
		map[string]any{
			"cwd":            func() string { return cwd },
			"os_name":        func() string { return unix.ByteSliceToString(uts.Sysname[:]) },
			"os_release":     func() string { return unix.ByteSliceToString(uts.Release[:]) },
			"machine":        func() string { return unix.ByteSliceToString(uts.Machine[:]) },
			"shell":          func() string { return shell },
			"date":           func() string { return time.Now().Format("2006-01-02") },
			"git_repository": func() string { return gitDir },
			"skills": func() []*skill {
				var ret []*skill
				for _, sk := range skills {
					if !sk.noModel {
						ret = append(ret, sk)
					}
				}
				return ret
			},
			"skill_name":        func(sk *skill) string { return sk.name },
			"skill_description": func(sk *skill) string { return sk.description },
			"skill_path":        func(sk *skill) string { return sk.dir },
			"instructions":      func() []*instruction { return insts },
			"instruction_tag":   func(inst *instruction) string { return inst.tag },
			"instruction_path":  func(inst *instruction) string { return inst.path },
			"instruction_text":  func(inst *instruction) string { return inst.text },
		}).Parse(ic)
	if err != nil {
		return "", nil, err
	}

	var buf strings.Builder
	err = tmpl.Execute(&buf, nil)
	if err != nil {
		return "", nil, err
	}

	return buf.String(), skills, nil
}

func gitRootDir(dir string) string {
	for {
		if isDotGit(filepath.Join(dir, ".git")) {
			return dir
		}

		prnt := filepath.Dir(dir)
		if prnt == dir {
			return ""
		}
		dir = prnt
	}
}

func isDotGit(dir string) bool {
	fs, err := os.Stat(dir)
	if err != nil {
		return false
	}
	if fs.IsDir() {
		return isGitDir(dir)
	}

	buf, err := os.ReadFile(dir)
	if err != nil {
		return false
	}
	gitDir, ok := strings.CutPrefix(strings.TrimSpace(string(buf)), "gitdir: ")
	if !ok {
		return false
	}
	if !filepath.IsAbs(gitDir) {
		gitDir = filepath.Join(filepath.Dir(dir), gitDir)
	}
	return isGitDir(gitDir)
}

func isGitDir(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, "HEAD"))
	if err != nil {
		return false
	}

	common := dir
	buf, err := os.ReadFile(filepath.Join(dir, "commondir"))
	if err == nil {
		common = strings.TrimSpace(string(buf))
		if !filepath.IsAbs(common) {
			common = filepath.Join(dir, common)
		}
	}

	_, err = os.Stat(filepath.Join(common, "objects"))
	if err != nil {
		return false
	}
	_, err = os.Stat(filepath.Join(common, "refs"))
	if err != nil {
		return false
	}

	return true
}

type instruction struct {
	tag  string
	path string
	text string
}

func readInstruction(dir, tag string, names []string) (*instruction, error) {
	for _, name := range names {
		path := filepath.Join(dir, name)
		buf, err := os.ReadFile(path)
		if err == nil {
			text := strings.TrimSpace(string(buf))
			if len(text) > maxInstructionText {
				n := maxInstructionText
				for n > 0 && !utf8.RuneStart(text[n]) {
					n -= 1
				}
				text = fmt.Sprintf("%s\n…[truncated; full file: %s]", text[:n], path)
			}

			return &instruction{
				tag:  tag,
				path: path,
				text: text,
			}, nil
		} else if errors.Is(err, os.ErrPermission) {
			return nil, err
		}
	}

	return nil, nil
}

func readInstructions(dir, root, tag string, names []string) ([]*instruction, []error) {
	if dir == root || root == "" {
		inst, err := readInstruction(dir, tag, names)
		if err != nil {
			return nil, []error{err}
		} else if inst != nil {
			return []*instruction{inst}, nil
		}

		return nil, nil
	}

	insts, errs := readInstructions(filepath.Dir(dir), root, tag, names)
	inst, err := readInstruction(dir, tag, names)
	if err != nil {
		errs = append(errs, err)
	} else if inst != nil {
		insts = append(insts, inst)
	}

	return insts, errs
}
