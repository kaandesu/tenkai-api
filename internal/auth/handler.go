package auth

import (
	"context"
	"fmt"
	"founders-toolkit-api/internal/companies"
	"founders-toolkit-api/internal/config"
	"founders-toolkit-api/internal/database"
	"founders-toolkit-api/internal/gitea"
	"founders-toolkit-api/internal/response"
	"founders-toolkit-api/models"
	"log"
	"math/rand"
	"net/http"
	"os"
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

type onboardPayload struct {
	Name           string
	About          string
	CompanyName    string
	CompanyIdea    string
	Involvement    int
	BrandVibe      string
	SelectedColors []string
	HearAbout      string
}

func launchCompanySetup(db *database.Service, appCfg *config.AppConfig, agentCfg *config.AgentsConfig, userID int64, ob onboardPayload) {
	if ob.CompanyName == companies.KampaiGeneratedName {
		generated, err := companies.GenerateCompanyName(ob.CompanyIdea)
		if err != nil {
			log.Printf("[onboard] failed to generate company name, using fallback: %v", err)
			ob.CompanyName = fmt.Sprintf("Pai%d", rand.Intn(1000))
		} else {
			ob.CompanyName = generated
		}
	}

	baseSlug := companies.GenerateSlug(ob.CompanyName)
	company := &models.Company{
		UserID: userID,
		Name:   ob.CompanyName,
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
		log.Printf("[onboard] failed to create company: %v", createErr)
		return
	}

	if err := db.SeedCompanyAgents(company.ID, userID, agentCfg); err != nil {
		log.Printf("[onboard] failed to seed agents for company %d: %v", company.ID, err)
	}

	polishedIdea, err := companies.PolishIdea(ob.CompanyIdea)
	if err != nil {
		log.Printf("[onboard] failed to polish idea, using raw: %v", err)
		polishedIdea = ob.CompanyIdea
	}

	type docsResult struct {
		preference string
		ideaJSON   models.JSONB
		err        error
	}
	docsCh := make(chan docsResult, 1)
	repoDone := make(chan struct{}, 1)

	go func() {
		p, idea, err := companies.GenerateCompanyDocs(companies.DocInput{
			UserName:       ob.Name,
			About:          ob.About,
			CompanyName:    ob.CompanyName,
			CompanyIdea:    polishedIdea,
			Involvement:    ob.Involvement,
			BrandVibe:      ob.BrandVibe,
			SelectedColors: ob.SelectedColors,
		})
		docsCh <- docsResult{p, idea, err}
	}()

	go func() {
		defer close(repoDone)
		gc := gitea.NewClient(appCfg.Gitea.URL, os.Getenv("GITEA_TOKEN"), appCfg.Gitea.Org)
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		if _, _, err := gc.ForkTemplate(ctx, company.Slug, appCfg.Gitea.TemplateOwner, appCfg.Gitea.TemplateRepo); err != nil {
			log.Printf("[onboard] failed to create Gitea repo for %s: %v", company.Slug, err)
			return
		}
		_ = gc.EnsureLabels(ctx, company.Slug)
		_ = gc.WriteFile(ctx, company.Slug, "idea.md",
			fmt.Sprintf("# %s\n\n%s\n", ob.CompanyName, polishedIdea), "Initial idea")
	}()

	dr := <-docsCh
	<-repoDone

	if dr.err != nil {
		log.Printf("[onboard] failed to generate company docs: %v", dr.err)
		return
	}

	doc := &models.CompanyDoc{
		UserID:         userID,
		CompanyID:      company.ID,
		UserName:       ob.Name,
		About:          ob.About,
		CompanyName:    ob.CompanyName,
		CompanyIdea:    polishedIdea,
		Involvement:    ob.Involvement,
		BrandVibe:      ob.BrandVibe,
		SelectedColors: models.StringArray(ob.SelectedColors),
		PreferenceDoc:  dr.preference,
		IdeaJSON:       dr.ideaJSON,
	}
	if err := db.CreateCompanyDoc(doc); err != nil {
		log.Printf("[onboard] failed to save company doc: %v", err)
	}
}

func Onboard(db *database.Service, appCfg *config.AppConfig, agentCfg *config.AgentsConfig) gin.HandlerFunc {
	return func(c *gin.Context) {
		user := c.MustGet("user").(models.User)
		var body struct {
			Name           string   `json:"name"`
			About          string   `json:"about"`
			CompanyName    string   `json:"companyName" binding:"required"`
			CompanyIdea    string   `json:"companyIdea"`
			Involvement    int      `json:"involvement"`
			BrandVibe      string   `json:"brandVibe"`
			SelectedColors []string `json:"selectedColors"`
			HearAbout      string   `json:"hearAbout"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			response.Respond(c, http.StatusBadRequest, err.Error(), nil)
			return
		}
		ob := onboardPayload{
			Name:           body.Name,
			About:          body.About,
			CompanyName:    body.CompanyName,
			CompanyIdea:    body.CompanyIdea,
			Involvement:    body.Involvement,
			BrandVibe:      body.BrandVibe,
			SelectedColors: body.SelectedColors,
			HearAbout:      body.HearAbout,
		}
		go launchCompanySetup(db, appCfg, agentCfg, user.ID, ob)
		response.Respond(c, http.StatusAccepted, "Company setup started", nil)
	}
}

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

		hashed := string(hashedPassword)
		user := &models.User{
			Email:         body.Email,
			Password:      &hashed,
			AuthProvider:  ProviderCustom,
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

		// Record the starting-credit grant in the ledger so history is complete.
		if startingCredits > 0 {
			_ = db.RecordLedger(user.ID, startingCredits, startingCredits, "signup", "starting_credits")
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
			"email":         user.Email,
		}

		response.Respond(c, http.StatusCreated, "User created successfully", data)

		if body.Onboard != nil {
			ob := onboardPayload{
				Name:           body.Onboard.Name,
				About:          body.Onboard.About,
				CompanyName:    body.Onboard.CompanyName,
				CompanyIdea:    body.Onboard.CompanyIdea,
				Involvement:    body.Onboard.Involvement,
				BrandVibe:      body.Onboard.BrandVibe,
				SelectedColors: body.Onboard.SelectedColors,
				HearAbout:      body.Onboard.HearAbout,
			}
			go launchCompanySetup(db, appCfg, agentCfg, user.ID, ob)
		}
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

		if user.AuthProvider != ProviderCustom && user.AuthProvider != "" {
			response.Respond(c, http.StatusBadRequest, "This account uses "+user.AuthProvider+" login. Please sign in with that provider.", nil)
			return
		}

		err = bcrypt.CompareHashAndPassword([]byte(*user.Password), []byte(body.Password))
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

		if user.AuthProvider != ProviderCustom && user.AuthProvider != "" {
			response.Respond(c, http.StatusBadRequest, "Federated accounts cannot change their password here.", nil)
			return
		}

		err := bcrypt.CompareHashAndPassword([]byte(*user.Password), []byte(body.CurrentPassword))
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
