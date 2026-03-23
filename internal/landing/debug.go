package landing

import (
	"context"
	"fmt"
	"founders-toolkit-api/internal/a2a"
	"founders-toolkit-api/internal/database"
	"founders-toolkit-api/models"
	"log"
	"net/http"
	"os"
	"strconv"
	"time"

	openai "github.com/openai/openai-go/v2"
	"github.com/openai/openai-go/v2/option"

	"github.com/gin-gonic/gin"
)

// DoNotUseOnlyForDebug is an unauthenticated endpoint for local testing.
// It reads an already-generated prompt.txt, calls the OpenAI API directly
// (fast, ~30s) to get the HTML, and saves the result to the DB.
//
// Query params:
//   - prompt_file: path to the prompt.txt (e.g. prompts/<uuid>/prompt.txt)
//   - company_id:  target company ID
//   - user_id:     user ID to associate with the landing page
func DoNotUseOnlyForDebug(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		promptFile := c.Query("prompt_file")
		if promptFile == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "prompt_file is required"})
			return
		}

		companyID, err := strconv.ParseInt(c.Query("company_id"), 10, 64)
		if err != nil || companyID == 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "valid company_id is required"})
			return
		}

		userID, err := strconv.ParseInt(c.Query("user_id"), 10, 64)
		if err != nil || userID == 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "valid user_id is required"})
			return
		}

		promptBytes, err := os.ReadFile(promptFile)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("read prompt file: %v", err)})
			return
		}

		log.Printf("[debug] calling OpenAI directly for company_id=%d user_id=%d", companyID, userID)

		html, err := generateHTMLDirect(string(promptBytes))
		if err != nil {
			log.Printf("[debug] OpenAI error: %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}

		html = a2a.SanitizeHTML(html)
		html = a2a.MinifyHTML(html)

		lp := &models.LandingPage{
			UserID:    userID,
			CompanyID: companyID,
			HTML:      html,
		}
		if err := db.CreateLandingPage(lp); err != nil {
			log.Printf("[debug] db error: %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to save landing page"})
			return
		}

		log.Printf("[debug] saved landing page id=%d", lp.ID)
		c.JSON(http.StatusCreated, gin.H{"id": lp.ID, "html": lp.HTML})
	}
}

func generateHTMLDirect(prompt string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	client := openai.NewClient(option.WithAPIKey(os.Getenv("OPENAI_API_KEY")))

	resp, err := client.Chat.Completions.New(ctx, openai.ChatCompletionNewParams{
		Model: "gpt-4.1",
		Messages: []openai.ChatCompletionMessageParamUnion{
			openai.SystemMessage("You are an expert frontend developer. Follow the instructions exactly. Output ONLY the raw HTML content — no markdown fences, no explanation, no preamble. Your entire response must be valid HTML starting with <!DOCTYPE html>."),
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
