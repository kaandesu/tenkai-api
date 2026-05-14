package deploy

import (
	"founders-toolkit-api/internal/database"
	"founders-toolkit-api/internal/response"
	"founders-toolkit-api/models"
	"log"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// TriggerDeploy handles POST /companies/:id/deploy
func TriggerDeploy(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		_u, _ := c.Get("user")
		user := _u.(models.User)
		slug := c.Param("id")

		company, err := db.FindCompanyBySlug(slug)
		if err != nil {
			response.Respond(c, http.StatusNotFound, "Company not found", nil)
			return
		}
		if company.UserID != user.ID {
			response.Respond(c, http.StatusForbidden, "Forbidden", nil)
			return
		}

		active, err := db.HasActiveDeployTask(slug)
		if err != nil {
			response.Respond(c, http.StatusInternalServerError, "Failed to check deploy status", nil)
			return
		}
		if active {
			response.Respond(c, http.StatusConflict, "A deployment is already in progress", nil)
			return
		}

		buildTask, err := db.GetLatestBuildTask(slug)
		if err != nil || buildTask.Status != "completed" {
			response.Respond(c, http.StatusBadRequest, "No completed build found — build the project first", nil)
			return
		}

		task := models.DeployTask{
			ID:          uuid.New().String(),
			CompanyID:   company.ID,
			CompanySlug: slug,
			Status:      "queued",
			MaxRetries:  3,
		}
		if err := db.CreateDeployTask(&task); err != nil {
			response.Respond(c, http.StatusInternalServerError, "Failed to queue deployment", nil)
			return
		}

		response.Respond(c, http.StatusAccepted, "Deployment queued", gin.H{"task_id": task.ID})
	}
}

// GetDeployStatus handles GET /companies/:id/deploy/status
func GetDeployStatus(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		_u, _ := c.Get("user")
		user := _u.(models.User)
		slug := c.Param("id")

		company, err := db.FindCompanyBySlug(slug)
		if err != nil {
			response.Respond(c, http.StatusNotFound, "Company not found", nil)
			return
		}
		if company.UserID != user.ID {
			response.Respond(c, http.StatusForbidden, "Forbidden", nil)
			return
		}

		deployment, _ := db.GetCompanyDeployment(slug)
		latestTask, _ := db.GetLatestDeployTask(slug)

		response.Respond(c, http.StatusOK, "Deploy status", gin.H{
			"deployment": deployment,
			"task":       latestTask,
		})
	}
}

// CancelDeploy handles POST /companies/:id/deploy/cancel
func CancelDeploy(db *database.Service, coolifyURL, coolifyToken string) gin.HandlerFunc {
	return func(c *gin.Context) {
		_u, _ := c.Get("user")
		user := _u.(models.User)
		slug := c.Param("id")

		company, err := db.FindCompanyBySlug(slug)
		if err != nil {
			response.Respond(c, http.StatusNotFound, "Company not found", nil)
			return
		}
		if company.UserID != user.ID {
			response.Respond(c, http.StatusForbidden, "Forbidden", nil)
			return
		}

		// Check active task before cancelling so we know if it's in_progress
		latestTask, taskErr := db.GetLatestDeployTask(slug)

		cancelled, err := db.CancelActiveDeployTask(slug)
		if err != nil {
			response.Respond(c, http.StatusInternalServerError, "Failed to cancel deployment", nil)
			return
		}
		if !cancelled {
			response.Respond(c, http.StatusConflict, "No active deployment to cancel", nil)
			return
		}

		// If a worker was actively deploying, also cancel it in Coolify
		if taskErr == nil && latestTask.Status == "in_progress" {
			if deployment, err := db.GetCompanyDeployment(slug); err == nil {
				client := newCancelClient(coolifyURL, coolifyToken)
				if deployUUID, err := client.getLatestDeploymentUUID(deployment.CoolifyAppUUID); err != nil {
					log.Printf("[deploy/cancel] could not fetch latest Coolify deployment for %s: %v", slug, err)
				} else if deployUUID != "" {
					if err := client.cancelDeployment(deployUUID); err != nil {
						log.Printf("[deploy/cancel] Coolify cancel failed for %s deployment %s: %v", slug, deployUUID, err)
					}
				}
			}
		}

		response.Respond(c, http.StatusOK, "Deployment cancelled", nil)
	}
}

// ListDeployTasks handles GET /companies/:id/deploy/tasks
func ListDeployTasks(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		_u, _ := c.Get("user")
		user := _u.(models.User)
		slug := c.Param("id")

		company, err := db.FindCompanyBySlug(slug)
		if err != nil {
			response.Respond(c, http.StatusNotFound, "Company not found", nil)
			return
		}
		if company.UserID != user.ID {
			response.Respond(c, http.StatusForbidden, "Forbidden", nil)
			return
		}

		limit, _ := strconv.Atoi(c.DefaultQuery("limit", "10"))
		offset, _ := strconv.Atoi(c.DefaultQuery("offset", "0"))
		if limit < 1 {
			limit = 1
		}
		if limit > 50 {
			limit = 50
		}
		if offset < 0 {
			offset = 0
		}

		tasks, err := db.ListDeployTasks(slug, limit, offset)
		if err != nil {
			response.Respond(c, http.StatusInternalServerError, "Failed to fetch deployment history", nil)
			return
		}

		response.Respond(c, http.StatusOK, "Deployment tasks", gin.H{
			"tasks":  tasks,
			"limit":  limit,
			"offset": offset,
		})
	}
}

// DeleteDeploy handles DELETE /companies/:id/deploy
func DeleteDeploy(db *database.Service, coolifyURL, coolifyToken string) gin.HandlerFunc {
	return func(c *gin.Context) {
		_u, _ := c.Get("user")
		user := _u.(models.User)
		slug := c.Param("id")

		company, err := db.FindCompanyBySlug(slug)
		if err != nil {
			response.Respond(c, http.StatusNotFound, "Company not found", nil)
			return
		}
		if company.UserID != user.ID {
			response.Respond(c, http.StatusForbidden, "Forbidden", nil)
			return
		}

		deployment, err := db.GetCompanyDeployment(slug)
		if err != nil {
			response.Respond(c, http.StatusNotFound, "No deployment found for this company", nil)
			return
		}
		if deployment.Status == "destroyed" {
			response.Respond(c, http.StatusGone, "Deployment already destroyed", nil)
			return
		}

		// Call Coolify API to delete the app
		client := newDeleteClient(coolifyURL, coolifyToken)
		if err := client.deleteApp(deployment.CoolifyAppUUID); err != nil {
			response.Respond(c, http.StatusInternalServerError, "Failed to delete Coolify app: "+err.Error(), nil)
			return
		}

		if err := db.DeleteCompanyDeployment(slug); err != nil {
			response.Respond(c, http.StatusInternalServerError, "Failed to update deployment status", nil)
			return
		}

		response.Respond(c, http.StatusOK, "Deployment destroyed", nil)
	}
}
