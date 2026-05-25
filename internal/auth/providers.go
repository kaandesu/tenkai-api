package auth

import (
	"founders-toolkit-api/internal/config"
	"founders-toolkit-api/internal/database"
	"founders-toolkit-api/internal/response"
	"net/http"

	"github.com/gin-gonic/gin"
)

const (
	ProviderCustom = "custom"
	ProviderGoogle = "google"
)

type providerInfo struct {
	Type             string `json:"type"`
	Label            string `json:"label"`
	RedirectEndpoint string `json:"redirect_endpoint,omitempty"`
}

// ProviderEnabled checks the DB config for an enabled override, falling back to the YAML default.
func ProviderEnabled(db *database.Service, provider string, yamlDefault bool) bool {
	val, err := db.GetConfig("auth_provider_" + provider + "_enabled")
	if err != nil {
		return yamlDefault
	}
	return val == "true"
}

func GetProviders(db *database.Service, authCfg *config.AuthConfig) gin.HandlerFunc {
	return func(c *gin.Context) {
		providers := []providerInfo{}

		if ProviderEnabled(db, ProviderCustom, authCfg.Providers.Custom.Enabled) {
			providers = append(providers, providerInfo{
				Type:  ProviderCustom,
				Label: authCfg.Providers.Custom.Label,
			})
		}

		if ProviderEnabled(db, ProviderGoogle, authCfg.Providers.Google.Enabled) {
			providers = append(providers, providerInfo{
				Type:             ProviderGoogle,
				Label:            authCfg.Providers.Google.Label,
				RedirectEndpoint: authCfg.Providers.Google.RedirectEndpoint,
			})
		}

		response.Respond(c, http.StatusOK, "Auth providers", providers)
	}
}
