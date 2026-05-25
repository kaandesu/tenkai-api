package admin

import (
	"founders-toolkit-api/internal/auth"
	"founders-toolkit-api/internal/config"
	"founders-toolkit-api/internal/database"
	"founders-toolkit-api/internal/response"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
)

func ListUsers(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
		pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
		if page < 1 {
			page = 1
		}
		if pageSize < 1 || pageSize > 100 {
			pageSize = 20
		}
		search := c.Query("search")
		users, total, err := db.GetAllUsersPaginated(page, pageSize, search)
		if err != nil {
			response.Respond(c, http.StatusInternalServerError, "Failed to fetch users", nil)
			return
		}
		response.Respond(c, http.StatusOK, "Users fetched successfully", gin.H{
			"users":     users,
			"total":     total,
			"page":      page,
			"page_size": pageSize,
		})
	}
}

func GetUser(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		user, err := db.FindUserById(c.Param("id"))
		if err != nil {
			response.Respond(c, http.StatusNotFound, "User not found", nil)
			return
		}
		response.Respond(c, http.StatusOK, "User fetched successfully", user)
	}
}

func DeleteUser(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		user, err := db.FindUserById(c.Param("id"))
		if err != nil {
			response.Respond(c, http.StatusNotFound, "User not found", nil)
			return
		}
		if _, err := db.DeleteUser(user); err != nil {
			response.Respond(c, http.StatusInternalServerError, "Failed to delete user", nil)
			return
		}
		response.Respond(c, http.StatusOK, "User deleted successfully", nil)
	}
}

func UpdateUserCredits(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		var body struct {
			Credits int64 `json:"credits" binding:"required"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			response.Respond(c, http.StatusBadRequest, "credits is required", nil)
			return
		}
		userIDStr := c.Param("id")
		userID, err := strconv.ParseInt(userIDStr, 10, 64)
		if err != nil {
			response.Respond(c, http.StatusBadRequest, "Invalid user ID", nil)
			return
		}
		user, err := db.AdminUpdateUser(userID, map[string]any{"credits": body.Credits})
		if err != nil {
			response.Respond(c, http.StatusNotFound, "User not found", nil)
			return
		}
		response.Respond(c, http.StatusOK, "Credits updated successfully", user)
	}
}

func UpdateRunBackground(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		var body struct {
			RunBackground *bool `json:"run_background" binding:"required"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			response.Respond(c, http.StatusBadRequest, "run_background is required", nil)
			return
		}
		userIDStr := c.Param("id")
		userID, err := strconv.ParseInt(userIDStr, 10, 64)
		if err != nil {
			response.Respond(c, http.StatusBadRequest, "Invalid user ID", nil)
			return
		}
		user, err := db.AdminUpdateUser(userID, map[string]any{"run_background": *body.RunBackground})
		if err != nil {
			response.Respond(c, http.StatusNotFound, "User not found", nil)
			return
		}
		response.Respond(c, http.StatusOK, "run_background updated successfully", user)
	}
}

func UpdateUserRole(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		var body struct {
			Role string `json:"role" binding:"required"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			response.Respond(c, http.StatusBadRequest, "role is required", nil)
			return
		}
		if body.Role != "admin" && body.Role != "user" {
			response.Respond(c, http.StatusBadRequest, "role must be 'admin' or 'user'", nil)
			return
		}
		userIDStr := c.Param("id")
		userID, err := strconv.ParseInt(userIDStr, 10, 64)
		if err != nil {
			response.Respond(c, http.StatusBadRequest, "Invalid user ID", nil)
			return
		}
		user, err := db.AdminUpdateUser(userID, map[string]any{"role": body.Role})
		if err != nil {
			response.Respond(c, http.StatusNotFound, "User not found", nil)
			return
		}
		response.Respond(c, http.StatusOK, "Role updated successfully", user)
	}
}

func GetUserCompanies(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		userID, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil {
			response.Respond(c, http.StatusBadRequest, "Invalid user ID", nil)
			return
		}
		companies, err := db.GetCompaniesByUserID(userID)
		if err != nil {
			response.Respond(c, http.StatusInternalServerError, "Failed to fetch companies", nil)
			return
		}
		response.Respond(c, http.StatusOK, "Companies fetched successfully", companies)
	}
}

func GetUserAgents(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		userID, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil {
			response.Respond(c, http.StatusBadRequest, "Invalid user ID", nil)
			return
		}
		agents, err := db.GetAgentsByUserID(userID)
		if err != nil {
			response.Respond(c, http.StatusInternalServerError, "Failed to fetch agents", nil)
			return
		}
		response.Respond(c, http.StatusOK, "Agents fetched successfully", agents)
	}
}

func GetUserLandingPages(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		userID, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil {
			response.Respond(c, http.StatusBadRequest, "Invalid user ID", nil)
			return
		}
		pages, err := db.GetLandingPagesByUserID(userID)
		if err != nil {
			response.Respond(c, http.StatusInternalServerError, "Failed to fetch landing pages", nil)
			return
		}
		response.Respond(c, http.StatusOK, "Landing pages fetched successfully", pages)
	}
}

func GetUserPosts(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		userID, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil {
			response.Respond(c, http.StatusBadRequest, "Invalid user ID", nil)
			return
		}
		posts, err := db.GetSocialMediaPostsByUserID(userID)
		if err != nil {
			response.Respond(c, http.StatusInternalServerError, "Failed to fetch posts", nil)
			return
		}
		response.Respond(c, http.StatusOK, "Posts fetched successfully", posts)
	}
}

func GetUserWaitingListCount(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		userID, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil {
			response.Respond(c, http.StatusBadRequest, "Invalid user ID", nil)
			return
		}
		count, err := db.GetWaitingListCountByUserID(userID)
		if err != nil {
			response.Respond(c, http.StatusInternalServerError, "Failed to fetch count", nil)
			return
		}
		response.Respond(c, http.StatusOK, "Waiting list count fetched successfully", gin.H{"count": count})
	}
}

func GetStats(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		stats, err := db.GetAdminStats()
		if err != nil {
			response.Respond(c, http.StatusInternalServerError, "Failed to fetch stats", nil)
			return
		}
		response.Respond(c, http.StatusOK, "Stats fetched successfully", stats)
	}
}

func ListTopUpRequests(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		requests, err := db.GetAllTopUpRequests()
		if err != nil {
			response.Respond(c, http.StatusInternalServerError, "Failed to fetch top-up requests", nil)
			return
		}
		response.Respond(c, http.StatusOK, "Top-up requests fetched successfully", requests)
	}
}

func ListMarketplaceAgents(db *database.Service, agentCfg *config.AgentsConfig) gin.HandlerFunc {
	return func(c *gin.Context) {
		agents, err := db.GetMarketplaceAgents(agentCfg)
		if err != nil {
			response.Respond(c, http.StatusInternalServerError, "Failed to fetch marketplace agents", nil)
			return
		}
		response.Respond(c, http.StatusOK, "Marketplace agents fetched successfully", agents)
	}
}

func ToggleMarketplaceAgent(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		agentID := c.Param("agentId")
		field := c.Param("field") // "availability" or "visibility"
		if err := db.ToggleMarketplaceField(agentID, field); err != nil {
			if err.Error() == "invalid field: must be 'availability' or 'visibility'" {
				response.Respond(c, http.StatusBadRequest, err.Error(), nil)
				return
			}
			response.Respond(c, http.StatusNotFound, "Agent not found", nil)
			return
		}
		response.Respond(c, http.StatusOK, "Updated successfully", nil)
	}
}

func ListCompanies(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
		pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
		if page < 1 {
			page = 1
		}
		if pageSize < 1 || pageSize > 100 {
			pageSize = 20
		}
		search := c.Query("search")
		companies, total, err := db.GetAllCompaniesPaginated(page, pageSize, search)
		if err != nil {
			response.Respond(c, http.StatusInternalServerError, "Failed to fetch companies", nil)
			return
		}
		response.Respond(c, http.StatusOK, "Companies fetched successfully", gin.H{
			"companies": companies,
			"total":     total,
			"page":      page,
			"page_size": pageSize,
		})
	}
}

func GetConfiguration(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		configs, err := db.GetAllConfig()
		if err != nil {
			response.Respond(c, http.StatusInternalServerError, "Failed to fetch configuration", nil)
			return
		}
		response.Respond(c, http.StatusOK, "Configuration fetched successfully", configs)
	}
}

func UpdateConfiguration(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		var body struct {
			StartingCredits *int64 `json:"starting_credits"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			response.Respond(c, http.StatusBadRequest, err.Error(), nil)
			return
		}
		if body.StartingCredits == nil {
			response.Respond(c, http.StatusBadRequest, "at least one field is required", nil)
			return
		}
		if *body.StartingCredits < 0 {
			response.Respond(c, http.StatusBadRequest, "starting_credits must be non-negative", nil)
			return
		}
		if err := db.SetConfig("starting_credits", strconv.FormatInt(*body.StartingCredits, 10)); err != nil {
			response.Respond(c, http.StatusInternalServerError, "Failed to update configuration", nil)
			return
		}
		configs, err := db.GetAllConfig()
		if err != nil {
			response.Respond(c, http.StatusInternalServerError, "Updated but failed to fetch new config", nil)
			return
		}
		response.Respond(c, http.StatusOK, "Configuration updated successfully", configs)
	}
}

func GetAnalytics(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		hearAbout, err := db.GetHearAboutStats()
		if err != nil {
			response.Respond(c, http.StatusInternalServerError, "Failed to fetch hear about stats", nil)
			return
		}
		nextFeatures, err := db.GetNextFeaturesStats()
		if err != nil {
			response.Respond(c, http.StatusInternalServerError, "Failed to fetch next features stats", nil)
			return
		}
		response.Respond(c, http.StatusOK, "Analytics fetched successfully", gin.H{
			"hear_about":    hearAbout,
			"next_features": nextFeatures,
		})
	}
}

func ListNextFeatures(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
		pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
		if page < 1 {
			page = 1
		}
		if pageSize < 1 || pageSize > 100 {
			pageSize = 20
		}
		entries, total, err := db.GetAllNextFeatures(page, pageSize)
		if err != nil {
			response.Respond(c, http.StatusInternalServerError, "Failed to fetch next features", nil)
			return
		}
		response.Respond(c, http.StatusOK, "Next features fetched successfully", gin.H{
			"entries":   entries,
			"total":     total,
			"page":      page,
			"page_size": pageSize,
		})
	}
}

type authProviderStatus struct {
	Provider string `json:"provider"`
	Label    string `json:"label"`
	Enabled  bool   `json:"enabled"`
}

func GetAuthProviders(db *database.Service, authCfg *config.AuthConfig) gin.HandlerFunc {
	return func(c *gin.Context) {
		providers := []authProviderStatus{
			{
				Provider: auth.ProviderCustom,
				Label:    authCfg.Providers.Custom.Label,
				Enabled:  auth.ProviderEnabled(db, auth.ProviderCustom, authCfg.Providers.Custom.Enabled),
			},
			{
				Provider: auth.ProviderGoogle,
				Label:    authCfg.Providers.Google.Label,
				Enabled:  auth.ProviderEnabled(db, auth.ProviderGoogle, authCfg.Providers.Google.Enabled),
			},
		}
		response.Respond(c, http.StatusOK, "Auth providers fetched successfully", providers)
	}
}

func UpdateAuthProvider(db *database.Service, authCfg *config.AuthConfig) gin.HandlerFunc {
	return func(c *gin.Context) {
		provider := c.Param("provider")
		if provider != auth.ProviderCustom && provider != auth.ProviderGoogle {
			response.Respond(c, http.StatusBadRequest, "provider must be 'custom' or 'google'", nil)
			return
		}
		var body struct {
			Enabled *bool `json:"enabled" binding:"required"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			response.Respond(c, http.StatusBadRequest, "enabled is required", nil)
			return
		}
		val := "false"
		if *body.Enabled {
			val = "true"
		}
		if err := db.SetConfig("auth_provider_"+provider+"_enabled", val); err != nil {
			response.Respond(c, http.StatusInternalServerError, "Failed to update provider", nil)
			return
		}
		providers := []authProviderStatus{
			{
				Provider: auth.ProviderCustom,
				Label:    authCfg.Providers.Custom.Label,
				Enabled:  auth.ProviderEnabled(db, auth.ProviderCustom, authCfg.Providers.Custom.Enabled),
			},
			{
				Provider: auth.ProviderGoogle,
				Label:    authCfg.Providers.Google.Label,
				Enabled:  auth.ProviderEnabled(db, auth.ProviderGoogle, authCfg.Providers.Google.Enabled),
			},
		}
		response.Respond(c, http.StatusOK, "Auth provider updated successfully", providers)
	}
}

func UpdateReferralConfig(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		var body struct {
			ReferrerCredits *int `json:"referrer_credits"`
			SignupCredits   *int `json:"signup_credits"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			response.Respond(c, http.StatusBadRequest, err.Error(), nil)
			return
		}
		if body.ReferrerCredits == nil && body.SignupCredits == nil {
			response.Respond(c, http.StatusBadRequest, "at least one of referrer_credits or signup_credits is required", nil)
			return
		}
		if body.ReferrerCredits != nil && *body.ReferrerCredits < 0 {
			response.Respond(c, http.StatusBadRequest, "referrer_credits must be non-negative", nil)
			return
		}
		if body.SignupCredits != nil && *body.SignupCredits < 0 {
			response.Respond(c, http.StatusBadRequest, "signup_credits must be non-negative", nil)
			return
		}

		if body.ReferrerCredits != nil {
			if err := db.SetConfig("referral_referrer_credits", strconv.Itoa(*body.ReferrerCredits)); err != nil {
				response.Respond(c, http.StatusInternalServerError, "Failed to update referrer_credits", nil)
				return
			}
		}
		if body.SignupCredits != nil {
			if err := db.SetConfig("referral_signup_credits", strconv.Itoa(*body.SignupCredits)); err != nil {
				response.Respond(c, http.StatusInternalServerError, "Failed to update signup_credits", nil)
				return
			}
		}

		referrerCredits, signupCredits, _ := db.GetReferralConfig()
		response.Respond(c, http.StatusOK, "Referral configuration updated successfully", gin.H{
			"referrer_credits": referrerCredits,
			"signup_credits":   signupCredits,
		})
	}
}
