package build

import (
	"strings"
	"testing"

	"founders-toolkit-api/internal/companies"
)

func TestRenderIdeaMarkdown_FullSections(t *testing.T) {
	idea := companies.IdeaJSON{
		Idea:     "A marketplace for X.",
		Problem:  "Finding X is hard.",
		Solution: "We aggregate X.",
		Edge:     "Network effects.",
		CustomerProfiles: []companies.IdeaListItem{
			{Title: "SMBs", Info: "Need X cheaply."},
			{Title: "Enterprises", Info: "Need X at scale."},
		},
		MarketEntry: []companies.IdeaListItem{
			{Title: "US", Info: "Largest demand."},
		},
	}

	md := renderIdeaMarkdown(idea, "Acme")

	for _, want := range []string{
		"# Acme",
		"## Idea\n\nA marketplace for X.",
		"## Problem",
		"## Solution",
		"## Edge",
		"## Customer Profiles",
		"- **SMBs** — Need X cheaply.",
		"- **Enterprises** — Need X at scale.",
		"## Market Entry",
		"- **US** — Largest demand.",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("expected output to contain %q\n---\n%s", want, md)
		}
	}
}

func TestRenderIdeaMarkdown_OmitsEmptySections(t *testing.T) {
	idea := companies.IdeaJSON{Idea: "Just an idea."}
	md := renderIdeaMarkdown(idea, "Acme")

	if strings.Contains(md, "## Problem") ||
		strings.Contains(md, "## Customer Profiles") ||
		strings.Contains(md, "## Market Entry") {
		t.Errorf("empty sections should be omitted\n---\n%s", md)
	}
}

func TestRenderIdeaMarkdown_EmptyReturnsBlankForFallback(t *testing.T) {
	if md := renderIdeaMarkdown(companies.IdeaJSON{}, "Acme"); md != "" {
		t.Errorf("expected empty string to trigger caller fallback, got %q", md)
	}
}

func TestRenderIdeaMarkdown_DefaultHeadingWhenNoName(t *testing.T) {
	md := renderIdeaMarkdown(companies.IdeaJSON{Idea: "x"}, "")
	if !strings.HasPrefix(md, "# Product Brief") {
		t.Errorf("expected default heading, got %q", md)
	}
}
