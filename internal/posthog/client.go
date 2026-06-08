// Package posthog provides a thin client for querying the shared PostHog
// project used by deployed apps.
package posthog

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

// Client talks to PostHog using a Personal API key.
type Client struct {
	host   string // e.g. https://eu.posthog.com
	apiKey string // Personal API key
	http   *http.Client
}

// New creates a Client. Secrets are read from env vars if the yaml values are empty.
func New(host, personalAPIKey string) *Client {
	if personalAPIKey == "" {
		personalAPIKey = os.Getenv("POSTHOG_PERSONAL_API_KEY")
	}
	if host == "" {
		host = "https://eu.posthog.com"
	}
	return &Client{
		host:   host,
		apiKey: personalAPIKey,
		http:   &http.Client{Timeout: 15 * time.Second},
	}
}

// Configured returns true if the API key needed for query proxying is set.
func (c *Client) Configured() bool {
	return c.apiKey != ""
}

// PageviewRow is one data point from the 7-day daily pageview query.
type PageviewRow struct {
	Day   string `json:"day"`
	Views int64  `json:"views"`
}

// TopPageRow is one entry from the top-pages query.
type TopPageRow struct {
	URL   string `json:"url"`
	Views int64  `json:"views"`
}

type MetricRow struct {
	Name  string `json:"name"`
	Count int64  `json:"count"`
}

type RecentEventRow struct {
	Event string `json:"event"`
	Count int64  `json:"count"`
}

type AnalyticsSummary struct {
	Visitors          int64   `json:"visitors"`
	Sessions          int64   `json:"sessions"`
	Views             int64   `json:"views"`
	BounceRate        float64 `json:"bounce_rate"`
	AvgSessionSeconds int64   `json:"avg_session_seconds"`
	Errors            int64   `json:"errors"`
}

// Analytics holds the aggregated analytics for one project's last 7 days.
type Analytics struct {
	Visitors int64 `json:"visitors"`

	Summary      AnalyticsSummary `json:"summary"`
	Pageviews    []PageviewRow    `json:"pageviews"`
	TopPages     []TopPageRow     `json:"top_pages"`
	Referrers    []MetricRow      `json:"referrers"`
	Devices      []MetricRow      `json:"devices"`
	Countries    []MetricRow      `json:"countries"`
	RecentEvents []RecentEventRow `json:"recent_events"`
}

// QueryAnalytics runs three HogQL queries against the shared PostHog project
// and filters all results to one deployed app's company group.
func (c *Client) QueryAnalytics(projectID, groupKey string) (*Analytics, error) {
	if projectID == "" {
		return nil, fmt.Errorf("posthog shared project id is not configured")
	}
	if groupKey == "" {
		return nil, fmt.Errorf("posthog group key is empty")
	}

	type hogqlQuery struct {
		Kind  string `json:"kind"`
		Query string `json:"query"`
	}
	type queryBody struct {
		Query hogqlQuery `json:"query"`
	}

	doQuery := func(sql string) ([][]any, error) {
		body, _ := json.Marshal(queryBody{Query: hogqlQuery{Kind: "HogQLQuery", Query: sql}})
		req, err := http.NewRequest("POST",
			fmt.Sprintf("%s/api/projects/%s/query", c.host, projectID),
			bytes.NewReader(body),
		)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+c.apiKey)
		req.Header.Set("Content-Type", "application/json")

		resp, err := c.http.Do(req)
		if err != nil {
			return nil, fmt.Errorf("posthog query: %w", err)
		}
		defer resp.Body.Close()

		raw, _ := io.ReadAll(resp.Body)
		if resp.StatusCode >= 300 {
			return nil, fmt.Errorf("posthog query %d: %s", resp.StatusCode, string(raw))
		}

		var result struct {
			Results [][]any `json:"results"`
		}
		if err := json.Unmarshal(raw, &result); err != nil {
			return nil, fmt.Errorf("posthog parse query: %w", err)
		}
		return result.Results, nil
	}

	out := &Analytics{}
	groupFilter := "properties.$groups.company = " + hogqlString(groupKey)

	// 1. Summary metrics (7 days)
	if rows, err := doQuery(`SELECT count(DISTINCT distinct_id) as visitors, countIf(event = '$pageview') as views, count(DISTINCT properties.$session_id) as sessions, countIf(event = '$exception') as errors FROM events WHERE timestamp > now() - INTERVAL 7 DAY AND ` + groupFilter); err != nil {
		return nil, err
	} else if len(rows) > 0 {
		if len(rows[0]) > 0 {
			out.Summary.Visitors = toInt64(rows[0][0])
			out.Visitors = out.Summary.Visitors
		}
		if len(rows[0]) > 1 {
			out.Summary.Views = toInt64(rows[0][1])
		}
		if len(rows[0]) > 2 {
			out.Summary.Sessions = toInt64(rows[0][2])
		}
		if len(rows[0]) > 3 {
			out.Summary.Errors = toInt64(rows[0][3])
		}
	}

	// 2. Daily pageviews (7 days)
	if rows, err := doQuery(`SELECT toDate(timestamp) as day, count() as views FROM events WHERE event = '$pageview' AND timestamp > now() - INTERVAL 7 DAY AND ` + groupFilter + ` GROUP BY day ORDER BY day`); err != nil {
		return nil, err
	} else {
		for _, r := range rows {
			if len(r) >= 2 {
				out.Pageviews = append(out.Pageviews, PageviewRow{Day: fmt.Sprintf("%v", r[0]), Views: toInt64(r[1])})
			}
		}
	}

	// 3. Top 8 pages
	if rows, err := doQuery(`SELECT properties.$current_url as url, count() as views FROM events WHERE event = '$pageview' AND timestamp > now() - INTERVAL 7 DAY AND ` + groupFilter + ` GROUP BY url ORDER BY views DESC LIMIT 8`); err != nil {
		return nil, err
	} else {
		for _, r := range rows {
			if len(r) >= 2 {
				out.TopPages = append(out.TopPages, TopPageRow{URL: fmt.Sprintf("%v", r[0]), Views: toInt64(r[1])})
			}
		}
	}

	// Optional rollups can fail on older PostHog schemas/properties. Keep the
	// core analytics response useful instead of failing the whole dashboard.
	if rows, err := doQuery(`SELECT properties.$referring_domain as referrer, count() as count FROM events WHERE event = '$pageview' AND timestamp > now() - INTERVAL 7 DAY AND ` + groupFilter + ` AND properties.$referring_domain IS NOT NULL AND properties.$referring_domain != '' GROUP BY referrer ORDER BY count DESC LIMIT 8`); err == nil {
		out.Referrers = metricRows(rows)
	}
	if rows, err := doQuery(`SELECT properties.$device_type as device, count() as count FROM events WHERE event = '$pageview' AND timestamp > now() - INTERVAL 7 DAY AND ` + groupFilter + ` GROUP BY device ORDER BY count DESC LIMIT 8`); err == nil {
		out.Devices = metricRows(rows)
	}
	if rows, err := doQuery(`SELECT properties.$geoip_country_name as country, count() as count FROM events WHERE timestamp > now() - INTERVAL 7 DAY AND ` + groupFilter + ` AND properties.$geoip_country_name IS NOT NULL GROUP BY country ORDER BY count DESC LIMIT 8`); err == nil {
		out.Countries = metricRows(rows)
	}
	if rows, err := doQuery(`SELECT event, count() as count FROM events WHERE timestamp > now() - INTERVAL 7 DAY AND ` + groupFilter + ` GROUP BY event ORDER BY count DESC LIMIT 10`); err == nil {
		for _, r := range rows {
			if len(r) >= 2 {
				out.RecentEvents = append(out.RecentEvents, RecentEventRow{Event: fmt.Sprintf("%v", r[0]), Count: toInt64(r[1])})
			}
		}
	}
	if rows, err := doQuery(`SELECT avg(properties.$session_duration) as duration FROM events WHERE timestamp > now() - INTERVAL 7 DAY AND ` + groupFilter + ` AND properties.$session_duration IS NOT NULL`); err == nil && len(rows) > 0 && len(rows[0]) > 0 {
		out.Summary.AvgSessionSeconds = toInt64(rows[0][0])
	}
	if rows, err := doQuery(`SELECT countIf(pageviews = 1) / count() FROM (SELECT properties.$session_id as session_id, countIf(event = '$pageview') as pageviews FROM events WHERE timestamp > now() - INTERVAL 7 DAY AND ` + groupFilter + ` AND properties.$session_id IS NOT NULL GROUP BY session_id)`); err == nil && len(rows) > 0 && len(rows[0]) > 0 {
		out.Summary.BounceRate = toFloat64(rows[0][0])
	}

	return out, nil
}

func hogqlString(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

func toInt64(v any) int64 {
	switch n := v.(type) {
	case float64:
		return int64(n)
	case int64:
		return n
	case int:
		return int64(n)
	case json.Number:
		i, _ := n.Int64()
		return i
	}
	return 0
}

func toFloat64(v any) float64 {
	switch n := v.(type) {
	case float64:
		return n
	case int64:
		return float64(n)
	case int:
		return float64(n)
	case json.Number:
		f, _ := n.Float64()
		return f
	}
	return 0
}

func metricRows(rows [][]any) []MetricRow {
	out := make([]MetricRow, 0, len(rows))
	for _, r := range rows {
		if len(r) >= 2 {
			name := fmt.Sprintf("%v", r[0])
			if name == "<nil>" || name == "" {
				name = "Unknown"
			}
			out = append(out, MetricRow{Name: name, Count: toInt64(r[1])})
		}
	}
	return out
}
