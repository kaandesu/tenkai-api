package deployer

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
)

type CoolifyClient struct {
	baseURL         string
	token           string
	projectUUID     string
	environmentUUID string
	serverUUID      string
	privateKeyUUID  string
	httpClient      *http.Client
}

func NewCoolifyClient(baseURL, token, projectUUID, environmentUUID, serverUUID, privateKeyUUID string) *CoolifyClient {
	return &CoolifyClient{
		baseURL:         strings.TrimRight(baseURL, "/"),
		token:           token,
		projectUUID:     projectUUID,
		environmentUUID: environmentUUID,
		serverUUID:      serverUUID,
		privateKeyUUID:  privateKeyUUID,
		httpClient:      &http.Client{},
	}
}

type coolifyApp struct {
	UUID string `json:"uuid"`
	Name string `json:"name"`
}

// FindAppByName returns the UUID of an existing Coolify app, or "" if not found.
func (c *CoolifyClient) FindAppByName(name string) (string, error) {
	req, err := http.NewRequest(http.MethodGet, c.baseURL+"/api/v1/applications", nil)
	if err != nil {
		return "", err
	}
	c.setAuth(req)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("list applications: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("list applications: status %d: %s", resp.StatusCode, string(body))
	}

	var apps []coolifyApp
	if err := json.NewDecoder(resp.Body).Decode(&apps); err != nil {
		return "", fmt.Errorf("decode applications: %w", err)
	}
	for _, app := range apps {
		if app.Name == name {
			return app.UUID, nil
		}
	}
	return "", nil
}

// CreateGitApp creates a Docker Compose application via public/HTTPS git source.
// Returns the Coolify application UUID.
func (c *CoolifyClient) CreateGitApp(slug, repoURL, branch, fqdn string) (string, error) {
	payload := map[string]any{
		"project_uuid":            c.projectUUID,
		"environment_uuid":        c.environmentUUID,
		"server_uuid":             c.serverUUID,
		"name":                    slug,
		"git_repository":          repoURL,
		"git_branch":              branch,
		"build_pack":              "dockercompose",
		"docker_compose_location": "/docker-compose.yml",
		"docker_compose_domains":  []map[string]string{{"name": "app", "domain": fqdn}},
		"ports_exposes":           "3000",
		"instant_deploy":          false,
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}

	log.Printf("[coolify] CreateGitApp POST /api/v1/applications/public body=%s", string(body))

	req, err := http.NewRequest(http.MethodPost, c.baseURL+"/api/v1/applications/public", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	c.setAuth(req)
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("create application: %w", err)
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(resp.Body)
	log.Printf("[coolify] CreateGitApp response status=%d body=%s", resp.StatusCode, string(respBody))
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("create application: status %d: %s", resp.StatusCode, string(respBody))
	}

	var result struct {
		UUID string `json:"uuid"`
	}
	if err := json.Unmarshal(respBody, &result); err != nil {
		return "", fmt.Errorf("decode create response: %w", err)
	}
	if result.UUID == "" {
		return "", fmt.Errorf("create application: empty UUID in response: %s", string(respBody))
	}
	return result.UUID, nil
}

// BulkSetEnvVars replaces all environment variables on a Coolify application.
func (c *CoolifyClient) BulkSetEnvVars(appUUID string, envs map[string]string) error {
	type envEntry struct {
		Key   string `json:"key"`
		Value string `json:"value"`
	}
	type payload struct {
		Data []envEntry `json:"data"`
	}
	p := payload{}
	for k, v := range envs {
		p.Data = append(p.Data, envEntry{Key: k, Value: v})
	}
	if len(p.Data) == 0 {
		return nil
	}
	body, err := json.Marshal(p)
	if err != nil {
		return err
	}
	req, err := http.NewRequest(http.MethodPatch,
		c.baseURL+"/api/v1/applications/"+appUUID+"/envs/bulk",
		bytes.NewReader(body))
	if err != nil {
		return err
	}
	c.setAuth(req)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("bulk set envs: %w", err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		return fmt.Errorf("bulk set envs: status %d: %s", resp.StatusCode, string(b))
	}
	log.Printf("[coolify] BulkSetEnvVars: set %d vars on app %s", len(p.Data), appUUID)
	return nil
}

type TriggerResult struct {
	DeploymentUUID string
	ResourceUUID   string
}

// TriggerDeploy triggers a deployment for the given app UUID.
// Returns the deployment UUID used to poll status.
func (c *CoolifyClient) TriggerDeploy(appUUID string) (TriggerResult, error) {
	req, err := http.NewRequest(http.MethodGet, c.baseURL+"/api/v1/deploy?uuid="+appUUID, nil)
	if err != nil {
		return TriggerResult{}, err
	}
	c.setAuth(req)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return TriggerResult{}, fmt.Errorf("trigger deploy: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return TriggerResult{}, fmt.Errorf("trigger deploy: status %d: %s", resp.StatusCode, string(body))
	}

	var result struct {
		Deployments []struct {
			DeploymentUUID string `json:"deployment_uuid"`
			ResourceUUID   string `json:"resource_uuid"`
			Message        string `json:"message"`
		} `json:"deployments"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return TriggerResult{}, fmt.Errorf("decode trigger response: %w", err)
	}
	if len(result.Deployments) == 0 {
		return TriggerResult{}, fmt.Errorf("trigger deploy: no deployments in response: %s", string(body))
	}
	d := result.Deployments[0]
	return TriggerResult{DeploymentUUID: d.DeploymentUUID, ResourceUUID: d.ResourceUUID}, nil
}

// GetDeploymentStatus returns the status of a single deployment.
// Coolify statuses: queued, in_progress, finished, failed, cancelled-by-user
func (c *CoolifyClient) GetDeploymentStatus(deploymentUUID string) (string, error) {
	req, err := http.NewRequest(http.MethodGet, c.baseURL+"/api/v1/deployments/"+deploymentUUID, nil)
	if err != nil {
		return "", err
	}
	c.setAuth(req)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("get deployment: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("get deployment: status %d: %s", resp.StatusCode, string(body))
	}

	var result struct {
		Status string `json:"status"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return "", fmt.Errorf("decode deployment status: %w", err)
	}
	return result.Status, nil
}

// GetLatestDeploymentUUID returns the UUID of the most recent deployment for an app.
// Used to find the active deployment UUID when cancelling from the API handler.
func (c *CoolifyClient) GetLatestDeploymentUUID(appUUID string) (string, error) {
	req, err := http.NewRequest(http.MethodGet, c.baseURL+"/api/v1/deployments/applications/"+appUUID+"?take=1", nil)
	if err != nil {
		return "", err
	}
	c.setAuth(req)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("list deployments: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("list deployments: status %d: %s", resp.StatusCode, string(body))
	}

	var results []struct {
		DeploymentUUID string `json:"deployment_uuid"`
		Status         string `json:"status"`
	}
	if err := json.Unmarshal(body, &results); err != nil {
		return "", fmt.Errorf("decode deployments list: %w", err)
	}
	if len(results) == 0 {
		return "", nil
	}
	return results[0].DeploymentUUID, nil
}

// CancelDeployment cancels an active Coolify deployment.
func (c *CoolifyClient) CancelDeployment(deploymentUUID string) error {
	req, err := http.NewRequest(http.MethodPost, c.baseURL+"/api/v1/deployments/"+deploymentUUID+"/cancel", nil)
	if err != nil {
		return err
	}
	c.setAuth(req)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("cancel deployment: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("cancel deployment: status %d: %s", resp.StatusCode, string(body))
	}
	log.Printf("[coolify] CancelDeployment %s: %s", deploymentUUID, string(body))
	return nil
}

// UpdateGitRepository patches the git_repository URL on an existing app.
func (c *CoolifyClient) UpdateGitRepository(appUUID, repoURL string) error {
	payload := map[string]any{
		"git_repository": repoURL,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequest(http.MethodPatch, c.baseURL+"/api/v1/applications/"+appUUID, bytes.NewReader(body))
	if err != nil {
		return err
	}
	c.setAuth(req)
	req.Header.Set("Content-Type", "application/json")

	log.Printf("[coolify] UpdateGitRepository PATCH /api/v1/applications/%s body=%s", appUUID, string(body))

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("patch git_repository: %w", err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	log.Printf("[coolify] UpdateGitRepository response status=%d body=%s", resp.StatusCode, string(b))
	if resp.StatusCode >= 300 {
		return fmt.Errorf("patch git_repository: status %d: %s", resp.StatusCode, string(b))
	}
	return nil
}

// DeleteApp removes a Coolify application and its associated resources.
func (c *CoolifyClient) DeleteApp(appUUID string) error {
	req, err := http.NewRequest(http.MethodDelete,
		c.baseURL+"/api/v1/applications/"+appUUID+"?delete_configurations=true&delete_volumes=true&docker_cleanup=true",
		nil,
	)
	if err != nil {
		return err
	}
	c.setAuth(req)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("delete application: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("delete application: status %d: %s", resp.StatusCode, string(body))
	}
	return nil
}

func (c *CoolifyClient) setAuth(req *http.Request) {
	req.Header.Set("Authorization", "Bearer "+c.token)
}

// ---- Add-on provisioning (VibeCloud) ----

// createDatabase creates a managed database of dbType ("postgresql" | "redis")
// on the configured server/project/environment and returns its UUID.
func (c *CoolifyClient) createDatabase(dbType, name string) (string, error) {
	payload := map[string]any{
		"server_uuid":      c.serverUUID,
		"project_uuid":     c.projectUUID,
		"environment_uuid": c.environmentUUID,
		"name":             name,
		"instant_deploy":   true,
	}
	body, _ := json.Marshal(payload)
	req, err := http.NewRequest(http.MethodPost, c.baseURL+"/api/v1/databases/"+dbType, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	c.setAuth(req)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("create %s: %w", dbType, err)
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(resp.Body)
	log.Printf("[coolify] createDatabase(%s) status=%d body=%s", dbType, resp.StatusCode, string(respBody))
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("create %s: status %d: %s", dbType, resp.StatusCode, string(respBody))
	}
	var result struct {
		UUID string `json:"uuid"`
	}
	if err := json.Unmarshal(respBody, &result); err != nil || result.UUID == "" {
		return "", fmt.Errorf("create %s: no uuid in response: %s", dbType, string(respBody))
	}
	return result.UUID, nil
}

// coolifyDatabase captures the connection-relevant fields Coolify returns.
type coolifyDatabase struct {
	UUID             string `json:"uuid"`
	InternalDBURL    string `json:"internal_db_url"`
	ExternalDBURL    string `json:"external_db_url"`
	PostgresUser     string `json:"postgres_user"`
	PostgresPassword string `json:"postgres_password"`
	PostgresDB       string `json:"postgres_db"`
	RedisPassword    string `json:"redis_password"`
}

func (c *CoolifyClient) getDatabase(uuid string) (coolifyDatabase, error) {
	var db coolifyDatabase
	req, err := http.NewRequest(http.MethodGet, c.baseURL+"/api/v1/databases/"+uuid, nil)
	if err != nil {
		return db, err
	}
	c.setAuth(req)
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return db, fmt.Errorf("get database: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return db, fmt.Errorf("get database: status %d: %s", resp.StatusCode, string(body))
	}
	return db, json.Unmarshal(body, &db)
}

// CreatePostgres provisions a Postgres database and returns (uuid, connection envs).
func (c *CoolifyClient) CreatePostgres(slug string) (string, map[string]string, error) {
	uuid, err := c.createDatabase("postgresql", slug+"-db")
	if err != nil {
		return "", nil, err
	}
	db, err := c.getDatabase(uuid)
	if err != nil {
		log.Printf("[coolify] CreatePostgres: get details failed: %v", err)
	}
	envs := map[string]string{}
	if db.InternalDBURL != "" {
		envs["DATABASE_URL"] = db.InternalDBURL
	}
	if db.PostgresUser != "" {
		envs["POSTGRES_USER"] = db.PostgresUser
	}
	if db.PostgresPassword != "" {
		envs["POSTGRES_PASSWORD"] = db.PostgresPassword
	}
	if db.PostgresDB != "" {
		envs["POSTGRES_DB"] = db.PostgresDB
	}
	return uuid, envs, nil
}

// CreateRedis provisions a Redis instance and returns (uuid, connection envs).
func (c *CoolifyClient) CreateRedis(slug string) (string, map[string]string, error) {
	uuid, err := c.createDatabase("redis", slug+"-redis")
	if err != nil {
		return "", nil, err
	}
	db, err := c.getDatabase(uuid)
	if err != nil {
		log.Printf("[coolify] CreateRedis: get details failed: %v", err)
	}
	envs := map[string]string{}
	if db.InternalDBURL != "" {
		envs["REDIS_URL"] = db.InternalDBURL
	}
	return uuid, envs, nil
}

// GetApplicationStatus returns the current status string from Coolify for an app.
func (c *CoolifyClient) GetApplicationStatus(appUUID string) (string, error) {
	req, err := http.NewRequest(http.MethodGet, c.baseURL+"/api/v1/applications/"+appUUID, nil)
	if err != nil {
		return "", err
	}
	c.setAuth(req)
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("get application: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("get application: status %d", resp.StatusCode)
	}
	var result struct {
		Status string `json:"status"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return "", err
	}
	return result.Status, nil
}

// GetContainerLogs returns recent stdout logs for a running application.
func (c *CoolifyClient) GetContainerLogs(appUUID string, lines int) (string, error) {
	if lines <= 0 {
		lines = 200
	}
	url := fmt.Sprintf("%s/api/v1/applications/%s/logs?lines=%d", c.baseURL, appUUID, lines)
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	c.setAuth(req)
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("get logs: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("get logs: status %d: %s", resp.StatusCode, string(body))
	}
	var result struct {
		Logs string `json:"logs"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		// Coolify may return plain text or different shape — fall back to raw body.
		return strings.TrimSpace(string(body)), nil
	}
	if result.Logs != "" {
		return result.Logs, nil
	}
	return strings.TrimSpace(string(body)), nil
}

// StopApplication stops a running Coolify application.
func (c *CoolifyClient) StopApplication(appUUID string) error {
	req, err := http.NewRequest(http.MethodPost, c.baseURL+"/api/v1/applications/"+appUUID+"/stop", nil)
	if err != nil {
		return err
	}
	c.setAuth(req)
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("stop application: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusAccepted {
		return fmt.Errorf("stop application: status %d: %s", resp.StatusCode, string(body))
	}
	return nil
}

// StartApplication starts a stopped Coolify application.
func (c *CoolifyClient) StartApplication(appUUID string) error {
	req, err := http.NewRequest(http.MethodPost, c.baseURL+"/api/v1/applications/"+appUUID+"/start", nil)
	if err != nil {
		return err
	}
	c.setAuth(req)
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("start application: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusAccepted {
		return fmt.Errorf("start application: status %d: %s", resp.StatusCode, string(body))
	}
	return nil
}

// RestartApplication restarts a Coolify application (no image rebuild).
func (c *CoolifyClient) RestartApplication(appUUID string) error {
	req, err := http.NewRequest(http.MethodPost, c.baseURL+"/api/v1/applications/"+appUUID+"/restart", nil)
	if err != nil {
		return err
	}
	c.setAuth(req)
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("restart application: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusAccepted {
		return fmt.Errorf("restart application: status %d: %s", resp.StatusCode, string(body))
	}
	return nil
}

// GetDeploymentLogs returns the raw build/deploy logs for a Coolify deployment.
func (c *CoolifyClient) GetDeploymentLogs(deploymentUUID string) (string, error) {
	req, err := http.NewRequest(http.MethodGet, c.baseURL+"/api/v1/deployments/"+deploymentUUID, nil)
	if err != nil {
		return "", err
	}
	c.setAuth(req)
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("get deployment logs: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("get deployment logs: status %d", resp.StatusCode)
	}
	var result struct {
		Logs string `json:"logs"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return string(body), nil // fall back to raw body
	}
	return result.Logs, nil
}
