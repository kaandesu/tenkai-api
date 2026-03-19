package companies

import (
	"founders-toolkit-api/internal/database"
	"founders-toolkit-api/internal/response"
	"founders-toolkit-api/models"
	"net/http"

	"github.com/gin-gonic/gin"
)

func CreateCompany(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		_u, _ := c.Get("user")
		user := _u.(models.User)

		var body struct {
			Name           string `json:"name" binding:"required"`
			Description    string `json:"description"`
			LandingPageURL string `json:"landing_page_url"`
			Type           string `json:"type"`
			LogoURL        string `json:"logo_url"`
		}

		if err := c.ShouldBindJSON(&body); err != nil {
			response.Respond(c, http.StatusBadRequest, err.Error(), nil)
			return
		}

		company := models.Company{
			UserID:         user.ID,
			Name:           body.Name,
			Description:    body.Description,
			LandingPageURL: body.LandingPageURL,
			Type:           body.Type,
			LogoURL:        body.LogoURL,
		}

		if err := db.CreateCompany(&company); err != nil {
			response.Respond(c, http.StatusInternalServerError, "Failed to create company", nil)
			return
		}

		response.Respond(c, http.StatusCreated, "Company created successfully", company)
	}
}

func GetCompanies(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		_u, _ := c.Get("user")
		user := _u.(models.User)

		companies, err := db.GetCompaniesByUserID(user.ID)
		if err != nil {
			response.Respond(c, http.StatusInternalServerError, "Failed to fetch companies", nil)
			return
		}

		response.Respond(c, http.StatusOK, "Companies fetched successfully", companies)
	}
}

func GetCompany(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		_u, _ := c.Get("user")
		user := _u.(models.User)

		id := c.Param("id")

		company, err := db.GetCompanyByID(id, user.ID)
		if err != nil {
			response.Respond(c, http.StatusNotFound, "Company not found", nil)
			return
		}

		response.Respond(c, http.StatusOK, "Company fetched successfully", company)
	}
}

func EditCompany(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		_u, _ := c.Get("user")
		user := _u.(models.User)

		id := c.Param("id")

		var body struct {
			Name           *string `json:"name"`
			Description    *string `json:"description"`
			LandingPageURL *string `json:"landing_page_url"`
			Type           *string `json:"type"`
			LogoURL        *string `json:"logo_url"`
		}

		if err := c.ShouldBindJSON(&body); err != nil {
			response.Respond(c, http.StatusBadRequest, err.Error(), nil)
			return
		}

		updates := map[string]any{}
		if body.Name != nil {
			updates["name"] = *body.Name
		}
		if body.Description != nil {
			updates["description"] = *body.Description
		}
		if body.LandingPageURL != nil {
			updates["landing_page_url"] = *body.LandingPageURL
		}
		if body.Type != nil {
			updates["type"] = *body.Type
		}
		if body.LogoURL != nil {
			updates["logo_url"] = *body.LogoURL
		}

		company, err := db.UpdateCompany(id, user.ID, updates)
		if err != nil {
			response.Respond(c, http.StatusNotFound, "Company not found", nil)
			return
		}

		response.Respond(c, http.StatusOK, "Company updated successfully", company)
	}
}

func DeleteCompany(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		_u, _ := c.Get("user")
		user := _u.(models.User)

		id := c.Param("id")

		if err := db.DeleteCompany(id, user.ID); err != nil {
			response.Respond(c, http.StatusNotFound, "Company not found", nil)
			return
		}

		response.Respond(c, http.StatusOK, "Company deleted successfully", nil)
	}
}

func AssignAgent(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		_u, _ := c.Get("user")
		user := _u.(models.User)

		companyID := c.Param("id")

		var body struct {
			AgentID int64 `json:"agent_id" binding:"required"`
		}

		if err := c.ShouldBindJSON(&body); err != nil {
			response.Respond(c, http.StatusBadRequest, err.Error(), nil)
			return
		}

		// Verify company belongs to user
		company, err := db.GetCompanyByID(companyID, user.ID)
		if err != nil {
			response.Respond(c, http.StatusNotFound, "Company not found", nil)
			return
		}

		ca := models.CompanyAgent{
			UserID:    user.ID,
			CompanyID: company.ID,
			AgentID:   body.AgentID,
		}

		if err := db.AssignAgentToCompany(&ca); err != nil {
			response.Respond(c, http.StatusConflict, "Agent already assigned to this company", nil)
			return
		}

		response.Respond(c, http.StatusCreated, "Agent assigned successfully", ca)
	}
}

func GetCompanyAgents(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		_u, _ := c.Get("user")
		user := _u.(models.User)

		companyID := c.Param("id")

		agents, err := db.GetCompanyAgents(companyID, user.ID)
		if err != nil {
			response.Respond(c, http.StatusInternalServerError, "Failed to fetch company agents", nil)
			return
		}

		response.Respond(c, http.StatusOK, "Company agents fetched successfully", agents)
	}
}

func RemoveAgent(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		_u, _ := c.Get("user")
		user := _u.(models.User)

		companyID := c.Param("id")
		agentID := c.Param("agentId")

		if err := db.RemoveAgentFromCompany(companyID, agentID, user.ID); err != nil {
			response.Respond(c, http.StatusNotFound, "Assignment not found", nil)
			return
		}

		response.Respond(c, http.StatusOK, "Agent removed from company successfully", nil)
	}
}
