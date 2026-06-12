package chat

import (
	"context"
	"encoding/json"
	"fmt"
	"founders-toolkit-api/internal/auth"
	"founders-toolkit-api/internal/config"
	"founders-toolkit-api/internal/database"
	"founders-toolkit-api/models"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"github.com/nlpodyssey/openai-agents-go/agents"
	"github.com/openai/openai-go/v2/responses"
)

var allowedOrigins = []string{
	"https://trykampai.agentcompany.cloud",
	"https://kampai.dev",
	"https://agentcompany.cloud",
	"https://app.kampai.dev",
	"https://demo.kampai.dev",
	"https://try.kampai.dev",
	"https://tenkai.kampai.dev",
}

const maxChatHistory = 50

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool {
		if os.Getenv("APP_ENV") == "development" {
			return true
		}
		origin := r.Header.Get("Origin")
		for _, o := range allowedOrigins {
			if o == origin {
				return true
			}
		}
		return false
	},
}

func HandleWebSocket(db *database.Service, agentCfg *config.AgentsConfig, appCfg *config.AppConfig) gin.HandlerFunc {
	return func(c *gin.Context) {
		// Auth via query param (browsers can't set WS headers)
		token := c.Query("token")
		if token == "" {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "token required"})
			return
		}

		claims, err := auth.ParseToken(token)
		if err != nil {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid token"})
			return
		}

		user, err := db.FindUserById(claims.Subject)
		if err != nil || user.ID == 0 {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "user not found"})
			return
		}

		conn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
		if err != nil {
			log.Printf("[chat] websocket upgrade error: %v", err)
			return
		}
		defer conn.Close()

		var wsMu sync.Mutex
		writeJSON := func(msg ServerMessage) error {
			wsMu.Lock()
			defer wsMu.Unlock()
			return conn.WriteJSON(msg)
		}

		writeError := func(errMsg string) {
			_ = writeJSON(ServerMessage{Type: MsgTypeError, Content: errMsg})
		}

		// Wait for init message
		var initMsg ClientMessage
		if err := conn.ReadJSON(&initMsg); err != nil {
			log.Printf("[chat] read init error: %v", err)
			return
		}
		if initMsg.Type != MsgTypeInit || initMsg.CompanyID == 0 {
			writeError("first message must be {\"type\":\"init\",\"company_id\":N}")
			return
		}

		// Validate company ownership
		companyIDStr := fmt.Sprintf("%d", initMsg.CompanyID)
		company, err := db.GetCompanyByID(companyIDStr, user.ID)
		if err != nil {
			writeError("company not found or access denied")
			return
		}

		log.Printf("[chat] session started: user=%d company=%d (%s)", user.ID, company.ID, company.Name)

		// Send chat history
		history, err := db.GetRecentChatMessages(user.ID, company.ID, maxChatHistory)
		if err != nil {
			log.Printf("[chat] load history error: %v", err)
			history = nil
		}

		historyMsgs := make([]HistoryMessage, len(history))
		for i, m := range history {
			historyMsgs[i] = HistoryMessage{
				Role: m.Role, Content: m.Content, CreatedAt: m.CreatedAt,
			}
		}
		if err := writeJSON(ServerMessage{Type: MsgTypeHistory, Messages: historyMsgs}); err != nil {
			log.Printf("[chat] send history error: %v", err)
			return
		}

		// Message loop
		baseCtx, cancel := context.WithCancel(context.Background())
		defer cancel()

		for {
			var msg ClientMessage
			if err := conn.ReadJSON(&msg); err != nil {
				if websocket.IsCloseError(err, websocket.CloseNormalClosure, websocket.CloseGoingAway) {
					log.Printf("[chat] client disconnected: user=%d", user.ID)
				} else {
					log.Printf("[chat] read error: %v", err)
				}
				return
			}

			if msg.Type != MsgTypeMessage || strings.TrimSpace(msg.Content) == "" {
				writeError("expected {\"type\":\"message\",\"content\":\"...\"}")
				continue
			}

			// Save user message
			userMsg := &models.ChatMessage{
				UserID: user.ID, CompanyID: company.ID,
				Role: "user", Content: msg.Content,
			}
			if err := db.SaveChatMessage(userMsg); err != nil {
				log.Printf("[chat] save user msg error: %v", err)
			}

			// Inject navigate callback so the navigate_to_page tool can inject
			// a <cmd> tag into the stream. Frontend detects it, hides it, and navigates.
			ctx := context.WithValue(baseCtx, navigateFnKey{}, func(route string) {
				cmd := fmt.Sprintf(`<cmd>{"action":"navigate","route":"%s"}</cmd>`, route)
				if err := writeJSON(ServerMessage{Type: MsgTypeStreamDelta, Content: cmd}); err != nil {
					log.Printf("[chat] navigate cmd write error: %v", err)
				}
			})

			// Inject idea-update callback so update_idea_json can stream an
			// <idea_update> tag. Frontend detects it, hides it, and live-updates
			// the Idea page with the new idea_json.
			ctx = context.WithValue(ctx, ideaUpdateFnKey{}, func(idea string) {
				tag := fmt.Sprintf(`<idea_update>%s</idea_update>`, idea)
				if err := writeJSON(ServerMessage{Type: MsgTypeStreamDelta, Content: tag}); err != nil {
					log.Printf("[chat] idea_update write error: %v", err)
				}
			})

			// Inject open-agent-view callback so open_agent_view can stream a
			// <cmd> tag. Frontend detects it, hides it, navigates to /workspace,
			// focuses the agent, selects the tab/platform, and closes the sidebar.
			ctx = context.WithValue(ctx, openViewFnKey{}, func(agent, tab, platform string) {
				cmd := fmt.Sprintf(`<cmd>{"action":"open_agent_view","agent":"%s","tab":"%s","platform":"%s"}</cmd>`, agent, tab, platform)
				if err := writeJSON(ServerMessage{Type: MsgTypeStreamDelta, Content: cmd}); err != nil {
					log.Printf("[chat] open_agent_view cmd write error: %v", err)
				}
			})

			// Run agent with streaming
			assistantContent, err := runAgentStreamed(ctx, db, user.ID, company.ID, company.Name, agentCfg, appCfg, writeJSON)
			if err != nil {
				log.Printf("[chat] agent error: %v", err)
				writeError("Something went wrong while processing your message.")
				continue
			}

			// Save assistant message
			assistantMsg := &models.ChatMessage{
				UserID: user.ID, CompanyID: company.ID,
				Role: "assistant", Content: assistantContent,
			}
			if err := db.SaveChatMessage(assistantMsg); err != nil {
				log.Printf("[chat] save assistant msg error: %v", err)
			}

			// Trim to rolling window
			if err := db.TrimChatMessages(user.ID, company.ID, maxChatHistory); err != nil {
				log.Printf("[chat] trim error: %v", err)
			}
		}
	}
}

func runAgentStreamed(
	ctx context.Context,
	db *database.Service,
	userID, companyID int64,
	companyName string,
	agentCfg *config.AgentsConfig,
	appCfg *config.AppConfig,
	writeJSON func(ServerMessage) error,
) (string, error) {
	agent := NewChatAgent(db, userID, companyID, companyName, agentCfg, appCfg)

	// Build input items from chat history
	history, err := db.GetRecentChatMessages(userID, companyID, maxChatHistory)
	if err != nil {
		return "", fmt.Errorf("load history: %w", err)
	}

	items := make([]agents.TResponseInputItem, 0, len(history))
	for _, m := range history {
		role := responses.EasyInputMessageRoleUser
		if m.Role == "assistant" {
			role = responses.EasyInputMessageRoleAssistant
		}
		items = append(items, responses.ResponseInputItemParamOfMessage(m.Content, role))
	}

	// Signal stream start
	if err := writeJSON(ServerMessage{Type: MsgTypeStreamStart}); err != nil {
		return "", fmt.Errorf("write stream_start: %w", err)
	}

	events, errCh, err := agents.RunInputStreamedChan(ctx, agent, items)
	if err != nil {
		return "", fmt.Errorf("run agent: %w", err)
	}

	var fullText strings.Builder

	for event := range events {
		switch ev := event.(type) {
		case agents.RawResponsesStreamEvent:
			if ev.Data.Type == "response.output_text.delta" {
				delta := ev.Data.Delta
				fullText.WriteString(delta)
				if writeErr := writeJSON(ServerMessage{Type: MsgTypeStreamDelta, Content: delta}); writeErr != nil {
					log.Printf("[chat] write delta error: %v", writeErr)
					return fullText.String(), writeErr
				}
			}
		}
	}

	// Check for streaming errors
	if streamErr := <-errCh; streamErr != nil {
		return fullText.String(), fmt.Errorf("stream error: %w", streamErr)
	}

	// Send stream end with full content
	content := fullText.String()
	_ = writeJSON(ServerMessage{Type: MsgTypeStreamEnd, Content: content})

	return content, nil
}

// MarshalJSON for ServerMessage to omit empty fields cleanly.
func (m ServerMessage) MarshalJSON() ([]byte, error) {
	type Alias ServerMessage
	raw := struct {
		Alias
		Messages *[]HistoryMessage `json:"messages,omitempty"`
	}{
		Alias: Alias(m),
	}
	if len(m.Messages) > 0 {
		raw.Messages = &m.Messages
	} else {
		raw.Messages = nil
	}
	return json.Marshal(raw)
}

// ClearChatMessages permanently deletes the CEO chat conversation for a company.
// Used by the frontend to start fresh (e.g. after guided onboarding completes).
func ClearChatMessages(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		user := c.MustGet("user").(models.User)
		companyIDStr := c.Param("id")

		company, err := db.GetCompanyByID(companyIDStr, user.ID)
		if err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "company not found or access denied"})
			return
		}

		if err := db.DeleteChatMessages(user.ID, company.ID); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to clear chat"})
			return
		}

		c.JSON(http.StatusOK, gin.H{"status": "cleared"})
	}
}
