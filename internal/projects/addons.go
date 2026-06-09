package projects

import (
	"founders-toolkit-api/internal/config"
	"founders-toolkit-api/internal/database"
	"founders-toolkit-api/internal/deployer"
	"founders-toolkit-api/internal/response"
	"log"
	"net/http"
	"os"
	"strconv"

	"github.com/gin-gonic/gin"
)

func coolifyClient(appCfg *config.AppConfig) *deployer.CoolifyClient {
	// UUIDs are set via env vars (yaml values are empty placeholders); mirror the
	// same override logic used in deployer/config.go.
	projectUUID := appCfg.Deployer.CoolifyProjectUUID
	if v := os.Getenv("COOLIFY_PROJECT_UUID"); v != "" {
		projectUUID = v
	}
	environmentUUID := appCfg.Deployer.CoolifyEnvironmentUUID
	if v := os.Getenv("COOLIFY_ENVIRONMENT_UUID"); v != "" {
		environmentUUID = v
	}
	serverUUID := appCfg.Deployer.CoolifyServerUUID
	if v := os.Getenv("COOLIFY_SERVER_UUID"); v != "" {
		serverUUID = v
	}
	privateKeyUUID := appCfg.Deployer.CoolifyPrivateKeyUUID
	if v := os.Getenv("COOLIFY_PRIVATE_KEY_UUID"); v != "" {
		privateKeyUUID = v
	}
	dbPortStart := 54321
	if v := os.Getenv("COOLIFY_DB_PORT_START"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			dbPortStart = n
		}
	}
	dbPortEnd := 54399
	if v := os.Getenv("COOLIFY_DB_PORT_END"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > dbPortStart {
			dbPortEnd = n
		}
	}
	return deployer.NewCoolifyClient(
		appCfg.Deployer.CoolifyURL, os.Getenv("COOLIFY_TOKEN"),
		projectUUID, environmentUUID, serverUUID, privateKeyUUID,
	).WithDBPortRange(dbPortStart, dbPortEnd)
}

// ListAddons handles GET /projects/:slug/addons.
func ListAddons(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		p, _, ok := ownedProject(c, db)
		if !ok {
			return
		}
		addons, err := db.GetProjectAddons(p.ID)
		if err != nil {
			response.Respond(c, http.StatusInternalServerError, "Failed to list add-ons", nil)
			return
		}
		response.Respond(c, http.StatusOK, "Add-ons", addons)
	}
}

// AddAddon handles POST /projects/:slug/addons {type: postgres|redis} — provisions
// the resource in Coolify, injects its credentials as encrypted env, and redeploys.
func AddAddon(db *database.Service, appCfg *config.AppConfig) gin.HandlerFunc {
	return func(c *gin.Context) {
		p, _, ok := ownedProject(c, db)
		if !ok {
			return
		}
		var body struct {
			Type string `json:"type" binding:"required"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			response.Respond(c, http.StatusBadRequest, err.Error(), nil)
			return
		}

		if body.Type == "minio" {
			response.Respond(c, http.StatusNotImplemented, "Object storage (MinIO) add-on is coming soon", nil)
			return
		}
		addon, err := ProvisionAddon(db, appCfg, &p, body.Type)
		if err != nil {
			log.Printf("[projects] add-on %s provisioning failed for %s: %v", body.Type, p.Slug, err)
			response.Respond(c, http.StatusBadGateway, "Failed to provision add-on: "+err.Error(), nil)
			return
		}
		response.Respond(c, http.StatusOK, "Add-on provisioned; credentials injected", addon)
	}
}
