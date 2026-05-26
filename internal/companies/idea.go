package companies

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"

	"founders-toolkit-api/internal/database"
	"founders-toolkit-api/internal/response"
	"founders-toolkit-api/models"

	"github.com/gin-gonic/gin"
	openai "github.com/openai/openai-go/v2"
	"github.com/openai/openai-go/v2/option"
)

// IdeaListItem is a titled entry used for customer profiles and market entry.
type IdeaListItem struct {
	Title string `json:"title"`
	Info  string `json:"info"`
}

// IdeaJSON is the structured representation of a company's idea, stored in
// company_docs.idea_json and rendered by the Idea page. viability and sources
// are intentionally left empty for now — the UI hides them.
type IdeaJSON struct {
	Idea             string           `json:"idea"`
	Problem          string           `json:"problem"`
	Solution         string           `json:"solution"`
	Edge             string           `json:"edge"`
	CustomerProfiles []IdeaListItem   `json:"customer_profiles"`
	MarketEntry      []IdeaListItem   `json:"market_entry"`
	Viability        *json.RawMessage `json:"viability"`
	Sources          []json.RawMessage `json:"sources"`
}

const ideaJSONPrompt = `You are a startup strategist. Given a founder's product idea, produce a structured analysis as STRICT JSON.

Return ONLY a JSON object (no markdown, no code fences, no commentary) with exactly these keys:
- "idea": a crisp one-to-two sentence restatement of the core idea.
- "problem": the core problem being solved (1-2 sentences).
- "solution": how the product solves it (1-2 sentences).
- "edge": the unfair advantage / why this wins (1-2 sentences).
- "customer_profiles": array of 2-3 objects, each {"title": short ICP name, "info": one sentence about their pain/need}.
- "market_entry": array of 1-2 objects, each {"title": short market/region name, "info": one sentence on why enter there}.

Keep every string concise. Do not invent metrics or sources.

Founder's idea:
%s`

// GenerateIdeaJSON produces a structured idea_json from the founder's idea text.
func GenerateIdeaJSON(client openai.Client, companyIdea string) (models.JSONB, error) {
	raw, err := callOpenAI(client, fmt.Sprintf(ideaJSONPrompt, companyIdea))
	if err != nil {
		return nil, err
	}

	cleaned := stripJSONFences(raw)

	var parsed IdeaJSON
	if err := json.Unmarshal([]byte(cleaned), &parsed); err != nil {
		return nil, fmt.Errorf("failed to parse idea JSON from model: %w", err)
	}
	// viability and sources stay empty for now.
	parsed.Viability = nil
	parsed.Sources = []json.RawMessage{}

	out, err := json.Marshal(parsed)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal idea JSON: %w", err)
	}
	return models.JSONB(out), nil
}

// GenerateIdeaJSONFromIdea is a convenience wrapper that builds its own client.
func GenerateIdeaJSONFromIdea(companyIdea string) (models.JSONB, error) {
	client := openai.NewClient(option.WithAPIKey(os.Getenv("OPENAI_API_KEY")))
	return GenerateIdeaJSON(client, companyIdea)
}

type ideaJSONResponse struct {
	IdeaJSON models.JSONB `json:"idea_json"`
	Locked   bool         `json:"locked"`
}

// GetIdeaJSON returns the owner's structured idea_json. If the company has no
// idea_json yet (e.g. a company created before this feature), it is lazily
// generated from the stored company_idea, persisted, and returned. The response
// also carries a `locked` flag — true once any build task exists for the company,
// after which the idea can no longer be revised.
func GetIdeaJSON(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		_u, _ := c.Get("user")
		user := _u.(models.User)

		companyID := c.Param("id")

		company, err := db.GetCompanyByID(companyID, user.ID)
		if err != nil {
			response.Respond(c, http.StatusNotFound, "Company not found", nil)
			return
		}

		doc, err := db.GetCompanyDoc(companyID, user.ID)
		if err != nil {
			response.Respond(c, http.StatusNotFound, "Company docs not found", nil)
			return
		}

		if len(doc.IdeaJSON) == 0 || string(doc.IdeaJSON) == "null" {
			generated, genErr := GenerateIdeaJSONFromIdea(doc.CompanyIdea)
			if genErr != nil {
				response.Respond(c, http.StatusInternalServerError, "Failed to generate idea", nil)
				return
			}
			if saveErr := db.UpdateCompanyDocIdeaJSON(companyID, user.ID, generated); saveErr != nil {
				response.Respond(c, http.StatusInternalServerError, "Failed to save idea", nil)
				return
			}
			doc.IdeaJSON = generated
		}

		locked := false
		if company.Slug != "" {
			if has, lockErr := db.HasAnyBuildTask(company.Slug); lockErr == nil {
				locked = has
			}
		}

		response.Respond(c, http.StatusOK, "Idea fetched successfully", ideaJSONResponse{
			IdeaJSON: doc.IdeaJSON,
			Locked:   locked,
		})
	}
}

func stripJSONFences(s string) string {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "```") {
		s = strings.TrimPrefix(s, "```json")
		s = strings.TrimPrefix(s, "```")
		s = strings.TrimSuffix(s, "```")
	}
	return strings.TrimSpace(s)
}
