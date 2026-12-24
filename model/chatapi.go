package model

import (
	"context"
	"fmt"
	"strings"

	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"
	openai_param "github.com/openai/openai-go/v3/packages/param"
	"github.com/openai/openai-go/v3/shared"

	"github.com/leftmike/gait/config"
	"github.com/leftmike/gait/tool"
)

// Model for OpenAI-compatible Chat Completions API (/v1/chat/completions)
type chatAPIClient struct {
	client   openai.Client
	provider string
	name     string
	models   map[string]ModelMetadata
	effort   bool
}

type chatAPIModel struct {
	clnt         *chatAPIClient
	model        string
	effort       shared.ReasoningEffort
	maxTokens    int64
	contextLimit int
	inputCost    float64
	outputCost   float64
	tools        map[string]tool.Tool
	toolParams   []openai.ChatCompletionToolUnionParam
}

type chatAPIStep struct {
	typ     StepType
	content string
	name    string
	id      string
	input   string
	isError bool
}

type chatAPIState struct {
	systemPrompt  string
	steps         []chatAPIStep
	inputTokens   int64
	outputTokens  int64
	contextTokens int64
	inputCost     float64 // cents
	outputCost    float64 // cents
}

func newLlamaCppClient(clntCfg *config.ClientConfig) (Client, error) {
	baseURL := clntCfg.BaseURL
	if baseURL == "" {
		baseURL = "http://localhost:8080/v1"
	}
	apiKey := clntCfg.APIKey
	if apiKey == "" {
		apiKey = "no-api-key"
	}

	return &chatAPIClient{
		client:   openai.NewClient(option.WithBaseURL(baseURL), option.WithAPIKey(apiKey)),
		provider: clntCfg.Provider,
		name:     clntCfg.Provider,
		models:   map[string]ModelMetadata{},
	}, nil
}

func (clnt *chatAPIClient) Provider() string {
	return clnt.provider
}

func (clnt *chatAPIClient) ProviderName() string {
	return clnt.name
}

func (clnt *chatAPIClient) ListModels() map[string]ModelMetadata {
	return clnt.models
}

func (clnt *chatAPIClient) NewModel(mdlCfg config.ModelConfig,
	tools map[string]tool.Tool) (Model, error) {

	// XXX: mdlCfg.IncludeThoughts

	var mmd ModelMetadata
	if len(clnt.models) > 0 {
		var ok bool
		mmd, ok = clnt.models[strings.SplitN(mdlCfg.Model, ":", 2)[0]]
		if !ok {
			return nil, fmt.Errorf("unknown model: %s", mdlCfg.Model)
		}
	}

	maxTokens := int64(mmd.OutputLimit) / 4
	if mdlCfg.MaxTokens > 0 {
		maxTokens = int64(mdlCfg.MaxTokens)
	}
	if mmd.OutputLimit > 0 && maxTokens > int64(mmd.OutputLimit) {
		return nil, fmt.Errorf("max tokens %d exceeds output limit %d for model %s",
			maxTokens, mmd.OutputLimit, mdlCfg.Model)
	}

	var effort shared.ReasoningEffort
	if mdlCfg.Effort != "" && mdlCfg.Effort != "default" {
		if !clnt.effort {
			return nil, fmt.Errorf("%s: effort is not supported: %s", clnt.provider,
				mdlCfg.Effort)
		}
		var err error
		effort, err = toChatAPIEffort(mdlCfg.Effort)
		if err != nil {
			return nil, err
		}
	}

	return &chatAPIModel{
		clnt:         clnt,
		model:        mdlCfg.Model,
		effort:       effort,
		maxTokens:    maxTokens,
		contextLimit: mmd.ContextLimit,
		inputCost:    mmd.InputCost,
		outputCost:   mmd.OutputCost,
		tools:        tools,
		toolParams:   toOpenAICompatTools(tools),
	}, nil
}

func toChatAPIEffort(effort string) (shared.ReasoningEffort, error) {
	switch effort {
	case "none":
		return shared.ReasoningEffortNone, nil
	case "minimal":
		return shared.ReasoningEffortMinimal, nil
	case "low":
		return shared.ReasoningEffortLow, nil
	case "medium":
		return shared.ReasoningEffortMedium, nil
	case "high":
		return shared.ReasoningEffortHigh, nil
	case "xhigh":
		return shared.ReasoningEffortXhigh, nil
	default:
		return "", fmt.Errorf("effort must be none, minimal, low, medium, high, or xhigh: %s",
			effort)
	}
}

func (clnt *chatAPIClient) NewState() State {
	return &chatAPIState{}
}

func (mdl *chatAPIModel) Generate(ctx context.Context, ast State, trace TraceLevel) ([]ToolCall,
	error) {

	st := ast.(*chatAPIState)

	msgs, txtLen := st.toMessages()

	if trace >= TraceOn {
		fmt.Printf("Trace: %s Chat.Completions.New(", mdl.clnt.name)
		if trace >= TraceVerbose {
			fmt.Printf("%s, %d tools, %d bytes", mdl.model, len(mdl.toolParams), txtLen)
		}
		fmt.Print(") -> ")
	}

	params := openai.ChatCompletionNewParams{
		Model:    mdl.model,
		Messages: msgs,
	}
	if len(mdl.toolParams) > 0 {
		params.Tools = mdl.toolParams
	}
	if mdl.maxTokens > 0 {
		params.MaxCompletionTokens = openai.Int(mdl.maxTokens)
	}
	if mdl.effort != "" {
		params.ReasoningEffort = mdl.effort
	}

	rsp, err := mdl.clnt.client.Chat.Completions.New(ctx, params)
	if trace >= TraceOn {
		fmt.Print(err)
		if trace >= TraceVerbose && rsp != nil {
			fmt.Printf(" tokens: input: %d output: %d total: %d",
				rsp.Usage.PromptTokens, rsp.Usage.CompletionTokens, rsp.Usage.TotalTokens)
		}
		fmt.Println()
	}
	if err != nil {
		return nil, err
	}

	st.inputTokens += rsp.Usage.PromptTokens
	st.outputTokens += rsp.Usage.CompletionTokens
	st.contextTokens = rsp.Usage.PromptTokens + rsp.Usage.CompletionTokens
	st.inputCost += float64(rsp.Usage.PromptTokens) / 10_000 * mdl.inputCost
	st.outputCost += float64(rsp.Usage.CompletionTokens) / 10_000 * mdl.outputCost

	if len(rsp.Choices) == 0 {
		return nil, fmt.Errorf("%s: no choices returned", mdl.clnt.provider)
	}
	if rsp.Choices[0].FinishReason == "length" {
		return nil, fmt.Errorf("max tokens reached: output was truncated")
	}
	msg := rsp.Choices[0].Message

	if msg.Content != "" {
		st.steps = append(st.steps, chatAPIStep{
			typ:     ModelResponseStep,
			content: msg.Content,
		})
	}

	var toolCalls []ToolCall
	for _, tc := range msg.ToolCalls {
		st.steps = append(st.steps, chatAPIStep{
			typ:   ToolCallStep,
			name:  tc.Function.Name,
			id:    tc.ID,
			input: tc.Function.Arguments,
		})
		toolCalls = append(toolCalls, ToolCall{
			Name:  tc.Function.Name,
			ID:    tc.ID,
			Input: []byte(tc.Function.Arguments),
		})
	}

	return toolCalls, nil
}

func toOpenAICompatTools(tools map[string]tool.Tool) []openai.ChatCompletionToolUnionParam {
	var toolParams []openai.ChatCompletionToolUnionParam
	for _, tl := range tool.Sorted(tools) {
		toolParams = append(toolParams,
			openai.ChatCompletionFunctionTool(shared.FunctionDefinitionParam{
				Name:        tl.Name,
				Description: openai_param.NewOpt(tl.Description),
				Parameters:  shared.FunctionParameters(tl.Schema),
			}))
	}

	return toolParams
}

func (mdl *chatAPIModel) ContextLimit() int {
	return mdl.contextLimit
}

func (st *chatAPIState) SystemPrompt(s string) {
	st.systemPrompt = s
}

func (st *chatAPIState) Prompt(s string) {
	st.steps = append(st.steps, chatAPIStep{
		typ:     PromptStep,
		content: s,
	})
}

func (st *chatAPIState) Harness(s string) {
	st.steps = append(st.steps, chatAPIStep{
		typ:     HarnessStep,
		content: s,
	})
}

func (st *chatAPIState) ToolOutput(name, id, out string, isError bool) {
	st.steps = append(st.steps, chatAPIStep{
		typ:     ToolOutputStep,
		name:    name,
		id:      id,
		content: out,
		isError: isError,
	})
}

func (st *chatAPIState) Len() int {
	return len(st.steps)
}

func (st *chatAPIState) Step(n int) Step {
	step := st.steps[n]
	return Step{
		Type:    step.typ,
		Content: step.content,
		Name:    step.name,
		ID:      step.id,
		Input:   []byte(step.input),
		IsError: step.isError,
	}
}

func (st *chatAPIState) Clear() {
	st.steps = st.steps[:0]
}

func (st *chatAPIState) Usage() (int64, int64, int64) {
	return st.inputTokens, st.outputTokens, st.contextTokens
}

func (st *chatAPIState) Cost() (float64, float64) {
	return st.inputCost / 100, st.outputCost / 100
}

func (step chatAPIStep) toolCall() openai.ChatCompletionMessageToolCallUnionParam {
	if step.typ != ToolCallStep {
		panic("must be a tool call step")
	}

	return openai.ChatCompletionMessageToolCallUnionParam{
		OfFunction: &openai.ChatCompletionMessageFunctionToolCallParam{
			ID: step.id,
			Function: openai.ChatCompletionMessageFunctionToolCallFunctionParam{
				Name:      step.name,
				Arguments: step.input,
			},
		},
	}
}

func (st *chatAPIState) toMessages() ([]openai.ChatCompletionMessageParamUnion, int) {
	var msgs []openai.ChatCompletionMessageParamUnion
	var txtLen int

	if st.systemPrompt != "" {
		msgs = append(msgs, openai.SystemMessage(st.systemPrompt))
		txtLen += len(st.systemPrompt)
	}

	for _, step := range st.steps {
		switch step.typ {
		case PromptStep, HarnessStep:
			msgs = append(msgs, openai.UserMessage(step.content))
			txtLen += len(step.content)

		case ModelResponseStep:
			msgs = append(msgs, openai.AssistantMessage(step.content))
			txtLen += len(step.content)

		case ToolCallStep:
			txtLen += len(step.input)
			if len(msgs) == 0 || msgs[len(msgs)-1].OfAssistant == nil {
				msgs = append(msgs, openai.ChatCompletionMessageParamUnion{
					OfAssistant: &openai.ChatCompletionAssistantMessageParam{
						ToolCalls: []openai.ChatCompletionMessageToolCallUnionParam{
							step.toolCall(),
						},
					},
				})
			} else {
				asst := msgs[len(msgs)-1].OfAssistant
				asst.ToolCalls = append(asst.ToolCalls, step.toolCall())
			}

		case ToolOutputStep:
			msgs = append(msgs, openai.ToolMessage(step.content, step.id))
			txtLen += len(step.content)

		case ThinkingStep:
			// No portable Chat Completions field for reasoning; skip on resend.

		default:
			panic(fmt.Sprintf("unexpected step type: %s", step.typ))
		}
	}

	return msgs, txtLen
}
