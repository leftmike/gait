package model

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/leftmike/gait/config"
	"github.com/leftmike/gait/llmreg"
	"github.com/leftmike/gait/tool"
)

type Client interface {
	Provider() string
	ProviderName() string
	ListModels() map[string]ModelMetadata
	NewModel(mdlCfg config.ModelConfig, tools map[string]tool.Tool) (Model, error)
	NewState() State
}

type ModelMetadata struct {
	Model        string
	Name         string
	Reasoning    bool
	ContextLimit int
	OutputLimit  int
	InputCost    float64
	OutputCost   float64
}

type Model interface {
	Generate(ctx context.Context, st State, trace TraceLevel) ([]ToolCall, error)
	ContextLimit() int
}

type TraceLevel int

const (
	TraceNone TraceLevel = iota
	TraceOn
	TraceVerbose
)

func (tl *TraceLevel) String() string {
	return strconv.Itoa(int(*tl))
}

func (tl *TraceLevel) Set(s string) error {
	switch s {
	case "true":
		*tl = TraceOn
	case "false":
		*tl = TraceNone
	default:
		n, err := strconv.Atoi(s)
		if err != nil || n < int(TraceNone) || n > int(TraceVerbose) {
			return fmt.Errorf("trace level must be %d to %d: %s", TraceNone, TraceVerbose, s)
		}
		*tl = TraceLevel(n)
	}
	return nil
}

func (tl *TraceLevel) IsBoolFlag() bool {
	return true
}

type ToolCall struct {
	Name  string
	ID    string
	Input []byte
}

type ModelInfo struct {
	Name        string
	DisplayName string    // Optional
	Created     time.Time // Optional
}

type StepType int

const (
	PromptStep StepType = iota
	ModelResponseStep
	ThinkingStep
	ToolCallStep
	ToolOutputStep
	HarnessStep
)

func (st StepType) String() string {
	switch st {
	case PromptStep:
		return "PromptStep"
	case ModelResponseStep:
		return "ModelResponseStep"
	case ThinkingStep:
		return "ThinkingStep"
	case ToolCallStep:
		return "ToolCallStep"
	case ToolOutputStep:
		return "ToolOutputStep"
	case HarnessStep:
		return "HarnessStep"
	default:
		return fmt.Sprintf("StepType(%d)", st)
	}
}

type Step struct {
	Type    StepType
	Content string          // Prompt, ModelResponse, Thinking, ToolOutput, and Harness
	Name    string          // ToolCall and ToolOutput
	ID      string          // ToolCall and ToolOutput
	Input   json.RawMessage // ToolCall
	IsError bool            // ToolOutput
}

type State interface {
	SystemPrompt(s string)
	Prompt(s string)
	ToolOutput(name, id, out string, isError bool)
	Harness(s string)
	Len() int
	Step(n int) Step
	Clear()
	Usage() (int64, int64, int64) // input tokens, output tokens, contextTokens
	Cost() (float64, float64)     // input cost, output cost
}

func NewClient(clntCfg *config.ClientConfig) (Client, error) {
	switch clntCfg.Provider {
	case "anthropic":
		return newAnthropicClient(clntCfg.APIKey)
	case "google":
		return newGoogleClient(clntCfg.APIKey)
	case "huggingface":
		return newHuggingFaceClient(clntCfg.APIKey)
	case "llamacpp":
		return newLlamaCppClient(clntCfg)
	case "ollama":
		return newOllamaClient(clntCfg)
	case "openai":
		return newOpenAIClient(clntCfg.APIKey)
	case "openrouter":
		return newOpenRouterClient(clntCfg.APIKey)
	default:
		return nil, fmt.Errorf("unknown provider: %s", clntCfg.Provider)
	}
}

func listModels(pvdr llmreg.Provider) map[string]ModelMetadata {
	mmdm := map[string]ModelMetadata{}

	cutoff := time.Now().AddDate(0, -12, 0)
	for id, mdl := range pvdr.Models {
		if !mdl.ToolCall || !slices.Contains(mdl.Modalities.Input, "text") ||
			!slices.Contains(mdl.Modalities.Output, "text") {

			continue
		}

		releaseDate, err := time.Parse("2006-01-02", mdl.ReleaseDate)
		if err != nil {
			releaseDate, err = time.Parse("2006-01", mdl.ReleaseDate)
		}
		if err != nil || releaseDate.Before(cutoff) {
			continue
		}

		mmdm[id] = ModelMetadata{
			Model:        mdl.ID,
			Name:         mdl.Name,
			Reasoning:    mdl.Reasoning,
			ContextLimit: mdl.Limit.Context,
			OutputLimit:  mdl.Limit.Output,
			InputCost:    mdl.Cost.Input,
			OutputCost:   mdl.Cost.Output,
		}
	}

	return mmdm
}
