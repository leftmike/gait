package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"text/template"
	"time"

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
XXX instructions go here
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
		{{- range .Instructions}}
		<{{.Tag}} path="{{.Path}}">
		{{.Text}}
		</{{.Tag}}>
		{{- end}}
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
