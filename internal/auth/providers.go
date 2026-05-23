package auth

import (
	"founders-toolkit-api/internal/config"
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

func GetProviders(authCfg *config.AuthConfig) gin.HandlerFunc {
	return func(c *gin.Context) {
		providers := []providerInfo{}

		if authCfg.Providers.Custom.Enabled {
			providers = append(providers, providerInfo{
				Type:  ProviderCustom,
				Label: authCfg.Providers.Custom.Label,
			})
		}

		if authCfg.Providers.Google.Enabled {
			providers = append(providers, providerInfo{
				Type:             ProviderGoogle,
				Label:            authCfg.Providers.Google.Label,
				RedirectEndpoint: authCfg.Providers.Google.RedirectEndpoint,
			})
		}

		response.Respond(c, http.StatusOK, "Auth providers", providers)
	}
}
