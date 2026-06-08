package chat

import (
	"context"
	"fmt"
	"founders-toolkit-api/internal/auth"
	"founders-toolkit-api/internal/config"
	"founders-toolkit-api/internal/database"
	"founders-toolkit-api/models"
	"log"
	"net/http"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"github.com/nlpodyssey/openai-agents-go/agents"
	"github.com/openai/openai-go/v2/responses"
)

// HandleTenkaiWebSocket is the project-scoped Tenkai agent socket (GET /ws/agent).
// init: {"type":"init","project_slug":"..."} — empty slug = the General thread.
func HandleTenkaiWebSocket(db *database.Service, appCfg *config.AppConfig) gin.HandlerFunc {
	return func(c *gin.Context) {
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
			log.Printf("[agent] websocket upgrade error: %v", err)
			return
		}
		defer conn.Close()

		var wsMu sync.Mutex
		writeJSON := func(msg ServerMessage) error {
			wsMu.Lock()
			defer wsMu.Unlock()
			return conn.WriteJSON(msg)
		}
		writeError := func(m string) { _ = writeJSON(ServerMessage{Type: MsgTypeError, Content: m}) }

		// Init — resolve the (optional) project thread.
		var initMsg ClientMessage
		if err := conn.ReadJSON(&initMsg); err != nil {
			log.Printf("[agent] read init error: %v", err)
			return
		}
		if initMsg.Type != MsgTypeInit {
			writeError("first message must be {\"type\":\"init\",\"project_slug\":\"...\"}")
			return
		}

		var project *models.Project
		var projectID *int64
		if strings.TrimSpace(initMsg.ProjectSlug) != "" {
			p, err := db.GetProjectBySlugForUser(initMsg.ProjectSlug, user.ID)
			if err != nil {
				writeError("project not found or access denied")
				return
			}
			project = &p
			projectID = &p.ID
		}
		log.Printf("[agent] session: user=%d project=%v", user.ID, initMsg.ProjectSlug)

		// History
		history, err := db.GetTenkaiMessages(user.ID, projectID, maxChatHistory)
		if err != nil {
			history = nil
		}
		hist := make([]HistoryMessage, len(history))
		for i, m := range history {
			hist[i] = HistoryMessage{Role: m.Role, Content: m.Content, CreatedAt: m.CreatedAt}
		}
		if err := writeJSON(ServerMessage{Type: MsgTypeHistory, Messages: hist}); err != nil {
			return
		}

		baseCtx, cancel := context.WithCancel(context.Background())
		defer cancel()

		for {
			var msg ClientMessage
			if err := conn.ReadJSON(&msg); err != nil {
				if websocket.IsCloseError(err, websocket.CloseNormalClosure, websocket.CloseGoingAway) {
					log.Printf("[agent] client disconnected: user=%d", user.ID)
				} else {
					log.Printf("[agent] read error: %v", err)
				}
				return
			}
			if msg.Type != MsgTypeMessage || strings.TrimSpace(msg.Content) == "" {
				writeError("expected {\"type\":\"message\",\"content\":\"...\"}")
				continue
			}

			if err := db.SaveTenkaiMessage(&models.TenkaiMessage{
				UserID: user.ID, ProjectID: projectID, Role: "user", Content: msg.Content,
			}); err != nil {
				log.Printf("[agent] save user msg error: %v", err)
			}

			assistant, err := runTenkaiAgentStreamed(baseCtx, db, user.ID, project, projectID, appCfg, writeJSON)
			if err != nil {
				log.Printf("[agent] run error: %v", err)
				writeError("Something went wrong while processing your message.")
				continue
			}

			if err := db.SaveTenkaiMessage(&models.TenkaiMessage{
				UserID: user.ID, ProjectID: projectID, Role: "assistant", Content: assistant,
			}); err != nil {
				log.Printf("[agent] save assistant msg error: %v", err)
			}
			_ = db.TrimTenkaiMessages(user.ID, projectID, maxChatHistory)
		}
	}
}

func runTenkaiAgentStreamed(
	ctx context.Context,
	db *database.Service,
	userID int64,
	project *models.Project,
	projectID *int64,
	appCfg *config.AppConfig,
	writeJSON func(ServerMessage) error,
) (string, error) {
	agent := NewTenkaiAgent(db, userID, project, appCfg)

	history, err := db.GetTenkaiMessages(userID, projectID, maxChatHistory)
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

	if err := writeJSON(ServerMessage{Type: MsgTypeStreamStart}); err != nil {
		return "", err
	}

	events, errCh, err := agents.RunInputStreamedChan(ctx, agent, items)
	if err != nil {
		return "", fmt.Errorf("run agent: %w", err)
	}

	var full strings.Builder
	for event := range events {
		switch ev := event.(type) {
		case agents.RawResponsesStreamEvent:
			if ev.Data.Type == "response.output_text.delta" {
				full.WriteString(ev.Data.Delta)
				if writeErr := writeJSON(ServerMessage{Type: MsgTypeStreamDelta, Content: ev.Data.Delta}); writeErr != nil {
					return full.String(), writeErr
				}
			}
		}
	}
	if streamErr := <-errCh; streamErr != nil {
		return full.String(), fmt.Errorf("stream error: %w", streamErr)
	}
	content := full.String()
	_ = writeJSON(ServerMessage{Type: MsgTypeStreamEnd, Content: content})
	return content, nil
}

// ClearTenkaiThread handles DELETE /agent/messages?project_slug= (empty = General).
func ClearTenkaiThread(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		user := c.MustGet("user").(models.User)
		var projectID *int64
		if slug := strings.TrimSpace(c.Query("project_slug")); slug != "" {
			p, err := db.GetProjectBySlugForUser(slug, user.ID)
			if err != nil {
				c.JSON(http.StatusNotFound, gin.H{"error": "project not found"})
				return
			}
			projectID = &p.ID
		}
		if err := db.DeleteTenkaiMessages(user.ID, projectID); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to clear thread"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "cleared"})
	}
}
