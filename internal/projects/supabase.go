package projects

import (
	"context"
	"crypto/rand"
	"embed"
	"encoding/hex"
	"fmt"
	"log"
	"math/big"
	"net/http"
	"os"
	"sort"
	"strings"
	"time"

	"founders-toolkit-api/internal/config"
	"founders-toolkit-api/internal/crypto"
	"founders-toolkit-api/internal/database"
	"founders-toolkit-api/internal/deployer"
	"founders-toolkit-api/models"

	"github.com/golang-jwt/jwt/v5"
	"gopkg.in/yaml.v3"
)

// Supabase is deployed from the official self-hosting docker tree
// (https://supabase.com/docs/guides/self-hosting/docker), vendored under
// templates/supabase/docker. Unlike the rest of the marketplace it is NOT
// deployed through Coolify's native "supabase" service type (which relies on
// Coolify magic variables and proved unreliable). Instead we generate every
// secret ourselves, commit the whole tree plus a generated .env to a Gitea repo,
// and deploy it via Coolify's plain docker-compose build pack.
//
// `all:` is required so dot-files (.gitkeep) and underscore-files (_supabase.sql)
// are embedded too.
//
//go:embed all:templates/supabase/docker
var supabaseFS embed.FS

const supabaseTreeRoot = "templates/supabase/docker"

// DeploySupabase provisions a self-hosted Supabase stack for the project.
// Intended to be called in a goroutine; it updates the project status as it goes.
func DeploySupabase(db *database.Service, appCfg *config.AppConfig, p *models.Project) error {
	ctx := context.Background()

	baseDomain := strings.TrimSpace(appCfg.Deployer.BaseDomain)
	if baseDomain == "" {
		err := fmt.Errorf("DEPLOYER_BASE_DOMAIN is not configured")
		_ = db.UpdateProjectStatus(p.ID, "failed", err.Error())
		return err
	}
	fqdn := fmt.Sprintf("https://%s.%s", p.Slug, baseDomain)

	env, err := generateSupabaseEnv(fqdn)
	if err != nil {
		_ = db.UpdateProjectStatus(p.ID, "failed", "generate secrets: "+err.Error())
		return err
	}

	// 1. Build the Coolify-flavored compose (inline content: mounts) and write it
	// plus the generated .env to a fresh Gitea repo. We deliberately do NOT commit
	// the volumes/ tree: Coolify creates file bind-mounts as directories
	// (coollabsio/coolify#8107), so every config file is inlined into the compose.
	compose, err := buildSupabaseCompose()
	if err != nil {
		_ = db.UpdateProjectStatus(p.ID, "failed", "build compose: "+err.Error())
		return err
	}
	gc := giteaClient(appCfg)
	repoURL, err := gc.CreateOrgRepo(ctx, p.Slug)
	if err != nil {
		_ = db.UpdateProjectStatus(p.ID, "failed", "could not create repo: "+err.Error())
		return err
	}
	if err := gc.WriteFile(ctx, p.Slug, "docker-compose.yml", compose, "Add Supabase compose"); err != nil {
		_ = db.UpdateProjectStatus(p.ID, "failed", "could not write compose: "+err.Error())
		return err
	}
	if err := gc.WriteFile(ctx, p.Slug, ".env", buildEnvFile(env), "Add generated Supabase environment"); err != nil {
		_ = db.UpdateProjectStatus(p.ID, "failed", "could not write .env: "+err.Error())
		return err
	}

	p.GiteaRepoURL = repoURL
	p.DefaultBranch = "main"
	p.FQDN = fqdn
	_ = db.UpdateProject(p)

	// 2. Store the credentials the connection-info API + UI surface.
	storeSupabaseCreds(db, p.ID, env)

	// 3. Create + deploy the Coolify docker-compose app. The project domain routes
	// to the "kong" API gateway on port 8000 (Studio + REST/Auth/Storage).
	cc := coolifyClient(appCfg)
	repoURLForCoolify := giteaAuthedURL(appCfg, p.Slug)

	appUUID, err := cc.CreateGitComposeApp(p.Slug, repoURLForCoolify, "main", fqdn, "kong", "8000")
	if err != nil {
		_ = db.UpdateProjectStatus(p.ID, "failed", "create Coolify app: "+err.Error())
		return err
	}
	if err := cc.UpdateGitRepository(appUUID, repoURLForCoolify); err != nil {
		log.Printf("[projects] supabase %s: post-create git patch failed (non-fatal): %v", p.Slug, err)
	}
	p.CoolifyAppUUID = appUUID
	p.Status = "deploying"
	_ = db.UpdateProject(p)

	// Redundancy: .env in the repo is the primary interpolation source, but also
	// push every compose var into Coolify in case it injects its own .env.
	if err := cc.BulkSetEnvVars(appUUID, env); err != nil {
		log.Printf("[projects] supabase %s: BulkSetEnvVars failed (non-fatal, .env committed): %v", p.Slug, err)
	}

	res, err := cc.TriggerDeploy(appUUID)
	if err != nil {
		_ = db.UpdateProjectStatus(p.ID, "failed", "trigger deploy: "+err.Error())
		return err
	}

	if err := pollSupabaseDeploy(cc, p.Slug, res.DeploymentUUID); err != nil {
		detail := err.Error()
		if logs, lerr := cc.GetDeploymentLogs(res.DeploymentUUID); lerr == nil && logs != "" {
			detail = truncate(detail+" | logs: "+logs, 1500)
		}
		_ = db.UpdateProjectStatus(p.ID, "failed", detail)
		return err
	}

	_ = db.UpdateProjectStatus(p.ID, "live", "")
	log.Printf("[projects] supabase %s deployed: %s", p.Slug, fqdn)

	postSupabaseDeployMessage(db, p, fqdn)

	// Best-effort post-deploy health probe through the public gateway. A deploy
	// reporting "finished" does not guarantee every container is healthy, so we
	// log the real result for visibility (without flipping a good deploy to failed,
	// since TLS/DNS/startup can lag the deploy by a minute).
	go probeSupabaseHealth(fqdn, p.Slug, env["ANON_KEY"])

	return nil
}

// generateSupabaseEnv produces a complete env map covering every ${VAR} the
// vendored compose references. fqdn is the public https URL of the stack.
func generateSupabaseEnv(fqdn string) (map[string]string, error) {
	jwtSecret := randAlnum(48) // legacy HS256 secret, >= 32 chars

	anonKey, err := supabaseAPIKey(jwtSecret, "anon")
	if err != nil {
		return nil, fmt.Errorf("sign anon key: %w", err)
	}
	serviceKey, err := supabaseAPIKey(jwtSecret, "service_role")
	if err != nil {
		return nil, fmt.Errorf("sign service_role key: %w", err)
	}

	env := map[string]string{
		// --- Secrets ---
		"POSTGRES_PASSWORD":             randAlnum(40),
		"JWT_SECRET":                    jwtSecret,
		"ANON_KEY":                      anonKey,
		"SERVICE_ROLE_KEY":              serviceKey,
		"SECRET_KEY_BASE":               randAlnum(64), // realtime + supavisor, >= 64 chars
		"VAULT_ENC_KEY":                 randAlnum(32), // supavisor, exactly 32 chars
		"PG_META_CRYPTO_KEY":            randAlnum(40),
		"DASHBOARD_USERNAME":            "supabase",
		"DASHBOARD_PASSWORD":            randAlnum(24), // letters+digits only (no URL-encoding issues)
		"S3_PROTOCOL_ACCESS_KEY_ID":     randHex(16),
		"S3_PROTOCOL_ACCESS_KEY_SECRET": randHex(32),

		// New opaque API keys + asymmetric JWTs: left blank => legacy HS256 mode.
		"SUPABASE_PUBLISHABLE_KEY":    "",
		"SUPABASE_SECRET_KEY":         "",
		"JWT_KEYS":                    "",
		"JWT_JWKS":                    "",
		"ANON_KEY_ASYMMETRIC":         "",
		"SERVICE_ROLE_KEY_ASYMMETRIC": "",

		// --- URLs ---
		"SUPABASE_PUBLIC_URL": fqdn,
		"API_EXTERNAL_URL":    fqdn,
		"SITE_URL":            fqdn,

		// --- Database ---
		"POSTGRES_HOST": "db",
		"POSTGRES_DB":   "postgres",
		"POSTGRES_PORT": "5432",

		// --- Supavisor pooler ---
		"POOLER_PROXY_PORT_TRANSACTION": "6543",
		"POOLER_DEFAULT_POOL_SIZE":      "20",
		"POOLER_MAX_CLIENT_CONN":        "100",
		"POOLER_TENANT_ID":              "tenkai",
		"POOLER_DB_POOL_SIZE":           "5",

		// --- Studio ---
		"STUDIO_DEFAULT_ORGANIZATION": "Default Organization",
		"STUDIO_DEFAULT_PROJECT":      "Default Project",
		"OPENAI_API_KEY":              "",

		// --- Auth (GoTrue) ---
		// No SMTP server ships in the lean stack, so auto-confirm email + phone
		// signups; otherwise sign-ups would hang waiting on a mailer.
		"ADDITIONAL_REDIRECT_URLS":     "",
		"JWT_EXPIRY":                   "3600",
		"DISABLE_SIGNUP":               "false",
		"MAILER_URLPATHS_CONFIRMATION": "/auth/v1/verify",
		"MAILER_URLPATHS_INVITE":       "/auth/v1/verify",
		"MAILER_URLPATHS_RECOVERY":     "/auth/v1/verify",
		"MAILER_URLPATHS_EMAIL_CHANGE": "/auth/v1/verify",
		"ENABLE_EMAIL_SIGNUP":          "true",
		"ENABLE_EMAIL_AUTOCONFIRM":     "true",
		"ENABLE_ANONYMOUS_USERS":       "false",
		"ENABLE_PHONE_SIGNUP":          "false",
		"ENABLE_PHONE_AUTOCONFIRM":     "true",
		"SMTP_ADMIN_EMAIL":             "admin@example.com",
		"SMTP_HOST":                    "smtp.example.com",
		"SMTP_PORT":                    "587",
		"SMTP_USER":                    "fake_mail_user",
		"SMTP_PASS":                    "fake_mail_password",
		"SMTP_SENDER_NAME":             "Supabase",

		// --- Storage ---
		"GLOBAL_S3_BUCKET":    "stub",
		"REGION":              "stub",
		"MINIO_ROOT_USER":     "supa-storage",
		"MINIO_ROOT_PASSWORD": randAlnum(24),
		"STORAGE_TENANT_ID":   "stub",

		// --- Functions ---
		"FUNCTIONS_VERIFY_JWT": "false",

		// --- PostgREST ---
		"PGRST_DB_SCHEMAS":           "public,storage,graphql_public",
		"PGRST_DB_MAX_ROWS":          "1000",
		"PGRST_DB_EXTRA_SEARCH_PATH": "public",

		// --- API gateway (ports unused now that publishing is stripped) ---
		"KONG_HTTP_PORT":  "8000",
		"KONG_HTTPS_PORT": "8443",

		// --- imgproxy ---
		"IMGPROXY_AUTO_WEBP": "true",
	}

	// Gate: no referenced secret may be empty (an empty POSTGRES_PASSWORD /
	// SECRET_KEY_BASE / VAULT_ENC_KEY silently crash-loops a service while the
	// Coolify deploy still reports "finished").
	required := []string{
		"POSTGRES_PASSWORD", "JWT_SECRET", "ANON_KEY", "SERVICE_ROLE_KEY",
		"SECRET_KEY_BASE", "VAULT_ENC_KEY", "PG_META_CRYPTO_KEY",
		"DASHBOARD_USERNAME", "DASHBOARD_PASSWORD",
		"S3_PROTOCOL_ACCESS_KEY_ID", "S3_PROTOCOL_ACCESS_KEY_SECRET",
		"SUPABASE_PUBLIC_URL", "API_EXTERNAL_URL", "SITE_URL",
		"POSTGRES_HOST", "POSTGRES_DB", "POSTGRES_PORT", "POOLER_TENANT_ID",
	}
	for _, k := range required {
		if strings.TrimSpace(env[k]) == "" {
			return nil, fmt.Errorf("required env %q is empty", k)
		}
	}
	return env, nil
}

// supabaseAPIKey signs an HS256 JWT with the given role, matching the legacy
// ANON_KEY / SERVICE_ROLE_KEY format. The signature + role claim are what's
// load-bearing; iss is cosmetic.
func supabaseAPIKey(jwtSecret, role string) (string, error) {
	now := time.Now()
	claims := jwt.MapClaims{
		"role": role,
		"iss":  "supabase",
		"iat":  now.Unix(),
		"exp":  now.AddDate(10, 0, 0).Unix(),
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(jwtSecret))
}

// storeSupabaseCreds persists the full generated env set as encrypted env vars so
// the UI can show everything Coolify is running, plus the connection-alias keys
// GetConnectionInfo reads.
func storeSupabaseCreds(db *database.Service, projectID int64, env map[string]string) {
	// The whole env set (so the ENV tab matches Coolify), secret-classified.
	for k, v := range env {
		upsertEnv(db, projectID, k, v, isSecretKey(k))
	}
	// User-facing connection aliases that GetConnectionInfo looks up.
	aliases := map[string]string{
		"SUPABASE_URL":              env["SUPABASE_PUBLIC_URL"],
		"SUPABASE_ANON_KEY":         env["ANON_KEY"],
		"SUPABASE_SERVICE_ROLE_KEY": env["SERVICE_ROLE_KEY"],
		"DASHBOARD_USER":            env["DASHBOARD_USERNAME"],
		"DASHBOARD_PASSWORD":        env["DASHBOARD_PASSWORD"],
	}
	for k, v := range aliases {
		upsertEnv(db, projectID, k, v, isSecretKey(k))
	}
}

// postSupabaseDeployMessage drops a guidance message into the project's chat thread
// once the stack is live. Secrets are NOT embedded — the <credentials_card> widget
// fetches them live from the connection endpoint. Guarded against double-posting.
func postSupabaseDeployMessage(db *database.Service, p *models.Project, fqdn string) {
	existing, err := db.GetTenkaiMessages(p.UserID, &p.ID, 50)
	if err == nil {
		for _, m := range existing {
			if m.Role == "assistant" {
				return // already greeted this thread
			}
		}
	}
	content := fmt.Sprintf(`🎉 Your Supabase stack is **live** at %[1]s

Everything runs behind that one URL:
- **REST API** — `+"`%[1]s/rest/v1`"+`
- **Auth** — `+"`%[1]s/auth/v1`"+`
- **Storage** — `+"`%[1]s/storage/v1`"+`
- **Studio** (admin dashboard) — open %[1]s and log in with the Studio username/password below

In your app, set your Supabase URL to %[1]s and use the **anon key** for client code (keep the **service role key** server-side only).

Next step: open Studio with the credentials below, then create your first table.

<credentials_card>{"slug":%[2]q}</credentials_card>`, fqdn, p.Slug)

	if err := db.SaveTenkaiMessage(&models.TenkaiMessage{
		UserID:    p.UserID,
		ProjectID: &p.ID,
		Role:      "assistant",
		Content:   content,
	}); err != nil {
		log.Printf("[projects] supabase %s: could not post deploy chat message: %v", p.Slug, err)
	}
}

func upsertEnv(db *database.Service, projectID int64, key, value string, isSecret bool) {
	enc, err := crypto.Encrypt(value, secretKey())
	if err != nil {
		return
	}
	_ = db.UpsertProjectEnv(&models.ProjectEnv{
		ProjectID: projectID, Key: key, Value: enc, IsSecret: isSecret, Source: "addon",
	})
}

// isSecretKey classifies an env var name as sensitive (masked in the UI). Non-secret
// keys (URLs, flags, ports, schemas) display in full; the anon key is public by design.
func isSecretKey(key string) bool {
	if key == "ANON_KEY" || key == "SUPABASE_ANON_KEY" {
		return false
	}
	k := strings.ToUpper(key)
	for _, marker := range []string{"PASSWORD", "SECRET", "VAULT", "JWT", "SERVICE_ROLE", "_KEY_", "ACCESS_KEY"} {
		if strings.Contains(k, marker) {
			return true
		}
	}
	return strings.HasSuffix(k, "_KEY")
}

// BackfillSupabaseEnv lazily populates the full env set for a Supabase project that
// was deployed before we stored everything. Idempotent: it reads the committed .env
// from the project's Gitea repo and upserts any missing vars. No-op once populated.
func BackfillSupabaseEnv(db *database.Service, appCfg *config.AppConfig, p *models.Project) {
	if p.TemplateSlug != "supabase" {
		return
	}
	existing, err := db.GetProjectEnvs(p.ID)
	if err != nil || len(existing) >= 20 {
		return // already backfilled (full set is ~40) or can't read
	}
	gc := giteaClient(appCfg)
	raw, err := gc.ReadFile(context.Background(), p.Slug, ".env")
	if err != nil || raw == "" {
		return
	}
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		upsertEnv(db, p.ID, k, v, isSecretKey(k))
	}
	log.Printf("[projects] supabase %s: backfilled env vars from committed .env", p.Slug)
}

// buildSupabaseCompose loads the vendored upstream compose and rewrites it for
// Coolify deployment:
//   - Every *file* bind-mount becomes an inline `content:` mount. Coolify creates
//     plain file bind-mounts as directories (coollabsio/coolify#8107), so the only
//     reliable way to ship config files is to inline them. Coolify writes the
//     content verbatim and does NOT run variable interpolation over it (confirmed
//     by Coolify's own Supabase template, which inlines kong.yml with bare
//     $SUPABASE_ANON_KEY), so the runtime $VARs survive for kong-entrypoint.sh /
//     psql to substitute.
//   - The external pooler (supavisor) and edge functions are dropped — the user
//     chose Studio/API-only access and every internal service connects to `db`
//     directly, so the pooler is unused and functions would need extra inlined
//     files to avoid crash-looping.
//   - kong is started via bash so it doesn't depend on an exec bit Coolify won't
//     set on the inlined entrypoint script.
//
// Directory bind-mounts (./volumes/storage, ./volumes/db/data, …) and named
// volumes are left untouched — Coolify creating those as directories is correct.
func buildSupabaseCompose() (string, error) {
	raw, err := supabaseFS.ReadFile(supabaseTreeRoot + "/docker-compose.yml")
	if err != nil {
		return "", fmt.Errorf("read embedded compose: %w", err)
	}
	var doc map[string]any
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return "", fmt.Errorf("parse compose: %w", err)
	}

	// Let Coolify assign the compose project name per app; a hardcoded top-level
	// `name: supabase` would be shared across every deploy.
	delete(doc, "name")

	services, _ := doc["services"].(map[string]any)
	if services == nil {
		return "", fmt.Errorf("compose has no services")
	}
	delete(services, "supavisor")
	delete(services, "functions")
	if vols, ok := doc["volumes"].(map[string]any); ok {
		delete(vols, "deno-cache") // only edge functions used it
	}

	for name, sv := range services {
		svc, ok := sv.(map[string]any)
		if !ok {
			continue
		}
		if name == "kong" {
			svc["entrypoint"] = []any{"bash", "/home/kong/kong-entrypoint.sh"}
		}
		rawVols, ok := svc["volumes"].([]any)
		if !ok {
			continue
		}
		newVols := make([]any, 0, len(rawVols))
		for _, v := range rawVols {
			s, ok := v.(string)
			if !ok {
				newVols = append(newVols, v) // already long-form
				continue
			}
			src, target, ro := parseVolumeString(s)
			content, isFile := readEmbeddedVolume(src)
			if !isFile {
				newVols = append(newVols, v) // directory or named volume — leave as-is
				continue
			}
			mount := map[string]any{
				"type":    "bind",
				"source":  src,
				"target":  target,
				"content": string(content),
			}
			if ro {
				mount["read_only"] = true
			}
			newVols = append(newVols, mount)
		}
		svc["volumes"] = newVols
	}

	out, err := yaml.Marshal(doc)
	if err != nil {
		return "", fmt.Errorf("marshal compose: %w", err)
	}
	return string(out), nil
}

// parseVolumeString splits a short-form "src:target[:opts]" bind mount and reports
// whether the options request a read-only mount.
func parseVolumeString(s string) (src, target string, readOnly bool) {
	parts := strings.SplitN(s, ":", 3)
	if len(parts) < 2 {
		return s, "", false
	}
	src, target = parts[0], parts[1]
	if len(parts) == 3 && strings.Contains(parts[2], "ro") {
		readOnly = true
	}
	return src, target, readOnly
}

// readEmbeddedVolume returns the embedded contents for a bind-mount source like
// "./volumes/api/kong.yml". ok is false for directory mounts and named volumes
// (which Coolify handles correctly and must stay short-form).
func readEmbeddedVolume(src string) ([]byte, bool) {
	rel := strings.TrimPrefix(src, "./")
	if !strings.HasPrefix(rel, "volumes/") {
		return nil, false // named volume (e.g. db-config)
	}
	data, err := supabaseFS.ReadFile(supabaseTreeRoot + "/" + rel)
	if err != nil {
		return nil, false // directory mount (e.g. ./volumes/storage)
	}
	return data, true
}

// buildEnvFile renders the env map as a docker-compose-compatible .env file.
func buildEnvFile(env map[string]string) string {
	keys := make([]string, 0, len(env))
	for k := range env {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	b.WriteString("# Generated by Tenkai — do not edit by hand.\n")
	for _, k := range keys {
		b.WriteString(k)
		b.WriteByte('=')
		b.WriteString(env[k])
		b.WriteByte('\n')
	}
	return b.String()
}

// giteaAuthedURL builds the token-embedded HTTPS clone URL Coolify uses, mirroring
// the deployer's construction.
func giteaAuthedURL(appCfg *config.AppConfig, slug string) string {
	base := strings.TrimRight(appCfg.Gitea.URL, "/")
	host := strings.TrimPrefix(strings.TrimPrefix(base, "https://"), "http://")
	return fmt.Sprintf("https://%s@%s/%s/%s", os.Getenv("GITEA_TOKEN"), host, appCfg.Gitea.Org, slug)
}

// pollSupabaseDeploy waits for the Coolify deployment to reach a terminal state.
func pollSupabaseDeploy(cc *deployer.CoolifyClient, slug, deploymentUUID string) error {
	deadline := time.Now().Add(15 * time.Minute)
	for {
		if time.Now().After(deadline) {
			return fmt.Errorf("supabase deploy timed out after 15m")
		}
		status, err := cc.GetDeploymentStatus(deploymentUUID)
		if err != nil {
			log.Printf("[projects] supabase %s: poll error (retrying): %v", slug, err)
			time.Sleep(10 * time.Second)
			continue
		}
		switch strings.ToLower(strings.TrimSpace(status)) {
		case "finished":
			return nil
		case "failed", "failure", "error":
			return fmt.Errorf("Coolify deployment failed with status=%s", status)
		case "cancelled-by-user":
			return fmt.Errorf("Coolify deployment was cancelled")
		}
		time.Sleep(10 * time.Second)
	}
}

// probeSupabaseHealth checks the public auth health endpoint a few times and logs
// the outcome. Informational only. The endpoint sits behind Kong's key-auth, so
// the anon apikey header is required — without it Kong returns 401 before the
// request ever reaches GoTrue.
func probeSupabaseHealth(fqdn, slug, anonKey string) {
	url := strings.TrimRight(fqdn, "/") + "/auth/v1/health"
	client := &http.Client{Timeout: 10 * time.Second}
	for attempt := 1; attempt <= 6; attempt++ {
		time.Sleep(15 * time.Second)
		req, err := http.NewRequest(http.MethodGet, url, nil)
		if err != nil {
			log.Printf("[projects] supabase %s health probe %d/6: %v", slug, attempt, err)
			continue
		}
		req.Header.Set("apikey", anonKey)
		resp, err := client.Do(req)
		if err != nil {
			log.Printf("[projects] supabase %s health probe %d/6: %v", slug, attempt, err)
			continue
		}
		resp.Body.Close()
		if resp.StatusCode == http.StatusOK {
			log.Printf("[projects] supabase %s health probe OK (%s -> 200)", slug, url)
			return
		}
		log.Printf("[projects] supabase %s health probe %d/6: %s -> %d", slug, attempt, url, resp.StatusCode)
	}
	log.Printf("[projects] supabase %s: health probe never returned 200 — check container logs in Coolify", slug)
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

// randAlnum returns n random alphanumeric characters (letters + digits only, to
// avoid URL-encoding issues in connection strings).
func randAlnum(n int) string {
	const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"
	b := make([]byte, n)
	for i := range b {
		idx, _ := rand.Int(rand.Reader, big.NewInt(int64(len(alphabet))))
		b[i] = alphabet[idx.Int64()]
	}
	return string(b)
}

// randHex returns the hex encoding of nBytes of randomness (2*nBytes chars).
func randHex(nBytes int) string {
	b := make([]byte, nBytes)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
