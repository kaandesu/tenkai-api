package video

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"sort"
	"time"
)

type pexelsVideoFile struct {
	Quality string `json:"quality"`
	Width   int    `json:"width"`
	Height  int    `json:"height"`
	Link    string `json:"link"`
}

type pexelsVideo struct {
	Width      int               `json:"width"`
	Height     int               `json:"height"`
	Duration   int               `json:"duration"`
	VideoFiles []pexelsVideoFile `json:"video_files"`
}

type pexelsVideoResponse struct {
	Videos []pexelsVideo `json:"videos"`
}

// SearchPortraitVideo returns the download link of the best portrait (9:16-ish)
// video clip matching the query. It prefers a 1080-wide HD file and falls back
// to the highest-resolution portrait file available.
func SearchPortraitVideo(query string) (string, error) {
	apiKey := os.Getenv("PEXELS_API_KEY")
	if apiKey == "" {
		return "", fmt.Errorf("PEXELS_API_KEY not set")
	}

	endpoint := "https://api.pexels.com/videos/search?per_page=5&orientation=portrait&size=medium&query=" + url.QueryEscape(query)
	req, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return "", fmt.Errorf("build pexels video request: %w", err)
	}
	req.Header.Set("Authorization", apiKey)

	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("pexels video request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("pexels video search returned status %d", resp.StatusCode)
	}

	var result pexelsVideoResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", fmt.Errorf("decode pexels video response: %w", err)
	}

	for _, v := range result.Videos {
		if link := pickPortraitFile(v.VideoFiles); link != "" {
			return link, nil
		}
	}
	return "", fmt.Errorf("pexels returned no portrait videos for query %q", query)
}

// pickPortraitFile chooses the best portrait file: portrait orientation,
// height capped at 1920 to avoid huge downloads, largest first.
func pickPortraitFile(files []pexelsVideoFile) string {
	portrait := make([]pexelsVideoFile, 0, len(files))
	for _, f := range files {
		if f.Height > f.Width && f.Link != "" {
			portrait = append(portrait, f)
		}
	}
	if len(portrait) == 0 {
		return ""
	}

	sort.Slice(portrait, func(i, j int) bool {
		return portrait[i].Height > portrait[j].Height
	})

	// Prefer the first file at or below 1920 height; otherwise take the smallest.
	for _, f := range portrait {
		if f.Height <= 1920 {
			return f.Link
		}
	}
	return portrait[len(portrait)-1].Link
}
