package agent

import (
	"context"
	"fmt"
	"os"
	"strings"
	"text/template"
	"time"

	"github.com/leftmike/gait/config"
	"github.com/leftmike/gait/model"
	"github.com/leftmike/gait/tool"
	"github.com/leftmike/gait/util"
)

type Agent struct {
	clnt  model.Client
	mdl   model.Model
	st    model.State
	tools map[string]tool.Tool
	turns int
	start time.Time
}

func NewAgent(clntCfg *config.ClientConfig, mdlCfg config.ModelConfig, system string,
	interactive bool, tools map[string]tool.Tool, verbose bool) (*Agent, error) {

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

	tmpl, err := template.New("system").Funcs(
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
	err = tmpl.Execute(&buf, nil)
	if err != nil {
		return nil, err
	}
	st := clnt.NewState()
	st.SystemPrompt(buf.String())

	if verbose {
		fmt.Printf("system prompt: {%s}\n", buf.String())
	}

	return &Agent{
		clnt:  clnt,
		mdl:   mdl,
		st:    st,
		tools: tools,
		start: time.Now(),
	}, nil
}

func (ag *Agent) Generate(ctx context.Context, prompt string, stpfn func(stp model.Step) error,
	trace model.TraceLevel) error {

	ag.st.Prompt(prompt)
	n := ag.st.Len()

	for {
		toolCalls, err := ag.mdl.Generate(ctx, ag.st, trace)
		if err != nil {
			return err
		}
		ag.turns += 1

		for n < ag.st.Len() {
			stp := ag.st.Step(n)
			n += 1

			err := stpfn(stp)
			if err != nil {
				return err
			}
		}

		for _, tc := range toolCalls {
			if trace >= model.TraceOn {
				fmt.Printf("Trace: calling %s(%s)", tc.Name, string(tc.Input))
				if trace >= model.TraceVerbose && tc.ID != "" {
					fmt.Printf(" id: %s", tc.ID)
				}
				fmt.Println()
			}

			out, err := tool.CallTool(ctx, ag.tools, tc.Name, tc.Input)
			if trace >= model.TraceOn {
				fmt.Printf("Trace: results from %s() -> (%s, ", tc.Name, util.Lines(out, 1, 160))
				fmt.Print(err)
				fmt.Println(")")
			}
			if err != nil {
				out = fmt.Sprintf("error: %s", err)
			}

			ag.st.ToolOutput(tc.Name, tc.ID, out, err != nil)
		}

		cl := ag.mdl.ContextLimit()
		it, ot, ct := ag.st.Usage()
		ic, oc := ag.st.Cost()

		var buf strings.Builder
		fmt.Fprintf(&buf, "[harness] turn %d | context %d", ag.turns, ct)
		if cl > 0 {
			fmt.Fprintf(&buf, " / %d tokens", cl)
		}
		fmt.Fprintf(&buf, " | total in %d out %d", it, ot)
		// XXX: " total in %d (cached %d) out %d"
		if ic+oc >= 0.01 {
			fmt.Fprintf(&buf, " | $%.2f", ic+oc)
		}

		elapsed := time.Since(ag.start).Round(time.Second)
		min := elapsed / time.Minute
		sec := (elapsed % time.Minute) / time.Second
		fmt.Fprintf(&buf, " | %d:%02d min elapsed", min, sec)

		ag.st.Harness(buf.String())

		for n < ag.st.Len() {
			stp := ag.st.Step(n)
			n += 1

			err := stpfn(stp)
			if err != nil {
				return err
			}
		}

		if len(toolCalls) == 0 {
			break
		}
	}

	return nil
}

// XXX: is this really needed?
func (ag *Agent) Client() model.Client {
	return ag.clnt
}
