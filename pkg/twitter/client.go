// Package twitter provides a minimal client for the X (Twitter) API v2.
// It implements OAuth 1.0a signing from scratch using only the standard library.
package twitter

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
)

const tweetEndpoint = "https://api.x.com/2/tweets"

// TweetRequest is the body sent to POST /2/tweets.
// MediaIDs is reserved for future image attachment support.
type TweetRequest struct {
	Text     string   `json:"text"`
	MediaIDs []string `json:"-"` // not yet wired up — image support coming later
}

// TweetResponse is the relevant portion of the API response.
type TweetResponse struct {
	Data struct {
		ID   string `json:"id"`
		Text string `json:"text"`
	} `json:"data"`
}

// PostTweet publishes a tweet and returns the created tweet ID.
// Credentials are read from environment variables at call time:
//
//	TWITTER_API_KEY            — OAuth consumer key
//	TWITTER_API_SECRET         — OAuth consumer secret
//	TWITTER_ACCESS_TOKEN       — OAuth access token
//	TWITTER_ACCESS_TOKEN_SECRET — OAuth access token secret
func PostTweet(text string) (string, error) {
	apiKey := os.Getenv("TWITTER_API_KEY")
	apiSecret := os.Getenv("TWITTER_API_SECRET")
	accessToken := os.Getenv("TWITTER_ACCESS_TOKEN")
	accessSecret := os.Getenv("TWITTER_ACCESS_TOKEN_SECRET")

	if apiKey == "" || apiSecret == "" || accessToken == "" || accessSecret == "" {
		return "", fmt.Errorf("twitter: missing one or more required env vars (TWITTER_API_KEY, TWITTER_API_SECRET, TWITTER_ACCESS_TOKEN, TWITTER_ACCESS_TOKEN_SECRET)")
	}

	body, err := json.Marshal(TweetRequest{Text: text})
	if err != nil {
		return "", fmt.Errorf("twitter: marshal request: %w", err)
	}

	authHeader := buildOAuthHeader("POST", tweetEndpoint, apiKey, apiSecret, accessToken, accessSecret)

	req, err := http.NewRequest(http.MethodPost, tweetEndpoint, bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("twitter: build request: %w", err)
	}
	req.Header.Set("Authorization", authHeader)
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("twitter: http request failed: %w", err)
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(resp.Body)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("twitter: API returned %d: %s", resp.StatusCode, string(respBody))
	}

	var result TweetResponse
	if err := json.Unmarshal(respBody, &result); err != nil {
		return "", fmt.Errorf("twitter: decode response: %w", err)
	}
	if result.Data.ID == "" {
		return "", fmt.Errorf("twitter: API returned empty tweet ID, body: %s", string(respBody))
	}

	return result.Data.ID, nil
}

// buildOAuthHeader constructs the OAuth 1.0a Authorization header for a POST request.
// The implementation follows RFC 5849 / Twitter's OAuth 1.0a spec.
func buildOAuthHeader(method, rawURL, consumerKey, consumerSecret, token, tokenSecret string) string {
	timestamp := strconv.FormatInt(time.Now().Unix(), 10)
	nonce := randomNonce()

	oauthParams := map[string]string{
		"oauth_consumer_key":     consumerKey,
		"oauth_nonce":            nonce,
		"oauth_signature_method": "HMAC-SHA1",
		"oauth_timestamp":        timestamp,
		"oauth_token":            token,
		"oauth_version":          "1.0",
	}

	// Build the parameter string (all oauth params, percent-encoded, sorted by key)
	paramString := buildParamString(oauthParams)

	// Build the signature base string
	baseString := method + "&" + percentEncode(rawURL) + "&" + percentEncode(paramString)

	// Build the signing key
	signingKey := percentEncode(consumerSecret) + "&" + percentEncode(tokenSecret)

	// Compute HMAC-SHA1
	sig := hmacSHA1(signingKey, baseString)
	oauthParams["oauth_signature"] = sig

	// Build the Authorization header value
	parts := make([]string, 0, len(oauthParams))
	for k, v := range oauthParams {
		parts = append(parts, percentEncode(k)+"=\""+percentEncode(v)+"\"")
	}
	sort.Strings(parts)
	return "OAuth " + strings.Join(parts, ", ")
}

func buildParamString(params map[string]string) string {
	keys := make([]string, 0, len(params))
	for k := range params {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	pairs := make([]string, 0, len(keys))
	for _, k := range keys {
		pairs = append(pairs, percentEncode(k)+"="+percentEncode(params[k]))
	}
	return strings.Join(pairs, "&")
}

// percentEncode implements RFC 3986 percent encoding as required by OAuth 1.0a.
// Go's url.QueryEscape encodes spaces as '+' which is wrong for OAuth — this encodes them as '%20'.
func percentEncode(s string) string {
	var b strings.Builder
	for _, r := range s {
		if isUnreserved(r) {
			b.WriteRune(r)
		} else {
			for _, byt := range []byte(string(r)) {
				fmt.Fprintf(&b, "%%%02X", byt)
			}
		}
	}
	return b.String()
}

// isUnreserved returns true for RFC 3986 unreserved characters (never percent-encoded in OAuth).
func isUnreserved(r rune) bool {
	return (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') ||
		(r >= '0' && r <= '9') || r == '-' || r == '_' || r == '.' || r == '~'
}

func hmacSHA1(key, data string) string {
	mac := hmac.New(sha1.New, []byte(key))
	mac.Write([]byte(data))
	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

func randomNonce() string {
	const charset = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	b := make([]byte, 32)
	for i := range b {
		b[i] = charset[rand.Intn(len(charset))]
	}
	return string(b)
}
