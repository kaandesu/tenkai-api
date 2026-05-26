package build

import (
	"fmt"
	"strings"

	"founders-toolkit-api/internal/companies"
)

// renderIdeaMarkdown turns a structured idea_json into the IDEA.md brief the
// agent reads. Empty sections are omitted so the file never has dangling
// headers. It returns "" when there's nothing meaningful to render, letting
// the caller fall back to the raw company idea.
func renderIdeaMarkdown(idea companies.IdeaJSON, companyName string) string {
	var b strings.Builder

	name := strings.TrimSpace(companyName)
	if name == "" {
		name = "Product Brief"
	}
	fmt.Fprintf(&b, "# %s\n\n", name)

	section := func(title, body string) {
		if strings.TrimSpace(body) == "" {
			return
		}
		fmt.Fprintf(&b, "## %s\n\n%s\n\n", title, strings.TrimSpace(body))
	}

	section("Idea", idea.Idea)
	section("Problem", idea.Problem)
	section("Solution", idea.Solution)
	section("Edge", idea.Edge)

	list := func(title string, items []companies.IdeaListItem) {
		var rows []string
		for _, it := range items {
			t := strings.TrimSpace(it.Title)
			info := strings.TrimSpace(it.Info)
			switch {
			case t != "" && info != "":
				rows = append(rows, fmt.Sprintf("- **%s** — %s", t, info))
			case t != "":
				rows = append(rows, fmt.Sprintf("- **%s**", t))
			case info != "":
				rows = append(rows, fmt.Sprintf("- %s", info))
			}
		}
		if len(rows) == 0 {
			return
		}
		fmt.Fprintf(&b, "## %s\n\n%s\n\n", title, strings.Join(rows, "\n"))
	}

	list("Customer Profiles", idea.CustomerProfiles)
	list("Market Entry", idea.MarketEntry)

	out := strings.TrimSpace(b.String())
	// If only the heading was produced, there's nothing useful — signal fallback.
	if out == "# "+name {
		return ""
	}
	return out
}
