package config

import "os"

// APIBaseURL returns the public base URL of this API.
// Set APP_ENVIRONMENT=develop to use the local dev server.
// Any other value (or unset) uses the production URL.
func APIBaseURL() string {
	if os.Getenv("APP_ENVIRONMENT") == "develop" {
		return "http://localhost:8313"
	}
	return "https://api.agentcompany.cloud"
}
