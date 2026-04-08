package scheduler

import (
	"bytes"
	"encoding/json"
	"fmt"
	"founders-toolkit-api/internal/config"
	"founders-toolkit-api/internal/database"
	"founders-toolkit-api/models"
	"log"
	"math/rand"
	"net/http"
	"time"
)

type Scheduler struct {
	db           *database.Service
	agentCfg     *config.AgentsConfig
	appCfg       *config.AppConfig
	httpClient   *http.Client
	apiBaseURL   string
	secret       string
	jitterWindow time.Duration
}

func New(db *database.Service, agentCfg *config.AgentsConfig, appCfg *config.AppConfig, apiBaseURL, secret string) *Scheduler {
	jitterMinutes := appCfg.Scheduler.JitterWindowMinutes
	if jitterMinutes <= 0 {
		jitterMinutes = 10
	}

	return &Scheduler{
		db:           db,
		agentCfg:     agentCfg,
		appCfg:       appCfg,
		httpClient:   &http.Client{Timeout: 30 * time.Second},
		apiBaseURL:   apiBaseURL,
		secret:       secret,
		jitterWindow: time.Duration(jitterMinutes) * time.Minute,
	}
}

// Tick is called every interval by gocron. It queries for due jobs and dispatches them
// with random jitter spread across the configured window.
func (s *Scheduler) Tick() {
	jobs, err := s.db.GetDueJobs(s.jitterWindow)
	if err != nil {
		log.Printf("[scheduler] error fetching due jobs: %v", err)
		return
	}
	if len(jobs) == 0 {
		return
	}
	log.Printf("[scheduler] found %d due job(s)", len(jobs))

	maxJitterSeconds := int(s.jitterWindow.Seconds())
	if maxJitterSeconds <= 0 {
		maxJitterSeconds = 1
	}

	for _, job := range jobs {
		job := job
		jitter := time.Duration(rand.Intn(maxJitterSeconds)) * time.Second
		jitter = time.Second

		time.AfterFunc(jitter, func() {
			log.Printf("[scheduler] dispatching job %d (agent=%s, company=%d, user=%d)",
				job.ID, job.AgentName, job.CompanyID, job.UserID)

			statusCode, err := s.dispatch(job)
			nextRun := computeNextRun(job.RunsPerDay)
			lastStatus := "completed"

			if err != nil {
				log.Printf("[scheduler] job %d dispatch error: %v", job.ID, err)
				lastStatus = "failed"
			} else if statusCode == http.StatusPaymentRequired {
				log.Printf("[scheduler] job %d paused — no credits", job.ID)
				lastStatus = "no_credits"
				_ = s.db.UpdateScheduledJob(job.ID, map[string]any{"status": "paused_no_credits"})
			} else if statusCode != http.StatusAccepted {
				log.Printf("[scheduler] job %d unexpected status %d", job.ID, statusCode)
				lastStatus = fmt.Sprintf("http_%d", statusCode)
			}

			if markErr := s.db.MarkJobRun(job.ID, lastStatus, nextRun); markErr != nil {
				log.Printf("[scheduler] job %d failed to mark run: %v", job.ID, markErr)
			}
		})
	}
}

func (s *Scheduler) dispatch(job models.ScheduledJob) (int, error) {
	body := struct {
		UserID    int64           `json:"user_id"`
		CompanyID int64           `json:"company_id"`
		AgentName string          `json:"agent_name"`
		Meta      json.RawMessage `json:"meta"`
	}{
		UserID:    job.UserID,
		CompanyID: job.CompanyID,
		AgentName: job.AgentName,
		Meta:      json.RawMessage(job.Meta),
	}
	if body.Meta == nil {
		body.Meta = json.RawMessage("{}")
	}

	jsonBody, err := json.Marshal(body)
	if err != nil {
		return 0, fmt.Errorf("marshal body: %w", err)
	}

	req, err := http.NewRequest("POST", s.apiBaseURL+"/internal/schedule/run", bytes.NewReader(jsonBody))
	if err != nil {
		return 0, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Scheduler-Secret", s.secret)

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return 0, fmt.Errorf("http request: %w", err)
	}
	defer resp.Body.Close()

	return resp.StatusCode, nil
}

func computeNextRun(runsPerDay int) time.Time {
	if runsPerDay <= 0 {
		runsPerDay = 1
	}
	interval := 24 * time.Hour / time.Duration(runsPerDay)
	return time.Now().Add(interval)
}
