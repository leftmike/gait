package agent

import (
	"context"
	"fmt"
	"os"
	"strings"
	"text/template"

	"github.com/leftmike/gait/config"
	"github.com/leftmike/gait/model"
	"github.com/leftmike/gait/tool"
)

type Agent struct {
	clnt   model.Client
	mdl    model.Model
	st     model.State
	skills []*Skill
}

func NewAgent(clntCfg *config.ClientConfig, mdlCfg config.ModelConfig, system string,
	interactive bool, tools map[string]tool.Tool) (*Agent, error) {

	clnt, err := model.NewClient(clntCfg)
	if err != nil {
		return nil, err
	}

	mdl, err := clnt.NewModel(mdlCfg, tools)
	if err != nil {
		for key, val := range clnt.ListModels() {
			fmt.Printf("%s: %v\n", key, val)
		}
		return nil, err
	}

	systemTmpl, err := template.New("system").Funcs(
		map[string]any{
			"transcript_path": func() string { return "XXX" },
			"image_part":      func() string { return "XXX" },
			"interactive":     func() bool { return interactive },
		}).Parse(system)
	if err != nil {
		fmt.Printf("%s: %s\n", os.Args[0], err)
		os.Exit(1)
	}

	var buf strings.Builder
	err = systemTmpl.Execute(&buf, nil)
	if err != nil {
		return nil, err
	}
	st := clnt.NewState()
	st.SystemPrompt(buf.String())

	fmt.Printf("{%s}\n", buf.String())

	return &Agent{
		clnt: clnt,
		mdl:  mdl,
		st:   st,
	}, nil
}

// XXX: return the model response and make stpfn optional
func (ag *Agent) Generate(ctx context.Context, prompt string, stpfn func(stp model.Step) error,
	opts *model.Options) error {

	ag.st.Prompt(prompt)
	n := ag.st.Len()

	err := ag.mdl.Generate(ctx, ag.st, opts)
	if err != nil {
		return err
	}

	for n < ag.st.Len() {
		stp := ag.st.Step(n)
		n += 1

		err := stpfn(stp)
		if err != nil {
			return err
		}
	}

	return nil
}

func (ag *Agent) Skills() []*Skill {
	return ag.skills
}

// XXX: is this really needed?
func (ag *Agent) Client() model.Client {
	return ag.clnt
}

/*
func (ag *Agent) initSkills() {
	for _, dir := range ag.SkillDirs {
		var err error
		ag.skills, err = readSkills(dir, ag.skills)
		_ = err // XXX: log the error
	}
}
*/

/*
<context>
<environment>
cwd: /tmp/claude-1000/s/431200572423/scratchpad/fh/proj
os: Linux 6.6.114.1-microsoft-standard-WSL2 (x86_64)
shell: bash (commands run in bash -lc)
date: 2026-12-12
git repository: /tmp/claude-1000/s/431200572423/scratchpad/fh/proj
</environment>
<user_instructions path="/tmp/claude-1000/s/431200572423/scratchpad/fh/home/AGENTS.md">
Keep comments to the absolute minimum.
</user_instructions>
<project_instructions path="/tmp/claude-1000/s/431200572423/scratchpad/fh/proj/AGENTS.md">
# Rules for this project

Run `pytest -q` before committing.
</project_instructions>
<skills>
Instructions the person keeps for particular kinds of task, one file each. Read a file when your task matches its description.
- db-migration: Create and test an Alembic migration when a SQLAlchemy model changes (/tmp/claude-1000/s/431200572423/scratchpad/fh/home/skills/db-migration/SKILL.md)
- release-notes: Write release notes from the git log since the last tag (/tmp/claude-1000/s/431200572423/scratchpad/fh/home/skills/release-notes/SKILL.md)
- changelog: Add an entry to CHANGELOG.md for the current change (/tmp/claude-1000/s/431200572423/scratchpad/fh/proj/.agents/skills/changelog/SKILL.md)
</skills>
<mcp_servers>
MCP servers the person has set up, reached from bash: `freehand mcp tools <server>` lists a server's tools, `freehand mcp tools <server> <tool>` shows one with its input schema, and `freehand mcp call <server> <tool> '<JSON arguments>'` calls it.
- github
</mcp_servers>
</context>

- git repository: now appears, because I ran git init in the project folder.
- <user_instructions> holds your own ~/.freehand/AGENTS.md, which applies to every session.
- <project_instructions> holds the repository's AGENTS.md. The full text is included, cut off at
  40,000 characters with a note pointing to the full file.
- Project skill: changelog from .agents/skills/ is listed after your personal skills. If both had
  the same name, the project's would replace yours.
- <mcp_servers> lists only server names. The model is told to discover and call their tools
  through freehand mcp in bash, so the servers are never turned into tools.
*/
