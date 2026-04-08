package schedule

import (
	"founders-toolkit-api/internal/config"
	"founders-toolkit-api/internal/database"
	"founders-toolkit-api/models"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

func computeNextRun(runsPerDay int) time.Time {
	if runsPerDay <= 0 {
		runsPerDay = 1
	}
	interval := 24 * time.Hour / time.Duration(runsPerDay)
	return time.Now().Add(interval)
}

// EnableSchedule handles POST /companies/:id/schedule
func EnableSchedule(db *database.Service, agentCfg *config.AgentsConfig) gin.HandlerFunc {
	return func(c *gin.Context) {
		_u, _ := c.Get("user")
		user := _u.(models.User)

		if !user.RunBackground {
			c.JSON(http.StatusForbidden, gin.H{"error": "background scheduling is not enabled for this account"})
			return
		}

		companyID := c.Param("id")
		company, err := db.GetCompanyByID(companyID, user.ID)
		if err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "company not found"})
			return
		}

		var body struct {
			AgentName  string         `json:"agent_name" binding:"required"`
			RunsPerDay *int           `json:"runs_per_day"`
			Meta       models.JSONB   `json:"meta"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}

		agent := agentCfg.FindAgent(body.AgentName)
		if agent == nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "unknown agent name"})
			return
		}

		runsPerDay := agent.RunsPerDay
		if runsPerDay <= 0 {
			runsPerDay = 1
		}
		if body.RunsPerDay != nil && *body.RunsPerDay > 0 {
			runsPerDay = *body.RunsPerDay
		}

		job := &models.ScheduledJob{
			UserID:     user.ID,
			CompanyID:  company.ID,
			AgentName:  body.AgentName,
			Status:     "active",
			RunsPerDay: runsPerDay,
			NextRunAt:  computeNextRun(runsPerDay),
			Meta:       body.Meta,
		}
		if err := db.CreateScheduledJob(job); err != nil {
			c.JSON(http.StatusConflict, gin.H{"error": "schedule already exists for this agent"})
			return
		}

		c.JSON(http.StatusCreated, job)
	}
}

// ListSchedules handles GET /companies/:id/schedule
func ListSchedules(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		_u, _ := c.Get("user")
		user := _u.(models.User)

		companyID := c.Param("id")
		if _, err := db.GetCompanyByID(companyID, user.ID); err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "company not found"})
			return
		}

		jobs, err := db.GetScheduledJobsByCompany(companyID, user.ID)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch schedules"})
			return
		}

		c.JSON(http.StatusOK, gin.H{"count": len(jobs), "schedules": jobs})
	}
}

// UpdateSchedule handles PATCH /companies/:id/schedule/:agentName
func UpdateSchedule(db *database.Service, agentCfg *config.AgentsConfig) gin.HandlerFunc {
	return func(c *gin.Context) {
		_u, _ := c.Get("user")
		user := _u.(models.User)

		companyID := c.Param("id")
		agentName := c.Param("agentName")

		if _, err := db.GetCompanyByID(companyID, user.ID); err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "company not found"})
			return
		}

		jobs, err := db.GetScheduledJobsByCompany(companyID, user.ID)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch schedules"})
			return
		}

		var job *models.ScheduledJob
		for i := range jobs {
			if jobs[i].AgentName == agentName {
				job = &jobs[i]
				break
			}
		}
		if job == nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "schedule not found"})
			return
		}

		var body struct {
			Action     string `json:"action"`
			RunsPerDay *int   `json:"runs_per_day"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}

		updates := map[string]any{"updated_at": time.Now()}

		switch body.Action {
		case "resume":
			if job.Status != "paused" && job.Status != "paused_no_credits" {
				c.JSON(http.StatusBadRequest, gin.H{"error": "job is not paused"})
				return
			}
			rpd := job.RunsPerDay
			if body.RunsPerDay != nil && *body.RunsPerDay > 0 {
				rpd = *body.RunsPerDay
				updates["runs_per_day"] = rpd
			}
			updates["status"] = "active"
			updates["next_run_at"] = computeNextRun(rpd)

		case "pause":
			if job.Status != "active" {
				c.JSON(http.StatusBadRequest, gin.H{"error": "job is not active"})
				return
			}
			updates["status"] = "paused"

		case "":
			if body.RunsPerDay != nil && *body.RunsPerDay > 0 {
				updates["runs_per_day"] = *body.RunsPerDay
				updates["next_run_at"] = computeNextRun(*body.RunsPerDay)
			}

		default:
			c.JSON(http.StatusBadRequest, gin.H{"error": "unknown action, use 'resume' or 'pause'"})
			return
		}

		if err := db.UpdateScheduledJob(job.ID, updates); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update schedule"})
			return
		}

		updated, _ := db.GetScheduledJobByID(job.ID)
		c.JSON(http.StatusOK, updated)
	}
}

// DisableSchedule handles DELETE /companies/:id/schedule/:agentName
func DisableSchedule(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		_u, _ := c.Get("user")
		user := _u.(models.User)

		companyID := c.Param("id")
		agentName := c.Param("agentName")

		if _, err := db.GetCompanyByID(companyID, user.ID); err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "company not found"})
			return
		}

		jobs, err := db.GetScheduledJobsByCompany(companyID, user.ID)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch schedules"})
			return
		}

		var job *models.ScheduledJob
		for i := range jobs {
			if jobs[i].AgentName == agentName {
				job = &jobs[i]
				break
			}
		}
		if job == nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "schedule not found"})
			return
		}

		if err := db.UpdateScheduledJob(job.ID, map[string]any{"status": "disabled", "updated_at": time.Now()}); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to disable schedule"})
			return
		}

		c.JSON(http.StatusOK, gin.H{"status": "disabled"})
	}
}
