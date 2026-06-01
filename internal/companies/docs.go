package companies

import (
	"founders-toolkit-api/internal/database"
	"founders-toolkit-api/internal/response"
	"founders-toolkit-api/models"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func CreateCompanyDocs(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		_u, _ := c.Get("user")
		user := _u.(models.User)

		companyID := c.Param("id")

		if _, err := db.GetCompanyByID(companyID, user.ID); err != nil {
			response.Respond(c, http.StatusNotFound, "Company not found", nil)
			return
		}

		existing, err := db.GetCompanyDoc(companyID, user.ID)
		if err == nil && existing.ID != 0 {
			response.Respond(c, http.StatusConflict, "Company docs already exist", nil)
			return
		}

		var body struct {
			UserName       string   `json:"user_name" binding:"required"`
			CompanyName    string   `json:"company_name" binding:"required"`
			About          string   `json:"about"`
			CompanyIdea    string   `json:"company_idea"`
			Involvement    int      `json:"involvement"`
			BrandVibe      string   `json:"brand_vibe"`
			SelectedColors []string `json:"selected_colors"`
		}

		if err := c.ShouldBindJSON(&body); err != nil {
			response.Respond(c, http.StatusBadRequest, err.Error(), nil)
			return
		}

		cid, err := strconv.ParseInt(companyID, 10, 64)
		if err != nil {
			response.Respond(c, http.StatusBadRequest, "Invalid company ID", nil)
			return
		}

		input := DocInput{
			UserName:       body.UserName,
			About:          body.About,
			CompanyName:    body.CompanyName,
			CompanyIdea:    body.CompanyIdea,
			Involvement:    body.Involvement,
			BrandVibe:      body.BrandVibe,
			SelectedColors: body.SelectedColors,
		}

		preference, ideaJSON, err := GenerateCompanyDocs(input)
		if err != nil {
			response.Respond(c, http.StatusInternalServerError, "Failed to generate docs", nil)
			return
		}

		doc := &models.CompanyDoc{
			UserID:         user.ID,
			CompanyID:      cid,
			UserName:       body.UserName,
			About:          body.About,
			CompanyName:    body.CompanyName,
			CompanyIdea:    body.CompanyIdea,
			Involvement:    body.Involvement,
			BrandVibe:      body.BrandVibe,
			SelectedColors: models.StringArray(body.SelectedColors),
			PreferenceDoc:  preference,
			IdeaJSON:       ideaJSON,
		}

		if err := db.CreateCompanyDoc(doc); err != nil {
			response.Respond(c, http.StatusInternalServerError, "Failed to save docs", nil)
			return
		}

		response.Respond(c, http.StatusCreated, "Company docs created successfully", doc)
	}
}

func GetCompanyDocs(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		_u, _ := c.Get("user")
		user := _u.(models.User)

		companyID := c.Param("id")

		doc, err := db.GetCompanyDoc(companyID, user.ID)
		if err != nil {
			response.Respond(c, http.StatusNotFound, "Company docs not found", nil)
			return
		}

		response.Respond(c, http.StatusOK, "Company docs fetched successfully", doc)
	}
}

func UpdateBrandingDoc(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		_u, _ := c.Get("user")
		user := _u.(models.User)

		companyID := c.Param("id")

		var body struct {
			Content string `json:"content" binding:"required"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			response.Respond(c, http.StatusBadRequest, err.Error(), nil)
			return
		}

		if err := db.UpdateCompanyDocField(companyID, user.ID, "branding_doc", body.Content); err != nil {
			if err == gorm.ErrRecordNotFound {
				response.Respond(c, http.StatusNotFound, "Company docs not found", nil)
				return
			}
			response.Respond(c, http.StatusInternalServerError, "Failed to update branding doc", nil)
			return
		}

		response.Respond(c, http.StatusOK, "Branding doc updated successfully", nil)
	}
}

func ApplyBrandingDoc(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		_u, _ := c.Get("user")
		user := _u.(models.User)

		companyID := c.Param("id")

		if _, err := db.GetCompanyByID(companyID, user.ID); err != nil {
			response.Respond(c, http.StatusNotFound, "Company not found", nil)
			return
		}

		var body BrandingInput
		if err := c.ShouldBindJSON(&body); err != nil {
			response.Respond(c, http.StatusBadRequest, err.Error(), nil)
			return
		}

		md := RenderBrandingMarkdown(body)

		if err := db.UpdateCompanyDocField(companyID, user.ID, "branding_doc", md); err != nil {
			if err == gorm.ErrRecordNotFound {
				response.Respond(c, http.StatusNotFound, "Company docs not found", nil)
				return
			}
			response.Respond(c, http.StatusInternalServerError, "Failed to apply branding", nil)
			return
		}

		response.Respond(c, http.StatusOK, "Branding applied successfully", gin.H{"branding_doc": md})
	}
}

func UpdateDesignDoc(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		_u, _ := c.Get("user")
		user := _u.(models.User)

		companyID := c.Param("id")

		var body struct {
			Content string `json:"content" binding:"required"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			response.Respond(c, http.StatusBadRequest, err.Error(), nil)
			return
		}

		if err := db.UpdateCompanyDocField(companyID, user.ID, "design_doc", body.Content); err != nil {
			if err == gorm.ErrRecordNotFound {
				response.Respond(c, http.StatusNotFound, "Company docs not found", nil)
				return
			}
			response.Respond(c, http.StatusInternalServerError, "Failed to update design doc", nil)
			return
		}

		response.Respond(c, http.StatusOK, "Design doc updated successfully", nil)
	}
}

func UpdatePreferenceDoc(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		_u, _ := c.Get("user")
		user := _u.(models.User)

		companyID := c.Param("id")

		var body struct {
			Content string `json:"content" binding:"required"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			response.Respond(c, http.StatusBadRequest, err.Error(), nil)
			return
		}

		if err := db.UpdateCompanyDocField(companyID, user.ID, "preference_doc", body.Content); err != nil {
			if err == gorm.ErrRecordNotFound {
				response.Respond(c, http.StatusNotFound, "Company docs not found", nil)
				return
			}
			response.Respond(c, http.StatusInternalServerError, "Failed to update preference doc", nil)
			return
		}

		response.Respond(c, http.StatusOK, "Preference doc updated successfully", nil)
	}
}

// UpdateSetupStep persists the user's progress through the guided post-onboarding
// routine (intro → ideation → branding → roadmap → completed). The value is an
// opaque string owned by the frontend guided-setup state machine.
func UpdateSetupStep(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		_u, _ := c.Get("user")
		user := _u.(models.User)

		companyID := c.Param("id")

		var body struct {
			Content string `json:"content" binding:"required"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			response.Respond(c, http.StatusBadRequest, err.Error(), nil)
			return
		}

		if err := db.UpdateCompanyDocField(companyID, user.ID, "setup_step", body.Content); err != nil {
			if err == gorm.ErrRecordNotFound {
				response.Respond(c, http.StatusNotFound, "Company docs not found", nil)
				return
			}
			response.Respond(c, http.StatusInternalServerError, "Failed to update setup step", nil)
			return
		}

		response.Respond(c, http.StatusOK, "Setup step updated successfully", nil)
	}
}
