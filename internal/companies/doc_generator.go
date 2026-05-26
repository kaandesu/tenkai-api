package companies

import (
	"context"
	"fmt"
	"os"
	"time"

	"founders-toolkit-api/models"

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

// GenerateCompanyDocs generates the preference doc (markdown) and the structured
// idea_json. Branding and design docs are intentionally no longer generated.
func GenerateCompanyDocs(input DocInput) (preference string, ideaJSON models.JSONB, err error) {
	client := openai.NewClient(option.WithAPIKey(os.Getenv("OPENAI_API_KEY")))

	type strResult struct {
		val string
		err error
	}
	type jsonResult struct {
		val models.JSONB
		err error
	}
	preferenceCh := make(chan strResult, 1)
	ideaCh := make(chan jsonResult, 1)

	go func() {
		val, err := callOpenAI(client, fmt.Sprintf(
			"[keep it short] You are a personalization expert. Generate a personalization and preferences profile in markdown for the following founder.\n\nName: %s\nAbout: %s\nInvolvement Level (1-5): %d\n\nOutput only the markdown document.",
			input.UserName, input.About, input.Involvement,
		))
		preferenceCh <- strResult{val, err}
	}()

	go func() {
		val, err := GenerateIdeaJSON(client, input.CompanyIdea)
		ideaCh <- jsonResult{val, err}
	}()

	pr := <-preferenceCh
	if pr.err != nil {
		return "", nil, pr.err
	}
	ir := <-ideaCh
	if ir.err != nil {
		return "", nil, ir.err
	}

	return pr.val, ir.val, nil
}

const KampaiGeneratedName = "KAMPAI_GENERATED"

func GenerateCompanyName(idea string) (string, error) {
	client := openai.NewClient(option.WithAPIKey(os.Getenv("OPENAI_API_KEY")))
	prompt := "You are a creative naming expert. Generate a single short, catchy, memorable company name for the following product idea. Output only the company name, nothing else.\n\nIdea: " + idea
	return callOpenAI(client, prompt)
}

func PolishIdea(rawIdea string) (string, error) {
	client := openai.NewClient(option.WithAPIKey(os.Getenv("OPENAI_API_KEY")))
	prompt := fmt.Sprintf(
		"You are an editor. The following is a founder's product idea. Fix any typos and grammar mistakes. Make the idea clear and well-written. IMPORTANT: Never suggest implementation details, technologies, frameworks, or HOW it should be built — only clarify WHAT the product is and does. Output only the cleaned-up idea text, no extra commentary.\n\nIdea: %s",
		rawIdea,
	)
	return callOpenAI(client, prompt)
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
