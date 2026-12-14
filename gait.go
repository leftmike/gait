/*
To Do:
- remove mcp
- model.Generate should take a stpfn func like agent.Generate
- make bash tool the same as the one in freehand
- if no provider is specified, pick one
- if no model is specified, pick one; maybe also if an unavailable one is specified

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
	trace   bool
)

/*
func interact(agnt *agent.Agent, opts *model.Options) error {
	line := liner.NewLiner()
	defer line.Close()

	err := agnt.Model.SetTools(agnt.Tools)
	if err != nil {
		return err
	}

	st := agnt.Client.NewState()
	// XXX: agnt.SystemPrompt(st)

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
			err := slash(agnt, st, s)
			if err == io.EOF {
				fmt.Println()
				break
			} else if err != nil {
				fmt.Printf("%s: %s\n", os.Args[0], err)
			}

			continue
		}

		st.Prompt(s)
		n := st.Len()

		err = agnt.Model.Generate(ctx, st, opts)
		if err != nil {
			return err
		}

		for n < st.Len() {
			step := st.Step(n)
			n += 1

			switch step.Type {
			case model.PromptStep:
				panic("did not expect prompt step in model output")
			case model.ModelResponseStep:
				fmt.Println(step.Content)
			case model.ThinkingStep:
				if agnt.AgentConfig.ModelConfig.IncludeThoughts {
					fmt.Printf("Thinking: [%s]\n", step.Content)
				}
			case model.ToolCallStep:
				if opts.Verbose {
					fmt.Printf("Tool Call: %s(%s)\n", step.Name, string(step.Input))
				}
			case model.ToolOutputStep:
				if opts.Verbose {
					fmt.Printf("Tool Output: %s: [%s]\n", step.Name,
						util.Lines(step.Content, 16, 160))
				}
			}
		}
	}

	return nil
}
*/

func main() {
	fs := flag.NewFlagSet("gait", flag.ExitOnError)

	fs.BoolVar(&verbose, "verbose", false, "verbose output")
	fs.BoolVar(&verbose, "v", false, "verbose output")
	fs.BoolVar(&trace, "trace", false, "trace model interaction")
	fs.BoolVar(&trace, "t", false, "trace model interaction")

	agntCfg, cfg, err := config.ParseFlags(fs, os.Args[1:])
	if err != nil {
		fmt.Printf("%s: %s\n", os.Args[0], err)
		os.Exit(1)
	}
	_ = cfg // XXX

	opts := &model.Options{
		Verbose: verbose,
		Trace:   trace,
	}

	ag, err := agent.NewAgent(agntCfg.ClientConfig, agntCfg.ModelConfig,
		map[string]tool.Tool{
			tool.Bash.Name: tool.Bash,
		})
	if err != nil {
		fmt.Printf("%s: %s\n", os.Args[0], err)
		os.Exit(1)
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
			fmt.Printf("%s: %s\n", os.Args[0], err)
			os.Exit(1)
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

		err = ag.Generate(ctx, s,
			func(stp model.Step) error {
				switch stp.Type {
				case model.PromptStep:
					panic("did not expect prompt step in model output")
				case model.ModelResponseStep:
					fmt.Println(stp.Content)
				case model.ThinkingStep:
					if agntCfg.ModelConfig.IncludeThoughts {
						fmt.Printf("Thinking: [%s]\n", stp.Content)
					}
				case model.ToolCallStep:
					if opts.Verbose {
						fmt.Printf("Tool Call: %s(%s)\n", stp.Name, string(stp.Input))
					}
				case model.ToolOutputStep:
					if opts.Verbose {
						fmt.Printf("Tool Output: %s: [%s]\n", stp.Name,
							util.Lines(stp.Content, 16, 160))
					}
				}
				return nil
			}, opts)

		if err == io.EOF {
			break
		} else if err != nil {
			fmt.Printf("%s: %s\n", os.Args[0], err)
			os.Exit(1)
		}
	}

	/*
	   clnt, err := model.NewClient(agntCfg.ClientConfig)

	   	if err != nil {
	   		fmt.Printf("%s: %s\n", os.Args[0], err)
	   		os.Exit(1)
	   	}

	   mdl, err := clnt.NewModel(agntCfg.ModelConfig)

	   	if err != nil {
	   		fmt.Printf("%s: %s\n", os.Args[0], err)

	   		fmt.Print("available models: ")
	   		var comma bool
	   		for _, id := range sortModels(clnt.ListModels(), "id") {
	   			if comma {
	   				fmt.Print(", ")
	   			}
	   			fmt.Print(id)
	   			comma = true
	   		}
	   		fmt.Println()

	   		os.Exit(1)
	   	}

	   	if verbose {
	   		fmt.Println(agntCfg.ClientConfig.Provider, agntCfg.ModelConfig.Model)
	   	}

	   	agnt := agent.Agent{
	   		AgentConfig: agntCfg,
	   		Client:      clnt,
	   		Model:       mdl,
	   		Tools: map[string]tool.Tool{
	   			tool.Bash.Name: tool.Bash,
	   		},
	   	}

	   err = interact(&agnt, opts)

	   	if err != nil {
	   		fmt.Printf("%s: %s\n", os.Args[0], err)
	   	}
	*/
}
