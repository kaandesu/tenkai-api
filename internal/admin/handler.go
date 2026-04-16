package admin

import (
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
