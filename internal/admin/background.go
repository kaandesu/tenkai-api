package admin

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	openai "github.com/openai/openai-go/v2"
	"github.com/openai/openai-go/v2/option"
	"github.com/openai/openai-go/v2/responses"

	"founders-toolkit-api/internal/response"

	"github.com/gin-gonic/gin"
)

// UserBackground researches a person by email using OpenAI web search.
// POST /admin/users/background  { "email": "..." }
func UserBackground() gin.HandlerFunc {
	return func(c *gin.Context) {
		var body struct {
			Email string `json:"email" binding:"required,email"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			response.Respond(c, http.StatusBadRequest, err.Error(), nil)
			return
		}

		log.Printf("[admin] user background lookup for email=%s", body.Email)

		ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Minute)
		defer cancel()

		result, sources, err := researchByEmail(ctx, body.Email)
		if err != nil {
			log.Printf("[admin] background research failed: %v", err)
			response.Respond(c, http.StatusInternalServerError, "Research failed: "+err.Error(), nil)
			return
		}

		response.Respond(c, http.StatusOK, "Background research complete", gin.H{
			"email":   body.Email,
			"report":  result,
			"sources": sources,
		})
	}
}

func researchByEmail(ctx context.Context, email string) (report string, sources []string, err error) {
	client := openai.NewClient(option.WithAPIKey(os.Getenv("OPENAI_API_KEY")))

	parts := strings.SplitN(email, "@", 2)
	username := parts[0]
	domain := ""
	if len(parts) == 2 {
		domain = parts[1]
	}

	log.Printf("[background] starting research for email=%s", email)
	start := time.Now()

	initialJobs := buildInitialBackgroundSearchJobs(email, username, domain)
	outcomes, sources, err := runBackgroundSearches(ctx, client, initialJobs)
	if err != nil {
		return "", nil, err
	}

	leads, err := deriveBackgroundLeads(ctx, client, email, username, domain, outcomes)
	if err != nil {
		log.Printf("[background] lead extraction failed: %v", err)
	}

	summary, err := summarizeBackgroundFindings(ctx, client, email, username, domain, outcomes, leads)
	if err != nil {
		log.Printf("[background] summary generation failed: %v", err)
	}

	followUpJobs := buildFollowUpBackgroundSearchJobs(email, username, domain, leads)
	if len(followUpJobs) > 0 {
		followUpOutcomes, followUpSources, followUpErr := runBackgroundSearches(ctx, client, followUpJobs)
		if followUpErr != nil {
			log.Printf("[background] follow-up searches failed: %v", followUpErr)
		} else {
			outcomes = append(outcomes, followUpOutcomes...)
			sources = mergeUniqueStrings(sources, followUpSources)
		}
	}

	log.Printf("[background] done: %d searches, total=%s", len(outcomes), time.Since(start).Round(time.Millisecond))

	return formatBackgroundReport(email, username, domain, summary, outcomes, leads), sources, nil
}

type backgroundSearchJob struct {
	Platform  string
	Domain    string
	Query     string
	MatchType string
}

type backgroundSearchOutcome struct {
	Job      backgroundSearchJob
	Response backgroundSearchResponse
}

type backgroundSearchResponse struct {
	Query          string                     `json:"query"`
	Status         string                     `json:"status"`
	EvidenceSource string                     `json:"evidence_source"`
	Results        []backgroundSearchEvidence `json:"results"`
	Notes          string                     `json:"notes"`
}

type backgroundSearchEvidence struct {
	Title          string `json:"title"`
	URL            string `json:"url"`
	Snippet        string `json:"snippet"`
	EvidenceSource string `json:"evidence_source"`
}

type backgroundSearchLeads struct {
	Names         []string `json:"names"`
	Handles       []string `json:"handles"`
	Organizations []string `json:"organizations"`
	Keywords      []string `json:"keywords"`
}

func buildInitialBackgroundSearchJobs(email, username, domain string) []backgroundSearchJob {
	root := organizationHintFromDomain(domain)
	jobs := make([]backgroundSearchJob, 0, 12)
	seen := map[string]struct{}{}

	add := func(platform, query, matchType string) {
		if strings.TrimSpace(query) == "" {
			return
		}
		if _, exists := seen[query]; exists {
			return
		}
		seen[query] = struct{}{}
		jobs = append(jobs, backgroundSearchJob{
			Platform:  platform,
			Query:     query,
			MatchType: matchType,
		})
	}

	add("Exact Email", fmt.Sprintf(`"%s"`, email), "exact_email")
	add("Exact Email", fmt.Sprintf(`"%s" (profile OR bio OR contact OR github OR linkedin)`, email), "exact_email")

	if username != "" {
		add("Username Discovery", fmt.Sprintf(`"%s"`, username), "username_discovery")
		add("Username Discovery", fmt.Sprintf(`"%s" (profile OR bio OR contact)`, username), "username_discovery")
		add("Developer Presence", fmt.Sprintf(`"%s" (github OR gitlab OR stack overflow OR dev.to OR medium)`, username), "username_discovery")
		add("Social Presence", fmt.Sprintf(`"%s" (linkedin OR twitter OR x.com OR reddit)`, username), "username_discovery")
	}

	if domain != "" {
		add("Username + Domain", fmt.Sprintf(`"%s" "%s"`, username, domain), "domain_context")
		if root != "" && root != domain {
			add("Username + Domain", fmt.Sprintf(`"%s" "%s"`, username, root), "domain_context")
		}
		if !isCommodityEmailDomain(domain) {
			add("Company Domain", fmt.Sprintf(`site:"%s" "%s"`, domain, username), "domain_context")
			add("Company Domain", fmt.Sprintf(`site:"%s" "%s"`, domain, email), "domain_context")
		}
	}

	return jobs
}

func buildFollowUpBackgroundSearchJobs(email, username, domain string, leads backgroundSearchLeads) []backgroundSearchJob {
	root := organizationHintFromDomain(domain)
	jobs := make([]backgroundSearchJob, 0, 16)
	seen := map[string]struct{}{}

	add := func(platform, query, matchType string) {
		if strings.TrimSpace(query) == "" {
			return
		}
		if _, exists := seen[query]; exists {
			return
		}
		seen[query] = struct{}{}
		jobs = append(jobs, backgroundSearchJob{
			Platform:  platform,
			Query:     query,
			MatchType: matchType,
		})
	}

	for _, name := range limitAndCleanStrings(leads.Names, 3) {
		add("Name Search", fmt.Sprintf(`"%s"`, name), "name_followup")
		add("Name Search", fmt.Sprintf(`"%s" linkedin`, name), "name_followup")
		add("Name Search", fmt.Sprintf(`"%s" github`, name), "name_followup")
		if username != "" {
			add("Name Search", fmt.Sprintf(`"%s" "%s"`, name, username), "name_followup")
		}
		if root != "" {
			add("Name Search", fmt.Sprintf(`"%s" "%s"`, name, root), "name_followup")
		}
	}

	for _, handle := range limitAndCleanStrings(leads.Handles, 4) {
		if strings.EqualFold(handle, username) {
			continue
		}
		add("Handle Search", fmt.Sprintf(`"%s" github`, handle), "handle_followup")
		add("Handle Search", fmt.Sprintf(`"%s" linkedin`, handle), "handle_followup")
		add("Handle Search", fmt.Sprintf(`"%s" reddit`, handle), "handle_followup")
	}

	names := limitAndCleanStrings(leads.Names, 2)
	for _, org := range limitAndCleanStrings(leads.Organizations, 2) {
		for _, name := range names {
			add("Name + Org", fmt.Sprintf(`"%s" "%s"`, name, org), "org_followup")
		}
		if username != "" {
			add("Org + Username", fmt.Sprintf(`"%s" "%s"`, org, username), "org_followup")
		}
	}

	for _, keyword := range limitAndCleanStrings(leads.Keywords, 3) {
		if username != "" {
			add("Keyword Search", fmt.Sprintf(`"%s" "%s"`, username, keyword), "keyword_followup")
		}
	}

	if len(jobs) > 12 {
		return jobs[:12]
	}
	return jobs
}

func runBackgroundSearches(ctx context.Context, client openai.Client, jobs []backgroundSearchJob) ([]backgroundSearchOutcome, []string, error) {
	const maxConcurrentSearches = 4

	outcomes := make([]backgroundSearchOutcome, 0, len(jobs))
	seenSources := map[string]struct{}{}

	var (
		wg         sync.WaitGroup
		mu         sync.Mutex
		firstErr   error
		successful int
	)

	sem := make(chan struct{}, maxConcurrentSearches)

	for _, job := range jobs {
		wg.Add(1)

		go func(job backgroundSearchJob) {
			defer wg.Done()

			select {
			case sem <- struct{}{}:
			case <-ctx.Done():
				return
			}
			defer func() { <-sem }()

			log.Printf("[background] searching platform=%s match=%s query=%q", job.Platform, job.MatchType, job.Query)

			response, querySources, err := runSingleBackgroundSearch(ctx, client, job)

			mu.Lock()
			defer mu.Unlock()

			if err != nil {
				log.Printf("[background] search failed for %q: %v", job.Query, err)
				if firstErr == nil {
					firstErr = err
				}
				return
			}

			successful++
			outcomes = append(outcomes, backgroundSearchOutcome{
				Job:      job,
				Response: response,
			})

			for _, source := range querySources {
				if _, exists := seenSources[source]; exists {
					continue
				}
				seenSources[source] = struct{}{}
			}
		}(job)
	}

	wg.Wait()

	if successful == 0 {
		if firstErr != nil {
			return nil, nil, firstErr
		}
		return nil, nil, fmt.Errorf("no background searches completed")
	}

	slices.SortFunc(outcomes, func(a, b backgroundSearchOutcome) int {
		return strings.Compare(a.Job.Query, b.Job.Query)
	})

	sources := make([]string, 0, len(seenSources))
	for source := range seenSources {
		sources = append(sources, source)
	}
	slices.Sort(sources)

	return outcomes, sources, nil
}

func runSingleBackgroundSearch(ctx context.Context, client openai.Client, job backgroundSearchJob) (backgroundSearchResponse, []string, error) {
	tool := responses.ToolUnionParam{
		OfWebSearch: &responses.WebSearchToolParam{
			Type:              responses.WebSearchToolTypeWebSearch,
			SearchContextSize: responses.WebSearchToolSearchContextSizeHigh,
		},
	}

	resp, err := client.Responses.New(ctx, responses.ResponseNewParams{
		Model:             "gpt-4o-mini",
		MaxToolCalls:      openai.Int(2),
		Temperature:       openai.Float(0),
		ParallelToolCalls: openai.Bool(false),
		ToolChoice: responses.ResponseNewParamsToolChoiceUnion{
			OfToolChoiceMode: openai.Opt(responses.ToolChoiceOptionsRequired),
		},
		Tools: []responses.ToolUnionParam{tool},
		Text: responses.ResponseTextConfigParam{
			Verbosity: responses.ResponseTextConfigVerbosityMedium,
			Format: responses.ResponseFormatTextConfigParamOfJSONSchema("background_search_results", map[string]any{
				"type":                 "object",
				"additionalProperties": false,
				"required":             []string{"query", "status", "evidence_source", "results", "notes"},
				"properties": map[string]any{
					"query": map[string]any{
						"type": "string",
					},
					"status": map[string]any{
						"type": "string",
						"enum": []string{"found", "not_found"},
					},
					"evidence_source": map[string]any{
						"type": "string",
						"enum": []string{"page_content", "search_result_metadata", "mixed", "none"},
					},
					"notes": map[string]any{
						"type": "string",
					},
					"results": map[string]any{
						"type": "array",
						"items": map[string]any{
							"type":                 "object",
							"additionalProperties": false,
							"required":             []string{"title", "url", "snippet", "evidence_source"},
							"properties": map[string]any{
								"title": map[string]any{
									"type": "string",
								},
								"url": map[string]any{
									"type": "string",
								},
								"snippet": map[string]any{
									"type": "string",
								},
								"evidence_source": map[string]any{
									"type": "string",
									"enum": []string{"page_content", "search_result_metadata"},
								},
							},
						},
					},
				},
			}),
		},
		Input: responses.ResponseNewParamsInputUnion{
			OfString: openai.String(buildExactSearchPrompt(job)),
		},
	})
	if err != nil {
		return backgroundSearchResponse{}, nil, err
	}

	var parsed backgroundSearchResponse
	if err := json.Unmarshal([]byte(resp.OutputText()), &parsed); err != nil {
		return backgroundSearchResponse{}, nil, fmt.Errorf("decode background search response for %q: %w", job.Query, err)
	}

	if parsed.Query == "" {
		parsed.Query = job.Query
	}

	sources := collectBackgroundSearchSources(resp, parsed)
	return parsed, sources, nil
}

func buildExactSearchPrompt(job backgroundSearchJob) string {
	return fmt.Sprintf(`Use web search to execute this exact query string exactly as written:
%s

Search label: %s
Match type: %s

Rules:
- Use the web search tool.
- Do not broaden, paraphrase, or replace the query with a looser search.
- Use search result metadata if the page itself cannot be opened.
- Return only results that could plausibly help identify the person behind this query.
- If nothing relevant appears, return status "not_found" with an empty results array.
- Prefer profile pages, posts, bios, repositories, portfolio pages, and discussion pages over generic directory junk.`, job.Query, job.Platform, job.MatchType)
}

func formatBackgroundReport(email, username, domain, summary string, outcomes []backgroundSearchOutcome, leads backgroundSearchLeads) string {
	var report strings.Builder
	fmt.Fprintf(&report, "Email: %s\nUsername: %s\nDomain: %s\n\n", email, username, domain)

	report.WriteString("What we know\n")
	if strings.TrimSpace(summary) == "" {
		report.WriteString("No reliable summary yet.\n\n")
	} else {
		report.WriteString(strings.TrimSpace(summary))
		report.WriteString("\n\n")
	}

	exactHits := filterOutcomes(outcomes, func(outcome backgroundSearchOutcome) bool {
		return outcome.Job.MatchType == "exact_email" && len(outcome.Response.Results) > 0
	})
	leadHits := filterOutcomes(outcomes, func(outcome backgroundSearchOutcome) bool {
		return outcome.Job.MatchType != "exact_email" && len(outcome.Response.Results) > 0
	})

	report.WriteString("Exact email matches\n")
	if len(exactHits) == 0 {
		report.WriteString("None found.\n\n")
	} else {
		writeOutcomeGroup(&report, exactHits)
		report.WriteString("\n")
	}

	report.WriteString("Broader public-web leads\n")
	if len(leadHits) == 0 {
		report.WriteString("None found.\n\n")
	} else {
		writeOutcomeGroup(&report, leadHits)
		report.WriteString("\n")
	}

	report.WriteString("Candidate clues extracted from evidence\n")
	fmt.Fprintf(&report, "Names: %s\n", joinOrNone(leads.Names))
	fmt.Fprintf(&report, "Handles: %s\n", joinOrNone(leads.Handles))
	fmt.Fprintf(&report, "Organizations: %s\n", joinOrNone(leads.Organizations))
	fmt.Fprintf(&report, "Keywords: %s\n", joinOrNone(leads.Keywords))

	return strings.TrimSpace(report.String())
}

func summarizeBackgroundFindings(ctx context.Context, client openai.Client, email, username, domain string, outcomes []backgroundSearchOutcome, leads backgroundSearchLeads) (string, error) {
	evidencePayload, err := json.Marshal(buildLeadEvidencePayload(outcomes))
	if err != nil {
		return "", fmt.Errorf("marshal summary evidence: %w", err)
	}

	resp, err := client.Responses.New(ctx, responses.ResponseNewParams{
		Model:       "gpt-4o-mini",
		Temperature: openai.Float(0),
		Text: responses.ResponseTextConfigParam{
			Verbosity: responses.ResponseTextConfigVerbosityMedium,
		},
		Input: responses.ResponseNewParamsInputUnion{
			OfString: openai.String(fmt.Sprintf(`Summarize what we know about the person behind this email from public web evidence.

Email: %s
Username: %s
Domain: %s
Candidate names: %s
Candidate handles: %s
Candidate organizations: %s
Candidate keywords: %s

Rules:
- Write 3 to 6 short lines max.
- Only include things supported by the evidence.
- Separate confirmed facts from weaker leads.
- If identity is still uncertain, say so explicitly.
- Do not mention that you are an AI or talk about the search process.

Evidence JSON:
%s`, email, username, domain, joinOrNone(leads.Names), joinOrNone(leads.Handles), joinOrNone(leads.Organizations), joinOrNone(leads.Keywords), string(evidencePayload))),
		},
	})
	if err != nil {
		return "", err
	}

	return strings.TrimSpace(resp.OutputText()), nil
}

func deriveBackgroundLeads(ctx context.Context, client openai.Client, email, username, domain string, outcomes []backgroundSearchOutcome) (backgroundSearchLeads, error) {
	evidencePayload, err := json.Marshal(buildLeadEvidencePayload(outcomes))
	if err != nil {
		return backgroundSearchLeads{}, fmt.Errorf("marshal lead evidence: %w", err)
	}

	resp, err := client.Responses.New(ctx, responses.ResponseNewParams{
		Model:       "gpt-4o-mini",
		Temperature: openai.Float(0),
		Text: responses.ResponseTextConfigParam{
			Verbosity: responses.ResponseTextConfigVerbosityMedium,
			Format: responses.ResponseFormatTextConfigParamOfJSONSchema("background_search_leads", map[string]any{
				"type":                 "object",
				"additionalProperties": false,
				"required":             []string{"names", "handles", "organizations", "keywords"},
				"properties": map[string]any{
					"names": map[string]any{
						"type":  "array",
						"items": map[string]any{"type": "string"},
					},
					"handles": map[string]any{
						"type":  "array",
						"items": map[string]any{"type": "string"},
					},
					"organizations": map[string]any{
						"type":  "array",
						"items": map[string]any{"type": "string"},
					},
					"keywords": map[string]any{
						"type":  "array",
						"items": map[string]any{"type": "string"},
					},
				},
			}),
		},
		Input: responses.ResponseNewParamsInputUnion{
			OfString: openai.String(fmt.Sprintf(`You are extracting search leads from public web-search evidence about a person behind an email.

Email: %s
Username: %s
Domain: %s

Rules:
- Only include names, handles, organizations, or keywords explicitly present in the evidence.
- Do not invent identities.
- Prefer high-signal clues that would help with follow-up searching.
- Keep each array short and useful.

Evidence JSON:
%s`, email, username, domain, string(evidencePayload))),
		},
	})
	if err != nil {
		return backgroundSearchLeads{}, err
	}

	var leads backgroundSearchLeads
	if err := json.Unmarshal([]byte(resp.OutputText()), &leads); err != nil {
		return backgroundSearchLeads{}, fmt.Errorf("decode lead extraction response: %w", err)
	}

	leads.Names = limitAndCleanStrings(leads.Names, 4)
	leads.Handles = limitAndCleanStrings(leads.Handles, 6)
	leads.Organizations = limitAndCleanStrings(leads.Organizations, 4)
	leads.Keywords = limitAndCleanStrings(leads.Keywords, 6)

	return leads, nil
}

func buildLeadEvidencePayload(outcomes []backgroundSearchOutcome) []map[string]any {
	payload := make([]map[string]any, 0, len(outcomes))
	for _, outcome := range outcomes {
		if len(outcome.Response.Results) == 0 {
			continue
		}

		results := make([]map[string]string, 0, minInt(len(outcome.Response.Results), 3))
		for _, result := range outcome.Response.Results {
			results = append(results, map[string]string{
				"title":   result.Title,
				"url":     result.URL,
				"snippet": result.Snippet,
			})
			if len(results) == 3 {
				break
			}
		}

		payload = append(payload, map[string]any{
			"label":   outcome.Job.Platform,
			"query":   outcome.Job.Query,
			"status":  outcome.Response.Status,
			"results": results,
		})
	}
	return payload
}

func writeOutcomeGroup(report *strings.Builder, outcomes []backgroundSearchOutcome) {
	for _, outcome := range outcomes {
		fmt.Fprintf(report, "%s\n", outcome.Job.Platform)
		fmt.Fprintf(report, "Query used: %s\n", outcome.Job.Query)
		fmt.Fprintf(report, "Evidence source: %s\n", humanizeEvidenceSource(outcome.Response.EvidenceSource))
		for _, result := range outcome.Response.Results {
			fmt.Fprintf(report, "- %s\n", strings.TrimSpace(result.Title))
			fmt.Fprintf(report, "  %s\n", strings.TrimSpace(result.URL))
			if snippet := strings.TrimSpace(result.Snippet); snippet != "" {
				fmt.Fprintf(report, "  %s\n", snippet)
			}
		}
	}
}

func filterOutcomes(outcomes []backgroundSearchOutcome, keep func(backgroundSearchOutcome) bool) []backgroundSearchOutcome {
	filtered := make([]backgroundSearchOutcome, 0, len(outcomes))
	for _, outcome := range outcomes {
		if keep(outcome) {
			filtered = append(filtered, outcome)
		}
	}
	return filtered
}

func joinOrNone(values []string) string {
	if len(values) == 0 {
		return "none"
	}
	return strings.Join(values, ", ")
}

func humanizeEvidenceSource(source string) string {
	switch source {
	case "page_content":
		return "Page content"
	case "search_result_metadata":
		return "Search result metadata"
	case "mixed":
		return "Mixed"
	default:
		return "none"
	}
}

func collectBackgroundSearchSources(resp *responses.Response, parsed backgroundSearchResponse) []string {
	seen := map[string]struct{}{}
	sources := make([]string, 0)

	for _, item := range resp.Output {
		for _, content := range item.Content {
			if content.Type != "output_text" {
				continue
			}
			for _, annotation := range content.Annotations {
				if url, ok := extractCitationURL(annotation.AsAny()); ok {
					if _, exists := seen[url]; exists {
						continue
					}
					seen[url] = struct{}{}
					sources = append(sources, url)
				}
			}
		}
	}

	for _, result := range parsed.Results {
		if result.URL == "" {
			continue
		}
		if _, exists := seen[result.URL]; exists {
			continue
		}
		seen[result.URL] = struct{}{}
		sources = append(sources, result.URL)
	}

	return sources
}

func extractCitationURL(annotation any) (string, bool) {
	if annotation == nil {
		return "", false
	}

	switch a := annotation.(type) {
	case map[string]any:
		annotationType, _ := a["type"].(string)
		url, _ := a["url"].(string)
		if annotationType == "url_citation" && url != "" {
			return url, true
		}
	case responses.ResponseOutputTextAnnotationURLCitation:
		if a.URL != "" {
			return a.URL, true
		}
	default:
		raw, err := json.Marshal(annotation)
		if err != nil {
			return "", false
		}

		var parsed struct {
			Type string `json:"type"`
			URL  string `json:"url"`
		}
		if err := json.Unmarshal(raw, &parsed); err != nil {
			return "", false
		}
		if parsed.Type == "url_citation" && parsed.URL != "" {
			return parsed.URL, true
		}
	}

	return "", false
}

func mergeUniqueStrings(base, extra []string) []string {
	seen := map[string]struct{}{}
	merged := make([]string, 0, len(base)+len(extra))

	for _, value := range base {
		if _, exists := seen[value]; exists {
			continue
		}
		seen[value] = struct{}{}
		merged = append(merged, value)
	}
	for _, value := range extra {
		if _, exists := seen[value]; exists {
			continue
		}
		seen[value] = struct{}{}
		merged = append(merged, value)
	}

	slices.Sort(merged)
	return merged
}

func organizationHintFromDomain(domain string) string {
	domain = strings.TrimSpace(strings.ToLower(domain))
	if domain == "" {
		return ""
	}

	parts := strings.Split(domain, ".")
	if len(parts) < 2 {
		return domain
	}

	root := parts[len(parts)-2]
	if root == "co" && len(parts) >= 3 {
		root = parts[len(parts)-3]
	}

	return root
}

func isCommodityEmailDomain(domain string) bool {
	switch strings.ToLower(strings.TrimSpace(domain)) {
	case "gmail.com", "googlemail.com", "outlook.com", "hotmail.com", "live.com", "icloud.com", "me.com", "mac.com", "yahoo.com", "proton.me", "protonmail.com", "aol.com", "pm.me", "gmx.com", "mail.com", "yandex.com", "zoho.com":
		return true
	default:
		return false
	}
}

func limitAndCleanStrings(values []string, limit int) []string {
	cleaned := make([]string, 0, minInt(len(values), limit))
	seen := map[string]struct{}{}

	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}

		key := strings.ToLower(value)
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		cleaned = append(cleaned, value)
		if len(cleaned) == limit {
			break
		}
	}

	return cleaned
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
