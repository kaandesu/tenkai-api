package companies

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	openai "github.com/openai/openai-go/v2"
	"github.com/openai/openai-go/v2/option"
)

type DocInput struct {
	UserName       string
	About          string
	CompanyName    string
	CompanyIdea    string
	Involvement    int
	BrandVibe      string
	SelectedColors []string
}

func GenerateCompanyDocs(input DocInput) (branding, design, preference string, err error) {
	client := openai.NewClient(option.WithAPIKey(os.Getenv("OPENAI_API_KEY")))

	branding, err = callOpenAI(client, fmt.Sprintf(
		"[keep it short] You are a brand strategist. Generate a branding identity guide in markdown for the following company.\n\nCompany Name: %s\nCompany Idea: %s\nBrand Vibe: %s\n\nOutput only the markdown document.",
		input.CompanyName, input.CompanyIdea, input.BrandVibe,
	))
	if err != nil {
		return
	}

	design, err = callOpenAI(client, fmt.Sprintf(
		"[keep it short] You are a UI/UX designer. Generate a design system guide in markdown for the following brand.\n\nBrand Vibe: %s\nSelected Colors: %s\n\nOutput only the markdown document.",
		input.BrandVibe, strings.Join(input.SelectedColors, ", "),
	))
	if err != nil {
		return
	}

	preference, err = callOpenAI(client, fmt.Sprintf(
		"[keep it short] You are a personalization expert. Generate a personalization and preferences profile in markdown for the following founder.\n\nName: %s\nAbout: %s\nInvolvement Level (1-5): %d\n\nOutput only the markdown document.",
		input.UserName, input.About, input.Involvement,
	))
	return
}

func callOpenAI(client openai.Client, prompt string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()

	resp, err := client.Chat.Completions.New(ctx, openai.ChatCompletionNewParams{
		Model: "gpt-4.1-mini",
		Messages: []openai.ChatCompletionMessageParamUnion{
			openai.UserMessage(prompt),
		},
	})
	if err != nil {
		return "", fmt.Errorf("OpenAI API error: %w", err)
	}
	if len(resp.Choices) == 0 {
		return "", fmt.Errorf("OpenAI returned no choices")
	}
	return resp.Choices[0].Message.Content, nil
}
