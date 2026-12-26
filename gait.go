/*
To Do:
- remove mcp directory; add support for mcp like freehand
- make bash tool the same as the one in freehand
- if no provider is specified, pick one
- if no model is specified, pick one; maybe also if an unavailable one is specified
- add -system switch to specify template for system prompt
- add -context switch to specify template for initial context
- fix slash commands
- transcript.jsonl
- skills as slash commands
- enable caching in the models
- track cache tokens
- trace flag handling should not be part of model

- Slash commands
-- /export: export the current conversation to a file or clipboard
-- expose skills as slash commands

- Qwen 3.8 27B

- https://github.com/perplexityai/numbat

- tool search tool: https://www.anthropic.com/engineering/advanced-tool-use

- channels: https://code.claude.com/docs/en/channels-reference

- open telemetry

- skills
- codex skills prompt: https://github.com/openai/codex/blob/99f47d6e9a3546c14c43af99c7a58fa6bd130548/codex-rs/core/src/skills/render.rs#L19
- read the skills

- configure system prompt

- log everything

- Read Claude desktop config file
- Read Claude code config file
- Read OpenAI config file (if possible)
- Read Google config file (if possible)
- https://github.com/kenn-io/agentsview

- OpenAI Codex
-- API access via codex: https://simonwillison.net/2026/Apr/23/gpt-5-5/
*/

package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/peterh/liner"

	"github.com/leftmike/gait/agent"
	"github.com/leftmike/gait/config"
	"github.com/leftmike/gait/model"
	"github.com/leftmike/gait/tool"
	"github.com/leftmike/gait/util"
)

var (
	verbose bool
	trace   model.TraceLevel

	system = `You are a coding agent. You run inside a minimal framework: one loop that sends this conversation to you, executes the tools you call, and appends their results. Nothing else is decided for you. How you approach the task, how you use your context, and so on are all yours to manage. We do not restrict how you complete the task; your goal is to complete it as efficiently and accurately as possible, giving it your best effort.

Tool: bash.
` +
		/*
		   Your editable context is stored in {{transcript_path}}. The framework writes it after every turn. You can edit it to remove, shorten or reorganize anything; if the file changes, your version is what gets sent next. Good context management should reduce overhead and remove irrelevant information from the context so you can stay more focused and do better work. To view an image, add it as {{image_part}} to {{transcript_path}}; you will see it on the next turn.
		*/
		`
After each turn the framework appends one line with the turn number, the current context size, tokens and cost so far, and elapsed time. When the task is done, reply without calling a tool: that reply ends the task, so say what was produced and where.

{{- if interactive}}

This is an interactive session with a person. A reply without a tool call ends your turn and is shown to them; their next message continues the session.
{{- end}}`
)

func interact(ag *agent.Agent, mdlCfg config.ModelConfig, ic string, skills []*skill) error {
	if verbose {
		if ic != "" {
			fmt.Printf("context: {%s}\n", ic)
		}
		fmt.Printf("%s/%s\n", ag.Client().Provider(), mdlCfg.Model)
	}

	line := liner.NewLiner()
	defer line.Close()

	ctx := context.Background()
	for {
		s, err := line.Prompt("> ")
		if err == io.EOF {
			fmt.Println()
			break
		} else if err != nil {
			return err
		}

		s = strings.TrimSpace(s)
		if strings.HasPrefix(s, "/") {
			/*
				err := slash(agnt, st, s)
				if err == io.EOF {
					fmt.Println()
					break
				} else if err != nil {
					fmt.Printf("%s: %s\n", os.Args[0], err)
				}
			*/
			continue
		}

		if ic != "" {
			s = fmt.Sprintf("%s\n%s", s, ic)
			ic = ""
		}

		err = ag.Generate(ctx, s,
			func(stp model.Step) error {
				switch stp.Type {
				case model.PromptStep:
					panic("did not expect prompt step in model output")
				case model.ModelResponseStep:
					fmt.Println(stp.Content)
				case model.ThinkingStep:
					if mdlCfg.IncludeThoughts {
						fmt.Printf("[thinking] %s\n", stp.Content)
					}
				case model.ToolCallStep:
					if verbose {
						fmt.Print("[tool call]")
						if stp.ID != "" {
							fmt.Printf(" %s |", stp.ID)
						}
						fmt.Printf(" %s | %s\n", stp.Name, string(stp.Input))
					}
				case model.ToolOutputStep:
					if verbose {
						fmt.Print("[tool output]")
						if stp.ID != "" {
							fmt.Printf(" %s |", stp.ID)
						}
						fmt.Printf(" %s | %s\n", stp.Name, util.Lines(stp.Content, 16, 160))
					}
				case model.HarnessStep:
					if verbose {
						fmt.Println(stp.Content)
					}
				}
				return nil
			}, trace)

		if err != nil {
			return err
		}
	}

	return nil
}

func main() {
	fs := flag.NewFlagSet("gait", flag.ExitOnError)

	fs.BoolVar(&verbose, "verbose", false, "verbose output")
	fs.BoolVar(&verbose, "v", false, "verbose output")
	fs.Var(&trace, "trace", "trace model interaction (level 0-2)")
	fs.Var(&trace, "t", "trace model interaction (level 0-2)")

	agntCfg, cfg, err := config.ParseFlags(fs, os.Args[1:])
	if err != nil {
		fmt.Printf("%s: %s\n", os.Args[0], err)
		os.Exit(1)
	}
	_ = cfg // XXX

	ag, err := agent.NewAgent(agntCfg.ClientConfig, agntCfg.ModelConfig, system, true,
		map[string]tool.Tool{
			tool.Bash.Name: tool.Bash,
		}, verbose)
	if err != nil {
		fmt.Printf("%s: %s\n", os.Args[0], err)
		os.Exit(1)
	}

	ic, skills, err := initialize(initialContext)
	if err != nil {
		fmt.Printf("%s: %s\n", os.Args[0], err)
		os.Exit(1)
	}

	err = interact(ag, agntCfg.ModelConfig, ic, skills)
	if err != nil {
		fmt.Printf("%s: %s\n", os.Args[0], err)
		os.Exit(1)
	}
}
