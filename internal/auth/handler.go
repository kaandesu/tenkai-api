package auth

import (
	"fmt"
	"founders-toolkit-api/internal/companies"
	"founders-toolkit-api/internal/config"
	"founders-toolkit-api/internal/database"
	"founders-toolkit-api/internal/response"
	"founders-toolkit-api/models"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
)


const (
	ErrUserExists      = "User already exists"
	ErrUserNotFound    = "User does not exist"
	ErrInvalidPassword = "Invalid password"
	ErrTokenFailure    = "Failed to create token"
)

func SignUp(db *database.Service, agentCfg *config.AgentsConfig, appCfg *config.AppConfig) gin.HandlerFunc {
	return func(c *gin.Context) {
		var body struct {
			Email    string `json:"email" binding:"required,email"`
			Password string `json:"password" binding:"required,min=6"`
			InviteID string `json:"invite_id"`
			Onboard  *struct {
				Name           string   `json:"name"`
				About          string   `json:"about"`
				CompanyName    string   `json:"companyName"`
				CompanyIdea    string   `json:"companyIdea"`
				Involvement    int      `json:"involvement"`
				BrandVibe      string   `json:"brandVibe"`
				SelectedColors []string `json:"selectedColors"`
				HearAbout      string   `json:"hearAbout"`
			} `json:"onboard"`
		}

		if err := c.ShouldBindJSON(&body); err != nil {
			response.Respond(c, http.StatusBadRequest, err.Error(), nil)
			return
		}

		hashedPassword, err := bcrypt.GenerateFromPassword([]byte(body.Password), bcrypt.DefaultCost)
		if err != nil {
			response.Respond(c, http.StatusInternalServerError, ErrTokenFailure, nil)
			return
		}

		startingCredits := int64(appCfg.User.StartingCredits)
		if raw, err := db.GetConfig("starting_credits"); err == nil {
			if parsed, err := strconv.ParseInt(raw, 10, 64); err == nil {
				startingCredits = parsed
			}
		}

		user := &models.User{
			Email:         body.Email,
			Password:      string(hashedPassword),
			Credits:       startingCredits,
			RunBackground: true,
		}
		if body.Onboard != nil && body.Onboard.HearAbout != "" {
			user.HearAbout = &body.Onboard.HearAbout
		}

		if err := db.CreateUser(user); err != nil {
			response.Respond(c, http.StatusConflict, ErrUserExists, nil)
			return
		}

		if body.InviteID != "" {
			referrerCredits, signupCredits, _ := db.GetReferralConfig()
			if err := db.ClaimReferral(body.InviteID, user.ID, referrerCredits, signupCredits); err != nil {
				log.Printf("[signup] referral claim failed invite_id=%s user_id=%d err=%v", body.InviteID, user.ID, err)
			}
		}

		accessExpiry := time.Duration(appCfg.Auth.AccessTokenExpiryMinutes) * time.Minute
		refreshExpiry := time.Duration(appCfg.Auth.RefreshTokenExpiryDays) * 24 * time.Hour

		accessToken, err := GenerateAccessTokenString(*user, accessExpiry)
		if err != nil {
			response.Respond(c, http.StatusBadRequest, ErrTokenFailure, nil)
			return
		}

		refreshToken, err := GenerateRefreshTokenString(*user, refreshExpiry)
		if err != nil {
			response.Respond(c, http.StatusBadRequest, ErrTokenFailure, nil)
			return
		}

		data := gin.H{
			"access_token":  accessToken,
			"refresh_token": refreshToken,
			"expires_in":    appCfg.Auth.AccessTokenExpiryMinutes * 60,
			"role":          user.Role,
		}

		if body.Onboard != nil {
			baseSlug := companies.GenerateSlug(body.Onboard.CompanyName)
			company := &models.Company{
				UserID: user.ID,
				Name:   body.Onboard.CompanyName,
			}
			var createErr error
			for i := 0; i <= 10; i++ {
				if i == 0 {
					company.Slug = baseSlug
				} else {
					company.Slug = fmt.Sprintf("%s-%d", baseSlug, i+1)
				}
				createErr = db.CreateCompany(company)
				if createErr == nil {
					break
				}
			}
			if createErr != nil {
				log.Printf("[signup] failed to create company during onboarding: %v", createErr)
			} else {
				if err := db.SeedCompanyAgents(company.ID, user.ID, agentCfg); err != nil {
					log.Printf("[signup] failed to seed agents for company %d: %v", company.ID, err)
				}

				branding, design, preference, err := companies.GenerateCompanyDocs(companies.DocInput{
					UserName:       body.Onboard.Name,
					About:          body.Onboard.About,
					CompanyName:    body.Onboard.CompanyName,
					CompanyIdea:    body.Onboard.CompanyIdea,
					Involvement:    body.Onboard.Involvement,
					BrandVibe:      body.Onboard.BrandVibe,
					SelectedColors: body.Onboard.SelectedColors,
				})
				if err != nil {
					log.Printf("[signup] failed to generate company docs: %v", err)
				} else {
					doc := &models.CompanyDoc{
						UserID:         user.ID,
						CompanyID:      company.ID,
						UserName:       body.Onboard.Name,
						About:          body.Onboard.About,
						CompanyName:    body.Onboard.CompanyName,
						CompanyIdea:    body.Onboard.CompanyIdea,
						Involvement:    body.Onboard.Involvement,
						BrandVibe:      body.Onboard.BrandVibe,
						SelectedColors: models.StringArray(body.Onboard.SelectedColors),
						BrandingDoc:    branding,
						DesignDoc:      design,
						PreferenceDoc:  preference,
					}
					if err := db.CreateCompanyDoc(doc); err != nil {
						log.Printf("[signup] failed to save company doc: %v", err)
					} else {
						data["company"] = company
						data["company_doc"] = doc
					}
				}
			}
		}

		response.Respond(c, http.StatusCreated, "User created successfully", data)
	}
}

func Login(db *database.Service, appCfg *config.AppConfig) gin.HandlerFunc {
	return func(c *gin.Context) {
		var body struct {
			Email    string `json:"email"`
			Password string `json:"password"`
		}

		if err := c.ShouldBindJSON(&body); err != nil {
			response.Respond(c, http.StatusBadRequest, err.Error(), nil)
			return
		}

		user, err := db.FindUserByEmail(body.Email)
		if err != nil {
			response.Respond(c, http.StatusInternalServerError, "Something went wrong", nil)
			return
		}
		if user.ID == 0 {
			response.Respond(c, http.StatusNotFound, ErrUserNotFound, nil)
			return
		}

		err = bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(body.Password))
		if err != nil {
			response.Respond(c, http.StatusUnauthorized, ErrInvalidPassword, nil)
			return
		}

		accessExpiry := time.Duration(appCfg.Auth.AccessTokenExpiryMinutes) * time.Minute
		refreshExpiry := time.Duration(appCfg.Auth.RefreshTokenExpiryDays) * 24 * time.Hour

		accessToken, err := GenerateAccessTokenString(user, accessExpiry)
		if err != nil {
			response.Respond(c, http.StatusBadRequest, ErrTokenFailure, nil)
			return
		}

		refreshToken, err := GenerateRefreshTokenString(user, refreshExpiry)
		if err != nil {
			response.Respond(c, http.StatusBadRequest, ErrTokenFailure, nil)
			return
		}

		response.Respond(c, http.StatusOK, "Login successful",
			gin.H{
				"access_token":  accessToken,
				"refresh_token": refreshToken,
				"expires_in":    appCfg.Auth.AccessTokenExpiryMinutes * 60,
				"role":          user.Role,
			})
	}
}

func RefreshAccessToken(db *database.Service, appCfg *config.AppConfig) gin.HandlerFunc {
	return func(c *gin.Context) {
		var body struct {
			RefreshToken string `json:"refresh_token" binding:"required"`
		}

		if err := c.ShouldBindJSON(&body); err != nil {
			response.Respond(c, http.StatusBadRequest, err.Error(), nil)
			return
		}

		claims, err := ParseToken(body.RefreshToken)
		if err != nil {
			response.Respond(c, http.StatusUnauthorized, err.Error(), nil)
			return
		}

		userId := claims.Subject
		user, err := db.FindUserById(userId)
		if err != nil {
			response.Respond(c, http.StatusInternalServerError, err.Error(), nil)
			return
		}

		accessExpiry := time.Duration(appCfg.Auth.AccessTokenExpiryMinutes) * time.Minute
		accessToken, err := GenerateAccessTokenString(user, accessExpiry)
		if err != nil {
			response.Respond(c, http.StatusInternalServerError, ErrTokenFailure, nil)
		}
		response.Respond(c, http.StatusOK, "Token Refreshed",
			gin.H{
				"access_token": accessToken,
				"expires_in":   appCfg.Auth.AccessTokenExpiryMinutes * 60,
				"role":         user.Role,
			})
	}
}

const (
	ErrIncorrectCurrentPassword = "Current password is incorrect"
	ErrPasswordUpdateFailed     = "Password could not be updated"
	ErrHashFailure              = "Error while changing the password"
)

const (
	MsgPasswordChanged = "Password updated successfully"
)

func ChangePassword(db *database.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		_user, ok := c.Get("user")
		user := _user.(models.User)

		if !ok {
			response.Respond(c, http.StatusInternalServerError, "kullanici bulunamadi", nil)
			return
		}

		var body struct {
			CurrentPassword string `json:"current_password" binding:"required,min=4"`
			NewPassword     string `json:"new_password" binding:"required,min=4"`
		}

		if err := c.ShouldBindJSON(&body); err != nil {
			response.Respond(c, http.StatusBadRequest, err.Error(), nil)
			return
		}

		err := bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(body.CurrentPassword))
		if err != nil {
			response.Respond(c, http.StatusBadRequest, ErrIncorrectCurrentPassword, nil)
			return
		}

		hashedPassword, err := bcrypt.GenerateFromPassword([]byte(body.NewPassword), bcrypt.DefaultCost)
		if err != nil {
			response.Respond(c, http.StatusInternalServerError, ErrHashFailure, nil)
			return
		}

		if err := db.DB.Table("users").Where("id = ?", user.ID).Update("password", hashedPassword).Error; err != nil {
			response.Respond(c, http.StatusInternalServerError, ErrPasswordUpdateFailed, err.Error())
			return
		}

		response.Respond(c, http.StatusOK, MsgPasswordChanged, nil)
	}
}

func Logout(c *gin.Context) {
	c.SetCookie("Authorization", "", -1, "/", "", false, true)
	response.Respond(c, http.StatusOK, "Logged out successfully", nil)
}

func Validate(c *gin.Context) {
	response.Respond(c, http.StatusOK, "Logged in", nil)
}
