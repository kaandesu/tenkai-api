# Coolify API Reference (v4 / beta)

Coolify base URL is configured at `appCfg.Deployer.CoolifyURL`.
All requests require: `Authorization: Bearer {COOLIFY_TOKEN}`

> Note: Coolify v4 API is beta. Prefer stable patterns (create once, redeploy) over
> deep mutation endpoints which may change.

---

## Applications

### List all applications
```
GET /api/v1/applications
Response: [{ uuid, name, fqdn, status, git_repository, git_branch, build_pack, ... }]
```

### Get single application
```
GET /api/v1/applications/{uuid}
Response: full application object
```

### Create from public / token-embedded Git URL
```
POST /api/v1/applications/public
Body:
{
  "project_uuid":            string (required),
  "server_uuid":             string (required),
  "environment_name":        "production",
  "name":                    string (required, use company slug),
  "git_repository":          string (required, e.g. "https://token@githost/org/repo"),
  "git_branch":              string (required, e.g. "main"),
  "build_pack":              "dockercompose",
  "docker_compose_location": "docker-compose.yml",
  "domains":                 string (e.g. "https://slug.apps.kampai.cloud"),
  "is_auto_deploy_enabled":  false,
  "instant_deploy":          false
}
Response 201: { "uuid": "..." }
```

### Delete application
```
DELETE /api/v1/applications/{uuid}?delete_configurations=true&delete_volumes=true&docker_cleanup=true
Response 200: { "message": "Application deleted." }
Cleanup is async (background job).
```

---

## Deployments

### Trigger a deploy / redeploy
```
GET /api/v1/deploy?uuid={appUUID}
Response 200:
{
  "deployments": [{
    "deployment_uuid": "...",
    "resource_uuid":   "...",
    "message":         "..."
  }]
}
```
This causes Coolify to pull latest from git and rebuild. Use this for both
first deploy (after creating the app) and all subsequent redeployments.
Do NOT patch compose content on redeploy — just trigger this endpoint.

### Get deployment status (poll this)
```
GET /api/v1/deployments/{deploymentUUID}
Response 200:
{
  "status": "pending" | "running" | "success" | "failed" | "failure" | "error",
  "logs":   "...",
  ...
}
```
Poll every 10 seconds. Timeout after 10 minutes.
Terminal states: success, failed, failure, error.

### List deployments for an application
```
GET /api/v1/deployments/applications/{appUUID}?skip=0&take=10
Response 200: [{ uuid, status, created_at, git_commit_sha, logs, ... }]
```

---

## Application lifecycle (start/stop)

### Start (triggers deploy if not running)
```
GET /api/v1/applications/{uuid}/start?force=false
Response 200: { deployment_uuid: "..." }
```

### Stop
```
GET /api/v1/applications/{uuid}/stop
Response 200: confirmation
```

---

## Key patterns used in this codebase

### Create once, redeploy forever
- `POST /api/v1/applications/public` → save UUID in `company_deployments`
- All future deploys: `GET /api/v1/deploy?uuid={saved_uuid}`

### Private Gitea repos via token-embedded URL
Gitea token is embedded in the HTTPS URL:
```
https://{GITEA_TOKEN}@git.agentcompany.cloud/kampai/{slug}
```
Pass this as `git_repository` to the public endpoint. Coolify treats it as
any git URL and uses the token for auth.

### Polling pattern
```go
ticker := time.NewTicker(10 * time.Second)
deadline := time.Now().Add(10 * time.Minute)
for range ticker.C {
    if time.Now().After(deadline) { return errTimeout }
    status, _ := coolify.GetDeploymentStatus(deploymentUUID)
    switch status {
    case "success": return nil
    case "failed", "failure", "error": return errFailed
    }
}
```

---

## Where Coolify UUIDs come from

| Value | Where to find it |
|-------|-----------------|
| `COOLIFY_TOKEN` | Coolify UI → Profile → API Tokens → Create |
| `COOLIFY_SERVER_UUID` | URL when viewing a server: `/servers/{uuid}` |
| `COOLIFY_PROJECT_UUID` | URL when viewing a project: `/project/{uuid}` |
| `coolify_app_uuid` | Returned from `POST /applications/public` response body |
| `deployment_uuid` | Returned from `GET /deploy?uuid=` response body |
