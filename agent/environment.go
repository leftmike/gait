package agent

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

/*
	dir, err := os.Getwd()
	if err != nil {
		panic(err) // XXX
	}
	dir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		panic(err) // XXX
	}

	environmentPrompt(dir)
*/

func environmentPrompt(cwd string) string {
	var uts unix.Utsname
	unix.Uname(&uts)

	shell := "sh"
	s, ok := os.LookupEnv("SHELL")
	if ok {
		shell = filepath.Base(s)
	}

	gitDir := gitRootDir(cwd)

	var buf strings.Builder
	buf.WriteString("<environment>\n")
	fmt.Fprintf(&buf, "cwd: %s\n", cwd)
	fmt.Fprintf(&buf, "os: %s %s (%s)\n", unix.ByteSliceToString(uts.Sysname[:]),
		unix.ByteSliceToString(uts.Release[:]), unix.ByteSliceToString(uts.Machine[:]))
	fmt.Fprintf(&buf, "shell: %s (commands run in bash -lc)\n", shell)
	fmt.Fprintf(&buf, "date: %s\n", time.Now().Format("2006-01-02"))
	if gitDir != "" {
		fmt.Fprintf(&buf, "git repository: %s\n", gitDir)
	}
	buf.WriteString("</environment>\n")
	return buf.String()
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
