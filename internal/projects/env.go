package projects

import (
	"founders-toolkit-api/internal/config"
	"founders-toolkit-api/internal/crypto"
	"founders-toolkit-api/internal/database"
	"founders-toolkit-api/internal/response"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// envOut is the masked, safe-to-display shape for an env var.
type envOut struct {
	Key      string `json:"key"`
	Source   string `json:"source"`
	Required bool   `json:"required"`
	IsSecret bool   `json:"is_secret"`
	HasValue bool   `json:"has_value"`
	Preview  string `json:"preview,omitempty"` // last 4 chars for non-secrets / confirmation
}

// GetEnvs handles GET /projects/:slug/env — returns keys with masked values.
func GetEnvs(db *database.Service, appCfg *config.AppConfig) gin.HandlerFunc {
	return func(c *gin.Context) {
		p, _, ok := ownedProject(c, db)
		if !ok {
			return
		}
		// Older Supabase projects only stored 6 vars; lazily backfill the full set
		// from the committed .env so the ENV list matches Coolify. Idempotent.
		BackfillSupabaseEnv(db, appCfg, &p)
		envs, err := db.GetProjectEnvs(p.ID)
		if err != nil {
			response.Respond(c, http.StatusInternalServerError, "Failed to load env vars", nil)
			return
		}
		out := make([]envOut, 0, len(envs))
		for _, e := range envs {
			o := envOut{Key: e.Key, Source: e.Source, Required: e.Required, IsSecret: e.IsSecret}
			if e.Value != "" {
				o.HasValue = true
				if plain, derr := crypto.Decrypt(e.Value, secretKey()); derr == nil && plain != "" {
					if e.IsSecret {
						o.Preview = mask(plain)
					} else {
						o.Preview = plain
					}
				}
			}
			out = append(out, o)
		}
		response.Respond(c, http.StatusOK, "Env vars", out)
	}
}

// SetEnv handles PUT /projects/:slug/env — upsert one or more env vars (encrypted),
// then queue a redeploy so the running app picks them up.
func SetEnv(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		p, _, ok := ownedProject(c, db)
		if !ok {
			return
		}
		var body struct {
			Vars []struct {
				Key      string `json:"key" binding:"required"`
				Value    string `json:"value"`
				IsSecret *bool  `json:"is_secret"`
			} `json:"vars" binding:"required,min=1"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			response.Respond(c, http.StatusBadRequest, err.Error(), nil)
			return
		}
		for _, v := range body.Vars {
			if strings.TrimSpace(v.Key) == "" {
				continue
			}
			isSecret := true
			if v.IsSecret != nil {
				isSecret = *v.IsSecret
			}
			if err := SetEnvValue(db, &p, v.Key, v.Value, isSecret); err != nil {
				response.Respond(c, http.StatusInternalServerError, "Failed to save env var", nil)
				return
			}
		}
		// Env vars saved. No auto-redeploy — the agent asks the user to confirm first.
		response.Respond(c, http.StatusOK, "Env vars saved", nil)
	}
}

// DeleteEnv handles DELETE /projects/:slug/env/:key.
func DeleteEnv(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		p, _, ok := ownedProject(c, db)
		if !ok {
			return
		}
		if err := db.DeleteProjectEnv(p.ID, c.Param("key")); err != nil {
			response.Respond(c, http.StatusInternalServerError, "Failed to delete env var", nil)
			return
		}
		response.Respond(c, http.StatusOK, "Env var deleted", nil)
	}
}

func mask(s string) string {
	if len(s) <= 4 {
		return strings.Repeat("•", len(s))
	}
	return strings.Repeat("•", 4) + s[len(s)-4:]
}
