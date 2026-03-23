package companies

import (
	"founders-toolkit-api/internal/database"
	"founders-toolkit-api/internal/response"
	"founders-toolkit-api/models"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
)

func GetAgentTasks(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		_u, _ := c.Get("user")
		user := _u.(models.User)

		agentID := c.Param("agentId")

		tasks, err := db.GetAgentTasks(agentID, user.ID)
		if err != nil {
			response.Respond(c, http.StatusInternalServerError, "Failed to fetch tasks", nil)
			return
		}

		response.Respond(c, http.StatusOK, "Tasks fetched successfully", tasks)
	}
}

func CreateAgentTask(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		_u, _ := c.Get("user")
		user := _u.(models.User)

		agentIDStr := c.Param("agentId")
		agentID, err := strconv.ParseInt(agentIDStr, 10, 64)
		if err != nil {
			response.Respond(c, http.StatusBadRequest, "Invalid agent ID", nil)
			return
		}

		var body struct {
			Title       string      `json:"title" binding:"required"`
			Description string      `json:"description"`
			Status      string      `json:"status"`
			Meta        models.JSONB `json:"meta"`
		}

		if err := c.ShouldBindJSON(&body); err != nil {
			response.Respond(c, http.StatusBadRequest, err.Error(), nil)
			return
		}

		status := body.Status
		if status == "" {
			status = "planned"
		}

		task := models.AgentTask{
			AgentID:     agentID,
			UserID:      user.ID,
			Title:       body.Title,
			Description: body.Description,
			Status:      status,
			Meta:        body.Meta,
		}

		if err := db.CreateAgentTask(&task); err != nil {
			response.Respond(c, http.StatusInternalServerError, "Failed to create task", nil)
			return
		}

		response.Respond(c, http.StatusCreated, "Task created successfully", task)
	}
}
