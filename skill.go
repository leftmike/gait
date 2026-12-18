package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

type frontmatter struct {
	Name        string `yaml:"name"`        // Required
	Description string `yaml:"description"` // Required
	NoModel     bool   `yaml:"disable-model-invocation"`
}

type Skill struct { // XXX: skill?
	name        string
	description string
	noModel     bool
	dir         string
}

func readSkill(dir, name string) (*Skill, error) {
	dir = filepath.Join(dir, name)
	buf, err := os.ReadFile(filepath.Join(dir, "SKILL.md"))
	if err != nil {
		return nil, err
	}

	sf, _, err := parseSkill(name, string(buf))
	if err != nil {
		return nil, err
	}

	return &Skill{
		name:        sf.Name,
		description: sf.Description,
		noModel:     sf.NoModel,
		dir:         dir,
	}, nil
}

var (
	kebabCaseRegex  = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	frontmatterLine = regexp.MustCompile(`(?m)^---[ \t]*\r?$`)
)

func splitFrontmatter(s string) (string, string, bool) {
	loc := frontmatterLine.FindStringIndex(s)
	if loc == nil || loc[0] != 0 {
		return "", "", false
	}
	rest := strings.TrimPrefix(s[loc[1]:], "\n")

	loc = frontmatterLine.FindStringIndex(rest)
	if loc == nil {
		return "", "", false
	}
	return rest[:loc[0]], strings.TrimPrefix(rest[loc[1]:], "\n"), true
}

func parseSkill(name, s string) (frontmatter, string, error) {
	var sf frontmatter

	front, body, ok := splitFrontmatter(strings.TrimLeft(s, "\ufeff \t\r\n"))
	if !ok {
		return sf, "", errors.New("skill file format must be frontmatter followed by body")
	}

	err := yaml.Unmarshal([]byte(front), &sf)
	if err != nil {
		return sf, "", err
	}

	if len(sf.Name) > 64 {
		return sf, "", fmt.Errorf("skill name longer than 64 characters: %s", sf.Name)
	} else if !kebabCaseRegex.MatchString(sf.Name) {
		return sf, "", fmt.Errorf(
			"skill name must be lowercase letters, numbers, and single hyphens only: %s", sf.Name)
	} else if sf.Name != name {
		return sf, "", fmt.Errorf("skill directory must match skill name: %s %s", name, sf.Name)
	}

	if strings.TrimSpace(sf.Description) == "" {
		return sf, "", fmt.Errorf("skill description is required: %s", name)
	} else if utf8.RuneCountInString(sf.Description) > 1024 {
		return sf, "", fmt.Errorf("skill description longer than 1024 characters: %s", name)
	}

	return sf, body, nil
}

func readSkills(dir string, skills []*Skill) ([]*Skill, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return skills, nil
	}

	var errs []error
	for _, entry := range entries {
		fi, err := os.Stat(filepath.Join(dir, entry.Name()))
		if err != nil || !fi.IsDir() {
			continue
		}

		sk, err := readSkill(dir, entry.Name())
		if errors.Is(err, fs.ErrNotExist) {
			continue
		} else if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", filepath.Join(dir, entry.Name()), err))
			continue
		}

		skills = append(slices.DeleteFunc(skills,
			func(sk2 *Skill) bool {
				return sk2.name == sk.name
			}), sk)
	}

	return skills, errors.Join(errs...)
}

var promptEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")

func skillsPrompt(skills []*Skill) string {
	cnt := 0
	for _, sk := range skills {
		if !sk.noModel {
			cnt += 1
		}
	}

	if cnt == 0 {
		return ""
	}

	var buf strings.Builder
	buf.WriteString("<skills>\n")
	buf.WriteString("Instructions the person keeps for particular kinds of task, one file each. Read a file when your task matches its description.\n")

	for _, sk := range skills {
		if sk.noModel {
			continue
		}

		fmt.Fprintf(&buf, "- %s: %s (%s)\n", promptEscaper.Replace(sk.name),
			promptEscaper.Replace(sk.description),
			promptEscaper.Replace(filepath.Join(sk.dir, "SKILL.md")))
	}

	buf.WriteString("</skills>\n")
	return buf.String()
}
