package admin

import (
	"fmt"
	"founders-toolkit-api/internal/config"
	"founders-toolkit-api/internal/deployer"
	"founders-toolkit-api/internal/response"
	"log"
	"math/rand"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

const templateRepo = "https://git.agentcompany.cloud/kampaiadmin/fullstack-template"

var adjectives = []string{
	"brave", "calm", "dark", "eager", "fast", "gold", "hazy", "idle",
	"jade", "kind", "lazy", "mild", "neat", "odd", "pale", "quick",
	"rare", "safe", "tall", "vast", "warm", "wild", "zany",
}

var nouns = []string{
	"apex", "base", "core", "deck", "echo", "flux", "gate", "hive",
	"iris", "jack", "kite", "lane", "mesh", "node", "orb", "pike",
	"quad", "reef", "sail", "tide", "unit", "vale", "wave", "zone",
}

func randomSlug() string {
	r := rand.New(rand.NewSource(time.Now().UnixNano()))
	adj := adjectives[r.Intn(len(adjectives))]
	noun := nouns[r.Intn(len(nouns))]
	suffix := fmt.Sprintf("%04d", r.Intn(10000))
	return fmt.Sprintf("test-%s-%s-%s", adj, noun, suffix)
}

// TestDeploy handles POST /admin/test-deploy
// Deploys the fullstack template directly to Coolify with a random slug — no build required.
func TestDeploy(appCfg *config.AppConfig) gin.HandlerFunc {
	return func(c *gin.Context) {
		slug := randomSlug()

		baseDomain := appCfg.Deployer.BaseDomain
		if baseDomain == "" {
			baseDomain = "tenkai.kampai.dev"
		}

		coolifyURL := appCfg.Deployer.CoolifyURL
		coolifyToken := os.Getenv("COOLIFY_TOKEN")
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

		fqdn := fmt.Sprintf("https://%s.%s", slug, baseDomain)

		giteaToken := os.Getenv("GITEA_TOKEN")
		host := strings.TrimPrefix(strings.TrimPrefix(templateRepo, "https://"), "http://")
		repoURL := fmt.Sprintf("https://%s@%s", giteaToken, host)

		log.Printf("[admin/test-deploy] slug=%s fqdn=%s repoURL=%s", slug, fqdn, repoURL)

		client := deployer.NewCoolifyClient(coolifyURL, coolifyToken, projectUUID, environmentUUID, serverUUID, privateKeyUUID)

		appUUID, err := client.CreateGitApp(slug, repoURL, "main", fqdn)
		if err != nil {
			response.Respond(c, http.StatusInternalServerError, "Failed to create Coolify app: "+err.Error(), nil)
			return
		}

		// Coolify's /public endpoint strips the hostname from the repo URL — patch it back immediately (same fix as the regular deployer)
		log.Printf("[admin/test-deploy] patching git_repository on app=%s to enforce full URL", appUUID)
		if patchErr := client.UpdateGitRepository(appUUID, repoURL); patchErr != nil {
			log.Printf("[admin/test-deploy] WARNING: post-create patch failed: %v", patchErr)
		}

		result, err := client.TriggerDeploy(appUUID)
		if err != nil {
			response.Respond(c, http.StatusInternalServerError, "App created but deploy trigger failed: "+err.Error(), nil)
			return
		}

		response.Respond(c, http.StatusAccepted, "Test deployment triggered", gin.H{
			"slug":            slug,
			"fqdn":            fqdn,
			"app_uuid":        appUUID,
			"deployment_uuid": result.DeploymentUUID,
		})
	}
}
