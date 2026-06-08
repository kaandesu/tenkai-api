package auth

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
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

	"gorm.io/gorm"

	"github.com/gin-gonic/gin"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
)

// googleEnabled checks at request time whether Google auth is enabled (DB override > YAML default).
func googleEnabled(db *database.Service, authCfg *config.AuthConfig) bool {
	return ProviderEnabled(db, ProviderGoogle, authCfg.Providers.Google.Enabled)
}

const (
	ModeLogin  = "login"
	ModeSignup = "signup"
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

// state = base64(ts + ":" + mode + ":" + hmac(ts+":"+mode, secret)[:8])
func generateState(mode string) string {
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	payload := ts + ":" + mode
	mac := hmac.New(sha256.New, []byte(os.Getenv("HMAC_SECRET")))
	mac.Write([]byte(payload))
	sig := fmt.Sprintf("%x", mac.Sum(nil))[:8]
	return base64.URLEncoding.EncodeToString([]byte(payload + ":" + sig))
}

// returns (mode, ok)
func validateState(state string) (string, bool) {
	raw, err := base64.URLEncoding.DecodeString(state)
	if err != nil {
		return "", false
	}
	parts := strings.SplitN(string(raw), ":", 3)
	if len(parts) != 3 {
		return "", false
	}
	ts, mode, sig := parts[0], parts[1], parts[2]
	payload := ts + ":" + mode
	mac := hmac.New(sha256.New, []byte(os.Getenv("HMAC_SECRET")))
	mac.Write([]byte(payload))
	expected := fmt.Sprintf("%x", mac.Sum(nil))[:8]
	if !hmac.Equal([]byte(sig), []byte(expected)) {
		return "", false
	}
	unix, err := strconv.ParseInt(ts, 10, 64)
	if err != nil {
		return "", false
	}
	if time.Since(time.Unix(unix, 0)) > 10*time.Minute {
		return "", false
	}
	return mode, true
}

// GoogleRedirect accepts ?mode=login (default) or ?mode=signup
func GoogleRedirect(db *database.Service, authCfg *config.AuthConfig, appCfg *config.AppConfig) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !googleEnabled(db, authCfg) {
			response.Respond(c, http.StatusNotFound, "Google auth is not enabled", nil)
			return
		}
		mode := c.DefaultQuery("mode", ModeLogin)
		if mode != ModeLogin && mode != ModeSignup {
			response.Respond(c, http.StatusBadRequest, "mode must be 'login' or 'signup'", nil)
			return
		}
		cfg := googleOAuthConfig()
		url := cfg.AuthCodeURL(generateState(mode), oauth2.AccessTypeOnline)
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
		return "http://localhost:3000/auth/google/callback"
	}
	return authCfg.FrontendCallbackURL
}

func GoogleCallback(db *database.Service, appCfg *config.AppConfig, authCfg *config.AuthConfig) gin.HandlerFunc {
	return func(c *gin.Context) {
		callbackURL := frontendCallbackURL(authCfg)

		mode, ok := validateState(c.Query("state"))
		if !ok {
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

		user, err := resolveGoogleUser(db, appCfg, userInfo.Email, mode)
		if err == errNoAccount {
			c.Redirect(http.StatusTemporaryRedirect, callbackURL+"?error=no_account")
			return
		}
		if err == errAccountExists {
			c.Redirect(http.StatusTemporaryRedirect, callbackURL+"?error=account_exists")
			return
		}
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

		dest := fmt.Sprintf("%s?access_token=%s&refresh_token=%s&role=%s&expires_in=%d&mode=%s&email=%s",
			callbackURL,
			accessToken,
			refreshToken,
			user.Role,
			appCfg.Auth.AccessTokenExpiryMinutes*60,
			mode,
			user.Email,
		)
		c.Redirect(http.StatusTemporaryRedirect, dest)
	}
}

var (
	errNoAccount     = fmt.Errorf("no account found — please sign up first")
	errAccountExists = fmt.Errorf("an account with this email already exists — please log in")
)

// login: user must already exist
// signup: user must NOT already exist — creates a new google account
func resolveGoogleUser(db *database.Service, appCfg *config.AppConfig, email, mode string) (*models.User, error) {
	existing, err := db.FindUserByEmail(email)
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}

	if mode == ModeLogin {
		if existing.ID == 0 {
			return nil, errNoAccount
		}
		return &existing, nil
	}

	// signup
	if existing.ID != 0 {
		return nil, errAccountExists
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
	if startingCredits > 0 {
		_ = db.RecordLedger(newUser.ID, startingCredits, startingCredits, "signup", "starting_credits")
	}
	return newUser, nil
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
