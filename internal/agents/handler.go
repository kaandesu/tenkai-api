package agents

import (
	"founders-toolkit-api/internal/database"
	"founders-toolkit-api/internal/response"
	"founders-toolkit-api/models"
	"net/http"

	"github.com/gin-gonic/gin"
)

func CreateAgent(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		_u, _ := c.Get("user")
		user := _u.(models.User)

		var body struct {
			Name          string      `json:"name" binding:"required"`
			Description   string      `json:"description"`
			Role          string      `json:"role"`
			Settings      models.JSONB `json:"settings"`
			Configuration models.JSONB `json:"configuration"`
		}

		if err := c.ShouldBindJSON(&body); err != nil {
			response.Respond(c, http.StatusBadRequest, err.Error(), nil)
			return
		}

		agent := models.Agent{
			UserID:        user.ID,
			Name:          body.Name,
			Description:   body.Description,
			Role:          body.Role,
			Settings:      body.Settings,
			Configuration: body.Configuration,
		}

		if err := db.CreateAgent(&agent); err != nil {
			response.Respond(c, http.StatusInternalServerError, "Failed to create agent", nil)
			return
		}

		response.Respond(c, http.StatusCreated, "Agent created successfully", agent)
	}
}

func GetAgents(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		_u, _ := c.Get("user")
		user := _u.(models.User)

		agents, err := db.GetAgentsByUserID(user.ID)
		if err != nil {
			response.Respond(c, http.StatusInternalServerError, "Failed to fetch agents", nil)
			return
		}

		response.Respond(c, http.StatusOK, "Agents fetched successfully", agents)
	}
}

func GetAgent(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		_u, _ := c.Get("user")
		user := _u.(models.User)

		id := c.Param("id")

		agent, err := db.GetAgentByID(id, user.ID)
		if err != nil {
			response.Respond(c, http.StatusNotFound, "Agent not found", nil)
			return
		}

		response.Respond(c, http.StatusOK, "Agent fetched successfully", agent)
	}
}

func DeleteAgent(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		_u, _ := c.Get("user")
		user := _u.(models.User)

		id := c.Param("id")

		if err := db.DeleteAgent(id, user.ID); err != nil {
			response.Respond(c, http.StatusNotFound, "Agent not found", nil)
			return
		}

		response.Respond(c, http.StatusOK, "Agent deleted successfully", nil)
	}
}

func EditAgent(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		_u, _ := c.Get("user")
		user := _u.(models.User)

		id := c.Param("id")

		var body struct {
			Name          *string       `json:"name"`
			Description   *string       `json:"description"`
			Role          *string       `json:"role"`
			Settings      *models.JSONB `json:"settings"`
			Configuration *models.JSONB `json:"configuration"`
		}

		if err := c.ShouldBindJSON(&body); err != nil {
			response.Respond(c, http.StatusBadRequest, err.Error(), nil)
			return
		}

		updates := map[string]any{}
		if body.Name != nil {
			updates["name"] = *body.Name
		}
		if body.Description != nil {
			updates["description"] = *body.Description
		}
		if body.Role != nil {
			updates["role"] = *body.Role
		}
		if body.Settings != nil {
			updates["settings"] = *body.Settings
		}
		if body.Configuration != nil {
			updates["configuration"] = *body.Configuration
		}

		agent, err := db.UpdateAgent(id, user.ID, updates)
		if err != nil {
			response.Respond(c, http.StatusNotFound, "Agent not found", nil)
			return
		}

		response.Respond(c, http.StatusOK, "Agent updated successfully", agent)
	}
}
