package agent

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestParseSkill(t *testing.T) {
	cases := []struct {
		name string
		s    string
		sf   frontmatter
		body string
		fail bool
	}{
		{
			name: "test-skill",
			s: `---
name: test-skill
description: a test skill for unit testing
---
# Test Skill
`,
			sf: frontmatter{
				Name:        "test-skill",
				Description: "a test skill for unit testing",
			},
			body: `# Test Skill
`,
		},
		{
			s: `---
name: test-skill
description: a test skill for unit testing
# Test Skill
`,
			fail: true,
		},
		{
			name: "test-skill",
			s: `---
name: test-skill
description: a test skill for unit testing
---
# Test Skill
---
Endmatter
`,
			sf: frontmatter{
				Name:        "test-skill",
				Description: "a test skill for unit testing",
			},
			body: `# Test Skill
---
Endmatter
`,
		},
		{
			name: "test-skill",
			s:    "---\r\nname: test-skill\r\ndescription: crlf\r\n---  \r\n# Test Skill\r\n",
			sf: frontmatter{
				Name:        "test-skill",
				Description: "crlf",
			},
			body: "# Test Skill\r\n",
		},
		{
			name: "test-skill",
			s: `---
name: test-skill
description: "   "
---
# Test Skill
`,
			fail: true,
		},
		{
			name: "test-skill",
			s: `---
name: test-skill
description: no body
---`,
			sf: frontmatter{
				Name:        "test-skill",
				Description: "no body",
			},
		},
		{
			name: "test-skill",
			s: `--- 
name: test-skill
description: a test skill for unit testing
---text
# Test Skill
`,
			fail: true,
		},
		{
			s: `Test Skill
---
name: test-skill
description: a test skill for unit testing
---
# Test Skill
`,
			fail: true,
		},
		{
			s: `name: test-skill
description: a test skill for unit testing
---
# Test Skill
`,
			fail: true,
		},
		{
			s: `name: test-skill
description: a test skill for unit testing
---
# Test Skill
---

`,
			fail: true,
		},
		{
			name: "test-skill",
			s: `---
name: test-skill
description: a test skill for unit testing
disable-model-invocation: true
license: MIT
metadata:
    author: mike m
    version: "1.0"
---
# Test Skill
`,
			sf: frontmatter{
				Name:        "test-skill",
				Description: "a test skill for unit testing",
				NoModel:     true,
			},
			body: `# Test Skill
`,
		},
		{
			name: "test-skill",
			s: `---
name: skill-test
description: a test skill for unit testing
---
# Test Skill
`,
			fail: true,
		},
		{
			name: "Test-Skill",
			s: `---
name: Test-Skill
description: a test skill for unit testing
---
# Test Skill
`,
			fail: true,
		},
		{
			name: "test$skill",
			s: `---
name: test$skill
description: a test skill for unit testing
---
# Test Skill
`,
			fail: true,
		},
		{
			name: "1234567890123456789012345678901234567890123456789012345678901234",
			s: `---
name: 1234567890123456789012345678901234567890123456789012345678901234
description: a test skill for unit testing
---
# Test Skill
`,
			sf: frontmatter{
				Name:        "1234567890123456789012345678901234567890123456789012345678901234",
				Description: "a test skill for unit testing",
			},
			body: `# Test Skill
`,
		},
		{
			name: "12345678901234567890123456789012345678901234567890123456789012345",
			s: `---
name: 12345678901234567890123456789012345678901234567890123456789012345
description: a test skill for unit testing
---
# Test Skill
`,
			fail: true,
		},
		{
			name: "-test-skill",
			s: `---
name: -test-skill
description: a test skill for unit testing
---
# Test Skill
`,
			fail: true,
		},
		{
			name: "test-skill-",
			s: `---
name: test-skill-
description: a test skill for unit testing
---
# Test Skill
`,
			fail: true,
		},
		{
			name: "test--skill",
			s: `---
name: test--skill
description: a test skill for unit testing
---
# Test Skill
`,
			fail: true,
		},
	}

	for _, c := range cases {
		sf, body, err := parseSkill(c.name, c.s)
		if err != nil {
			if !c.fail {
				t.Errorf("parseSkill(%s) failed with %s", c.s, err)
			}
			continue
		}
		if c.fail {
			t.Errorf("parseSkill(%s) did not fail", c.s)
			continue
		}
		if !reflect.DeepEqual(c.sf, sf) {
			t.Errorf("parseSkill(%s) got %v want %v", c.s, sf, c.sf)
		}
		if c.body != body {
			t.Errorf("parseSkill(%s) got %q want %q", c.s, body, c.body)
		}
	}
}

func testSkill(t *testing.T, fn string, sk *skill, dir, name, desc string, noModel bool) {
	if sk.name != name {
		t.Errorf("%s(%s) name got %s want %s", fn, dir, sk.name, name)
	}
	if sk.description != desc {
		t.Errorf("%s(%s) description got %s want %s", fn, dir, sk.description, desc)
	}
	if sk.noModel != noModel {
		t.Errorf("%s(%s) no model got %v want %v", fn, dir, sk.noModel, noModel)
	}
	if sk.dir != dir {
		t.Errorf("%s(%s) name got %s want %s", fn, dir, sk.dir, dir)
	}
}

func testReadSkill(t *testing.T, tempDir, name, desc string, noModel bool) *skill {
	dir := filepath.Join(tempDir, name)
	sk, err := readSkill(tempDir, name)
	if err != nil {
		t.Errorf("readSkill(%s) failed with %s", dir, err)
		return nil
	}

	testSkill(t, "readSkill", sk, dir, name, desc, noModel)
	return sk
}

func TestRead(t *testing.T) {
	name := "test-skill"
	desc := "A test skill for unit testing"
	license := "MIT"
	compat := "Go 1.21+"
	allowed := "Bash(go:*)"
	author := "Test Author"
	version := "1.0"
	body := `# Test Skill

This is the body of the skill.

## Instructions

Follow these steps.`
	s := fmt.Sprintf(`---
name: %s
description: %s
license: %s
compatibility: %s
allowed-tools: %s
metadata:
  author: %s
  version: %s
---
%s`, name, desc, license, compat, allowed, author, version, body)

	tempDir := t.TempDir()
	dir := filepath.Join(tempDir, name)
	err := os.Mkdir(dir, 0755)
	if err != nil {
		t.Fatal(err)
	}
	err = os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(s), 0644)
	if err != nil {
		t.Fatal(err)
	}

	testReadSkill(t, tempDir, name, desc, false)
}

func TestReadDir(t *testing.T) {
	tempDir := t.TempDir()
	names := []string{"test-skill", "skill-one", "skill-two"}

	for _, name := range names {
		dir := filepath.Join(tempDir, name)
		err := os.Mkdir(dir, 0755)
		if err != nil {
			t.Fatal(err)
		}

		s := fmt.Sprintf(`---
name: %s
description: Skill %s
---
%s`, name, name, name)

		err = os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(s), 0644)
		if err != nil {
			t.Fatal(err)
		}
	}

	err := os.Mkdir(filepath.Join(tempDir, "not-a-skill"), 0755)
	if err != nil {
		t.Fatal(err)
	}
	err = os.WriteFile(filepath.Join(tempDir, "not-a-skill", "AGENTS.md"), []byte("nothing"), 0644)
	if err != nil {
		t.Fatal(err)
	}

	err = os.WriteFile(filepath.Join(tempDir, "README.md"), []byte("nothing"), 0644)
	if err != nil {
		t.Fatal(err)
	}

	skills, err := readSkills(tempDir, nil)
	if err != nil {
		t.Errorf("readSkills() failed with %s", err)
	}
	if len(skills) != len(names) {
		t.Errorf("readSkills() returned %d skills, want %d", len(skills), len(names))
	}

	for _, sk := range skills {
		testSkill(t, "readSkills", sk, filepath.Join(tempDir, sk.name), sk.name, "Skill "+sk.name,
			false)
		if !slices.Contains(names, sk.name) {
			t.Errorf("readSkills() unexpected skill name %s", sk.name)
		}
	}
}

func TestReadDirErrors(t *testing.T) {
	tempDir := t.TempDir()
	write := func(dir, s string) {
		err := os.MkdirAll(filepath.Join(tempDir, dir), 0755)
		if err != nil {
			t.Fatal(err)
		}
		err = os.WriteFile(filepath.Join(tempDir, dir, "SKILL.md"), []byte(s), 0644)
		if err != nil {
			t.Fatal(err)
		}
	}

	write("good-skill", "---\nname: good-skill\ndescription: good\n---\nbody\n")
	write("wrong-name", "---\nname: other-name\ndescription: bad\n---\nbody\n")
	write("no-description", "---\nname: no-description\n---\nbody\n")

	target := t.TempDir()
	write("../"+filepath.Base(target)+"/linked-skill",
		"---\nname: linked-skill\ndescription: linked\n---\nbody\n")
	err := os.Symlink(filepath.Join(target, "linked-skill"), filepath.Join(tempDir, "linked-skill"))
	if err != nil {
		t.Fatal(err)
	}

	skills, err := readSkills(tempDir, nil)
	var got []string
	for _, sk := range skills {
		got = append(got, sk.name)
	}
	slices.Sort(got)
	if want := []string{"good-skill", "linked-skill"}; !slices.Equal(got, want) {
		t.Errorf("readSkills() got skills %v want %v", got, want)
	}

	if err == nil {
		t.Fatal("readSkills() did not return errors for invalid skills")
	}
	for _, dir := range []string{"wrong-name", "no-description"} {
		if !strings.Contains(err.Error(), filepath.Join(tempDir, dir)) {
			t.Errorf("readSkills() error missing %s: %s", dir, err)
		}
	}
}

func TestSkillsPrompt(t *testing.T) {
	skills := []*skill{
		{
			name:        "test-skill",
			description: "A test skill",
			dir:         "/home/user/skills/test-skill",
		},
		{
			name:        "another-skill",
			description: "Another <test> skill & it's \"quoted\"",
			dir:         "/home/user/skills/another-skill",
		},
		{
			name:        "and-another",
			description: "Should not show up in the prompt",
			noModel:     true,
		},
	}

	r := `<skills>
Instructions the person keeps for particular kinds of task, one file each. Read a file when your task matches its description.
- test-skill: A test skill (/home/user/skills/test-skill/SKILL.md)
- another-skill: Another &lt;test&gt; skill &amp; it's "quoted" (/home/user/skills/another-skill/SKILL.md)
</skills>
`

	s := skillsPrompt(skills)

	if s != r {
		t.Errorf("skillsPrompt() got %s\nwant %s", s, r)
	}
}

func TestSkillsPromptEmpty(t *testing.T) {
	s := skillsPrompt(nil)
	if s != "" {
		t.Errorf(`skillsPrompt(nil) got %q want ""`, s)
	}

	s = skillsPrompt([]*skill{})
	if s != "" {
		t.Errorf(`skillsPrompt([]) got %q want ""`, s)
	}
}
