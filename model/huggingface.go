package model

import (
	"os"

	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"

	"github.com/leftmike/gait/llmreg"
)

func newHuggingFaceClient(apiKey string) (Client, error) {
	pvdr, err := llmreg.FindProvider("huggingface")
	if err != nil {
		return nil, err
	}

	if apiKey == "" {
		apiKey = os.Getenv("HF_TOKEN")
	}

	return &chatAPIClient{
		client: openai.NewClient(option.WithAPIKey(apiKey),
			option.WithBaseURL("https://router.huggingface.co/v1")),
		provider: "huggingface",
		name:     pvdr.Name,
		models:   listModels(pvdr),
		effort:   true,
	}, nil
}
