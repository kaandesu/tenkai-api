package posthog

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestQueryAnalyticsFiltersByGroupKey(t *testing.T) {
	var queries []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/projects/shared-project/query" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer personal-key" {
			t.Fatalf("unexpected authorization header: %q", got)
		}

		var body struct {
			Query struct {
				Kind  string `json:"kind"`
				Query string `json:"query"`
			} `json:"query"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		if body.Query.Kind != "HogQLQuery" {
			t.Fatalf("unexpected query kind: %q", body.Query.Kind)
		}
		queries = append(queries, body.Query.Query)

		w.Header().Set("Content-Type", "application/json")
		switch len(queries) {
		case 1:
			_, _ = w.Write([]byte(`{"results":[[7,22,4,1]]}`))
		case 2:
			_, _ = w.Write([]byte(`{"results":[["2026-06-06",12]]}`))
		case 3:
			_, _ = w.Write([]byte(`{"results":[["https://example.com",5]]}`))
		case 4:
			_, _ = w.Write([]byte(`{"results":[["google.com",3]]}`))
		case 5:
			_, _ = w.Write([]byte(`{"results":[["Desktop",9]]}`))
		case 6:
			_, _ = w.Write([]byte(`{"results":[["United States",8]]}`))
		case 7:
			_, _ = w.Write([]byte(`{"results":[["$pageview",22]]}`))
		case 8:
			_, _ = w.Write([]byte(`{"results":[[42]]}`))
		case 9:
			_, _ = w.Write([]byte(`{"results":[[0.25]]}`))
		default:
			t.Fatalf("unexpected query count: %d", len(queries))
		}
	}))
	defer server.Close()

	client := New(server.URL, "personal-key")
	got, err := client.QueryAnalytics("shared-project", "project:42")
	if err != nil {
		t.Fatalf("QueryAnalytics returned error: %v", err)
	}
	if got.Visitors != 7 {
		t.Fatalf("visitors = %d, want 7", got.Visitors)
	}
	if got.Summary.Sessions != 4 || got.Summary.Views != 22 || got.Summary.Errors != 1 {
		t.Fatalf("unexpected summary: %+v", got.Summary)
	}
	if len(got.Pageviews) != 1 || got.Pageviews[0].Views != 12 {
		t.Fatalf("unexpected pageviews: %+v", got.Pageviews)
	}
	if len(got.TopPages) != 1 || got.TopPages[0].Views != 5 {
		t.Fatalf("unexpected top pages: %+v", got.TopPages)
	}
	if len(got.Referrers) != 1 || got.Referrers[0].Name != "google.com" {
		t.Fatalf("unexpected referrers: %+v", got.Referrers)
	}
	if len(queries) != 9 {
		t.Fatalf("queries = %d, want 9", len(queries))
	}
	for _, q := range queries {
		if !strings.Contains(q, "properties.$groups.company = 'project:42'") {
			t.Fatalf("query missing group filter: %s", q)
		}
	}
}

func TestHogQLStringEscapesSingleQuotes(t *testing.T) {
	if got, want := hogqlString("project:'42'"), "'project:''42'''"; got != want {
		t.Fatalf("hogqlString() = %s, want %s", got, want)
	}
}
