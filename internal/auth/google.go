package auth

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"founders-toolkit-api/internal/config"
	"founders-toolkit-api/internal/database"
	"founders-toolkit-api/internal/response"
	"founders-toolkit-api/models"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
)

func googleOAuthConfig() *oauth2.Config {
	return &oauth2.Config{
		ClientID:     os.Getenv("GOOGLE_CLIENT_ID"),
		ClientSecret: os.Getenv("GOOGLE_CLIENT_SECRET"),
		RedirectURL:  os.Getenv("GOOGLE_REDIRECT_URL"),
		Scopes:       []string{"email", "profile"},
		Endpoint:     google.Endpoint,
	}
}

// state = base64(ts + "." + hmac(ts, secret)[:8])  — stateless CSRF protection
func generateState() string {
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	mac := hmac.New(sha256.New, []byte(os.Getenv("HMAC_SECRET")))
	mac.Write([]byte(ts))
	sig := fmt.Sprintf("%x", mac.Sum(nil))[:8]
	return base64.URLEncoding.EncodeToString([]byte(ts + "." + sig))
}

func validateState(state string) bool {
	raw, err := base64.URLEncoding.DecodeString(state)
	if err != nil {
		return false
	}
	parts := strings.SplitN(string(raw), ".", 2)
	if len(parts) != 2 {
		return false
	}
	ts, sig := parts[0], parts[1]
	mac := hmac.New(sha256.New, []byte(os.Getenv("HMAC_SECRET")))
	mac.Write([]byte(ts))
	expected := fmt.Sprintf("%x", mac.Sum(nil))[:8]
	if !hmac.Equal([]byte(sig), []byte(expected)) {
		return false
	}
	unix, err := strconv.ParseInt(ts, 10, 64)
	if err != nil {
		return false
	}
	return time.Since(time.Unix(unix, 0)) < 10*time.Minute
}

func GoogleRedirect(authCfg *config.AuthConfig, appCfg *config.AppConfig) gin.HandlerFunc {
	return func(c *gin.Context) {
		cfg := googleOAuthConfig()
		url := cfg.AuthCodeURL(generateState(), oauth2.AccessTypeOnline)
		response.Respond(c, http.StatusOK, "Google OAuth URL", gin.H{"url": url})
	}
}

type googleUserInfo struct {
	Email         string `json:"email"`
	VerifiedEmail bool   `json:"verified_email"`
	Name          string `json:"name"`
}

func frontendCallbackURL(authCfg *config.AuthConfig) string {
	if os.Getenv("APP_ENV") == "development" {
		return "http://localhost:3000/auth/callback"
	}
	return authCfg.FrontendCallbackURL
}

func GoogleCallback(db *database.Service, appCfg *config.AppConfig, authCfg *config.AuthConfig) gin.HandlerFunc {
	return func(c *gin.Context) {
		callbackURL := frontendCallbackURL(authCfg)
		state := c.Query("state")
		if !validateState(state) {
			c.Redirect(http.StatusTemporaryRedirect, callbackURL+"?error=invalid_state")
			return
		}

		code := c.Query("code")
		if code == "" {
			c.Redirect(http.StatusTemporaryRedirect, callbackURL+"?error=missing_code")
			return
		}

		cfg := googleOAuthConfig()
		token, err := cfg.Exchange(context.Background(), code)
		if err != nil {
			c.Redirect(http.StatusTemporaryRedirect, callbackURL+"?error=token_exchange_failed")
			return
		}

		userInfo, err := fetchGoogleUserInfo(token.AccessToken)
		if err != nil || !userInfo.VerifiedEmail {
			c.Redirect(http.StatusTemporaryRedirect, callbackURL+"?error=unverified_email")
			return
		}

		user, err := findOrCreateGoogleUser(db, appCfg, userInfo.Email)
		if err != nil {
			c.Redirect(http.StatusTemporaryRedirect, callbackURL+"?error=user_error")
			return
		}

		accessExpiry := time.Duration(appCfg.Auth.AccessTokenExpiryMinutes) * time.Minute
		refreshExpiry := time.Duration(appCfg.Auth.RefreshTokenExpiryDays) * 24 * time.Hour

		accessToken, err := GenerateAccessTokenString(*user, accessExpiry)
		if err != nil {
			c.Redirect(http.StatusTemporaryRedirect, callbackURL+"?error=token_failed")
			return
		}
		refreshToken, err := GenerateRefreshTokenString(*user, refreshExpiry)
		if err != nil {
			c.Redirect(http.StatusTemporaryRedirect, callbackURL+"?error=token_failed")
			return
		}

		dest := fmt.Sprintf("%s?access_token=%s&refresh_token=%s&role=%s&expires_in=%d",
			callbackURL,
			accessToken,
			refreshToken,
			user.Role,
			appCfg.Auth.AccessTokenExpiryMinutes*60,
		)
		c.Redirect(http.StatusTemporaryRedirect, dest)
	}
}

func fetchGoogleUserInfo(accessToken string) (*googleUserInfo, error) {
	req, _ := http.NewRequest("GET", "https://www.googleapis.com/oauth2/v2/userinfo", nil)
	req.Header.Set("Authorization", "Bearer "+accessToken)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	var info googleUserInfo
	if err := json.Unmarshal(body, &info); err != nil {
		return nil, err
	}
	return &info, nil
}

func findOrCreateGoogleUser(db *database.Service, appCfg *config.AppConfig, email string) (*models.User, error) {
	user, err := db.FindUserByEmail(email)
	if err != nil {
		return nil, err
	}
	if user.ID != 0 {
		return &user, nil
	}

	startingCredits := int64(appCfg.User.StartingCredits)
	if raw, err := db.GetConfig("starting_credits"); err == nil {
		if parsed, err := strconv.ParseInt(raw, 10, 64); err == nil {
			startingCredits = parsed
		}
	}

	newUser := &models.User{
		Email:         email,
		Password:      nil,
		AuthProvider:  ProviderGoogle,
		Credits:       startingCredits,
		RunBackground: true,
	}
	if err := db.CreateUser(newUser); err != nil {
		return nil, err
	}
	return newUser, nil
}
