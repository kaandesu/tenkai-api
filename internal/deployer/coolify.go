package deployer

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math/big"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

type CoolifyClient struct {
	baseURL         string
	token           string
	projectUUID     string
	environmentUUID string
	serverUUID      string
	privateKeyUUID  string
	httpClient      *http.Client
	dbPortStart     int
	dbPortEnd       int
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
		dbPortStart:     54321,
		dbPortEnd:       54399,
	}
}

// WithDBPortRange sets the port range used when assigning public ports to databases.
func (c *CoolifyClient) WithDBPortRange(start, end int) *CoolifyClient {
	if start > 0 {
		c.dbPortStart = start
	}
	if end > 0 {
		c.dbPortEnd = end
	}
	return c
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
// The compose file is expected to expose a service named "app" on port 3000
// (the Tenkai dockerize convention). Returns the Coolify application UUID.
func (c *CoolifyClient) CreateGitApp(slug, repoURL, branch, fqdn string) (string, error) {
	return c.createGitComposeApp(slug, repoURL, branch, fqdn, "app", "3000")
}

// CreateGitComposeApp is like CreateGitApp but lets the caller pick which compose
// service the project domain routes to and which container port it exposes.
// Used for vendored multi-service stacks (e.g. Supabase routes its domain to the
// "kong" API gateway on port 8000).
func (c *CoolifyClient) CreateGitComposeApp(slug, repoURL, branch, fqdn, serviceName, exposePort string) (string, error) {
	return c.createGitComposeApp(slug, repoURL, branch, fqdn, serviceName, exposePort)
}

func (c *CoolifyClient) createGitComposeApp(slug, repoURL, branch, fqdn, serviceName, exposePort string) (string, error) {
	payload := map[string]any{
		"project_uuid":            c.projectUUID,
		"environment_uuid":        c.environmentUUID,
		"server_uuid":             c.serverUUID,
		"name":                    slug,
		"git_repository":          repoURL,
		"git_branch":              branch,
		"build_pack":              "dockercompose",
		"docker_compose_location": "/docker-compose.yml",
		"docker_compose_domains":  []map[string]string{{"name": serviceName, "domain": fqdn}},
		"ports_exposes":           exposePort,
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

// DeleteDatabase removes a Coolify managed database and its volumes.
func (c *CoolifyClient) DeleteDatabase(uuid string) error {
	req, err := http.NewRequest(http.MethodDelete,
		c.baseURL+"/api/v1/databases/"+uuid+"?delete_configurations=true&delete_volumes=true",
		nil,
	)
	if err != nil {
		return err
	}
	c.setAuth(req)
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("delete database: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("delete database: status %d: %s", resp.StatusCode, string(body))
	}
	return nil
}

func (c *CoolifyClient) setAuth(req *http.Request) {
	req.Header.Set("Authorization", "Bearer "+c.token)
}

// ---- Add-on provisioning (VibeCloud) ----

// getServerIP returns the public IP of the Coolify-managed server with the given UUID.
func (c *CoolifyClient) getServerIP(serverUUID string) (string, error) {
	req, err := http.NewRequest(http.MethodGet, c.baseURL+"/api/v1/servers/"+serverUUID, nil)
	if err != nil {
		return "", err
	}
	c.setAuth(req)
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("get server: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("get server: status %d: %s", resp.StatusCode, string(body))
	}
	var result struct {
		IP string `json:"ip"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return "", fmt.Errorf("get server: decode: %w", err)
	}
	return result.IP, nil
}

// generateDBPassword returns a cryptographically random n-character alphanumeric password.
func generateDBPassword(n int) string {
	const charset = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	b := make([]byte, n)
	for i := range b {
		idx, _ := rand.Int(rand.Reader, big.NewInt(int64(len(charset))))
		b[i] = charset[idx.Int64()]
	}
	return string(b)
}

// slugToDBIdentifier converts a project slug into a valid Postgres identifier
// (lowercase letters/digits/underscores, starts with a letter, max 16 chars).
func slugToDBIdentifier(slug string) string {
	var sb strings.Builder
	for _, r := range strings.ToLower(slug) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			sb.WriteRune(r)
		} else {
			sb.WriteRune('_')
		}
	}
	s := sb.String()
	if len(s) > 0 && s[0] >= '0' && s[0] <= '9' {
		s = "u" + s
	}
	if len(s) > 16 {
		s = s[:16]
	}
	if s == "" {
		s = "appuser"
	}
	return s
}

// listDatabasePublicPorts queries Coolify for all databases and returns the set
// of public_port values that fall within [portStart, portEnd].
func (c *CoolifyClient) listDatabasePublicPorts(portStart, portEnd int) (map[int]bool, error) {
	req, err := http.NewRequest(http.MethodGet, c.baseURL+"/api/v1/databases", nil)
	if err != nil {
		return nil, err
	}
	c.setAuth(req)
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("list databases: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("list databases: status %d: %s", resp.StatusCode, string(body))
	}
	var dbs []coolifyDatabase
	if err := json.Unmarshal(body, &dbs); err != nil {
		return nil, fmt.Errorf("list databases: decode: %w", err)
	}
	used := map[int]bool{}
	for _, db := range dbs {
		if db.PublicPort >= portStart && db.PublicPort <= portEnd {
			used[db.PublicPort] = true
		}
	}
	return used, nil
}

// createDatabase creates a managed database of dbType ("postgresql" | "redis")
// on the configured server/project/environment and returns its UUID.
// Pass publicPort > 0 to make the database publicly accessible on that port.
// extra is merged into the payload (use for credentials, image overrides, etc.).
func (c *CoolifyClient) createDatabase(dbType, name string, publicPort int, extra map[string]any) (string, error) {
	payload := map[string]any{
		"server_uuid":    c.serverUUID,
		"project_uuid":   c.projectUUID,
		"name":           name,
		"instant_deploy": true,
	}
	// Coolify requires either environment_uuid or environment_name. Prefer UUID
	// when configured; fall back to the default environment name "production".
	if c.environmentUUID != "" {
		payload["environment_uuid"] = c.environmentUUID
	} else {
		payload["environment_name"] = "production"
	}
	if publicPort > 0 {
		payload["is_public"] = true
		payload["public_port"] = publicPort
	}
	for k, v := range extra {
		payload[k] = v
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
	PublicPort       int    `json:"public_port"`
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

// CreatePostgres provisions a public Postgres database and returns (uuid, connection envs).
// Credentials are generated locally and passed to Coolify at creation time so they are
// always known immediately — no polling for Coolify to populate them.
func (c *CoolifyClient) CreatePostgres(slug string) (string, map[string]string, error) {
	serverHost, err := c.getServerIP(c.serverUUID)
	if err != nil {
		return "", nil, fmt.Errorf("get target server IP: %w", err)
	}

	usedPorts, err := c.listDatabasePublicPorts(c.dbPortStart, c.dbPortEnd)
	if err != nil {
		log.Printf("[coolify] CreatePostgres: could not list used ports (will try first port): %v", err)
		usedPorts = map[int]bool{}
	}

	publicPort := 0
	for p := c.dbPortStart; p <= c.dbPortEnd; p++ {
		if !usedPorts[p] {
			publicPort = p
			break
		}
	}
	if publicPort == 0 {
		return "", nil, fmt.Errorf("no free public port in range %d-%d", c.dbPortStart, c.dbPortEnd)
	}

	dbUser := slugToDBIdentifier(slug)
	dbPass := generateDBPassword(24)
	dbName := dbUser

	dbUUID, err := c.createDatabase("postgresql", slug+"-db", publicPort, map[string]any{
		"postgres_user":     dbUser,
		"postgres_password": dbPass,
		"postgres_db":       dbName,
	})
	if err != nil {
		return "", nil, err
	}

	// Best-effort: wait up to 30s for Coolify to populate internal_db_url.
	var internalURL string
	deadline := time.Now().Add(30 * time.Second)
	for {
		db, err := c.getDatabase(dbUUID)
		if err == nil && db.InternalDBURL != "" {
			internalURL = db.InternalDBURL
			break
		}
		if time.Now().After(deadline) {
			break
		}
		time.Sleep(3 * time.Second)
	}

	externalURL := (&url.URL{
		Scheme: "postgresql",
		User:   url.UserPassword(dbUser, dbPass),
		Host:   fmt.Sprintf("%s:%d", serverHost, publicPort),
		Path:   "/" + dbName,
	}).String()

	envs := map[string]string{
		"POSTGRES_HOST":         serverHost,
		"POSTGRES_PORT":         fmt.Sprintf("%d", publicPort),
		"POSTGRES_USER":         dbUser,
		"POSTGRES_PASSWORD":     dbPass,
		"POSTGRES_DB":           dbName,
		"DATABASE_EXTERNAL_URL": externalURL,
	}
	if internalURL != "" {
		envs["DATABASE_URL"] = internalURL
	}

	return dbUUID, envs, nil
}

// CreateRedis provisions a Redis instance and returns (uuid, connection envs).
func (c *CoolifyClient) CreateRedis(slug string) (string, map[string]string, error) {
	uuid, err := c.createDatabase("redis", slug+"-redis", 0, nil)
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

// generateBase64Key returns n random bytes encoded as standard base64.
func generateBase64Key(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return base64.StdEncoding.EncodeToString(b)
}

// signSupabaseJWT creates a long-lived HS256 JWT for the given Supabase role.
func signSupabaseJWT(role, jwtSecret string) (string, error) {
	now := time.Now()
	claims := jwt.MapClaims{
		"role": role,
		"iss":  "supabase",
		"iat":  now.Unix(),
		"exp":  now.Add(100 * 365 * 24 * time.Hour).Unix(),
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return tok.SignedString([]byte(jwtSecret))
}

// createService creates a built-in Coolify service by type name (e.g. "supabase").
// Coolify generates all credentials via its magic variable system.
func (c *CoolifyClient) createService(name, serviceType string) (string, error) {
	payload := map[string]any{
		"name":           name,
		"type":           serviceType,
		"project_uuid":   c.projectUUID,
		"server_uuid":    c.serverUUID,
		"instant_deploy": false,
	}
	if c.environmentUUID != "" {
		payload["environment_uuid"] = c.environmentUUID
	} else {
		payload["environment_name"] = "production"
	}
	body, _ := json.Marshal(payload)
	req, err := http.NewRequest(http.MethodPost, c.baseURL+"/api/v1/services", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	c.setAuth(req)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("create service: %w", err)
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(resp.Body)
	log.Printf("[coolify] createService(%s type=%s) status=%d body=%s", name, serviceType, resp.StatusCode, string(respBody))
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("create service: status %d: %s", resp.StatusCode, string(respBody))
	}
	var result struct {
		UUID string `json:"uuid"`
	}
	if err := json.Unmarshal(respBody, &result); err != nil || result.UUID == "" {
		return "", fmt.Errorf("create service: no uuid in response: %s", string(respBody))
	}
	return result.UUID, nil
}

// getServiceEnvs fetches the environment variables Coolify generated for a service.
// Handles both a flat [{key,value}] array and a wrapped {"data":[...]} response.
func (c *CoolifyClient) getServiceEnvs(serviceUUID string) (map[string]string, error) {
	req, err := http.NewRequest(http.MethodGet, c.baseURL+"/api/v1/services/"+serviceUUID+"/envs", nil)
	if err != nil {
		return nil, err
	}
	c.setAuth(req)
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("get service envs: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	log.Printf("[coolify] getServiceEnvs(%s) status=%d body=%s", serviceUUID, resp.StatusCode, string(body))
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("get service envs: status %d: %s", resp.StatusCode, string(body))
	}

	type envEntry struct {
		Key   string `json:"key"`
		Value string `json:"value"`
	}
	var envVars []envEntry
	if json.Unmarshal(body, &envVars) != nil {
		// Try wrapped format: {"data": [...]}
		var wrapped struct {
			Data []envEntry `json:"data"`
		}
		if json.Unmarshal(body, &wrapped) == nil {
			envVars = wrapped.Data
		}
	}

	result := make(map[string]string, len(envVars))
	for _, e := range envVars {
		result[e.Key] = e.Value
	}
	return result, nil
}

// getServiceDetail fetches GET /api/v1/services/{uuid} and returns a flat map of all
// env vars found anywhere in the response (top-level or nested inside service_applications).
// This is a fallback for when /envs doesn't return the SERVICE_* magic variables.
func (c *CoolifyClient) getServiceDetail(serviceUUID string) (map[string]string, error) {
	req, err := http.NewRequest(http.MethodGet, c.baseURL+"/api/v1/services/"+serviceUUID, nil)
	if err != nil {
		return nil, err
	}
	c.setAuth(req)
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("get service detail: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	log.Printf("[coolify] getServiceDetail(%s) status=%d body=%s", serviceUUID, resp.StatusCode, string(body))
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("get service detail: status %d: %s", resp.StatusCode, string(body))
	}

	// Parse generically — find every "environment_variables" array at any level.
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("get service detail: decode: %w", err)
	}

	type envEntry struct {
		Key   string `json:"key"`
		Value string `json:"value"`
	}
	result := make(map[string]string)
	collectEnvs := func(data json.RawMessage) {
		var entries []envEntry
		if json.Unmarshal(data, &entries) == nil {
			for _, e := range entries {
				if e.Key != "" {
					result[e.Key] = e.Value
				}
			}
		}
	}

	if ev, ok := raw["environment_variables"]; ok {
		collectEnvs(ev)
	}
	// Check service_applications array for per-app env vars.
	if apps, ok := raw["service_applications"]; ok {
		var appList []map[string]json.RawMessage
		if json.Unmarshal(apps, &appList) == nil {
			for _, app := range appList {
				if ev, ok := app["environment_variables"]; ok {
					collectEnvs(ev)
				}
			}
		}
	}
	return result, nil
}

// startService starts a Coolify service. Tries GET first (Coolify's standard pattern for
// lifecycle actions), then falls back to POST if GET returns a non-success status.
func (c *CoolifyClient) startService(uuid string) error {
	endpoint := c.baseURL + "/api/v1/services/" + uuid + "/start"
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		req, err := http.NewRequest(method, endpoint, nil)
		if err != nil {
			return err
		}
		c.setAuth(req)
		resp, err := c.httpClient.Do(req)
		if err != nil {
			return fmt.Errorf("start service (%s): %w", method, err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		log.Printf("[coolify] startService(%s) method=%s status=%d body=%s", uuid, method, resp.StatusCode, string(body))
		if resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusCreated || resp.StatusCode == http.StatusAccepted {
			return nil
		}
	}
	return fmt.Errorf("start service: both GET and POST returned non-success (see logs above)")
}

// DeleteService removes a Coolify service and its volumes.
func (c *CoolifyClient) DeleteService(uuid string) error {
	req, err := http.NewRequest(http.MethodDelete,
		c.baseURL+"/api/v1/services/"+uuid+"?delete_configurations=true&delete_volumes=true", nil)
	if err != nil {
		return err
	}
	c.setAuth(req)
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("delete service: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusNoContent {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("delete service: status %d: %s", resp.StatusCode, string(body))
	}
	return nil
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
