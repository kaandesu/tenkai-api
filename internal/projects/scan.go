package projects

import (
	"context"
	"founders-toolkit-api/internal/database"
	"os/exec"
	"strings"
	"time"
)

// RepoScan holds the result of a pre-import repository check.
type RepoScan struct {
	Reachable       bool            `json:"reachable"`
	Branches        []string        `json:"branches,omitempty"`
	DefaultBranch   string          `json:"default_branch,omitempty"`
	ExistingDeploys []ExistingDeploy `json:"existing_deploys,omitempty"`
	Error           string          `json:"error,omitempty"`
}

type ExistingDeploy struct {
	Slug   string `json:"slug"`
	Name   string `json:"name"`
	Status string `json:"status"`
	FQDN   string `json:"fqdn,omitempty"`
}

// ScanRepo validates a public git URL, lists its branches, and checks whether
// the user has already deployed from that URL. Never panics — errors land in RepoScan.Error.
func ScanRepo(db *database.Service, userID int64, rawURL string) RepoScan {
	url := strings.TrimSpace(rawURL)
	if url == "" {
		return RepoScan{Error: "empty URL"}
	}

	result := RepoScan{}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	out, err := exec.CommandContext(ctx, "git", "ls-remote", "--heads", "--exit-code", url).CombinedOutput()
	if err != nil {
		result.Error = "repository not reachable or not found"
		return result
	}

	result.Reachable = true
	result.Branches, result.DefaultBranch = parseLsRemote(string(out))

	// Check for existing deploys of this URL by this user.
	existing, _ := db.GetProjectsByOriginURL(url, userID)
	for _, p := range existing {
		result.ExistingDeploys = append(result.ExistingDeploys, ExistingDeploy{
			Slug:   p.Slug,
			Name:   p.Name,
			Status: p.Status,
			FQDN:   p.FQDN,
		})
	}

	return result
}

// parseLsRemote parses `git ls-remote --heads` output into branch names.
// Returns branch list and a best-guess default (main > master > first).
func parseLsRemote(output string) (branches []string, defaultBranch string) {
	for _, line := range strings.Split(strings.TrimSpace(output), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.Fields(line)
		if len(parts) < 2 {
			continue
		}
		ref := parts[1]
		if strings.HasPrefix(ref, "refs/heads/") {
			branch := strings.TrimPrefix(ref, "refs/heads/")
			branches = append(branches, branch)
		}
	}

	for _, b := range branches {
		if b == "main" {
			return branches, "main"
		}
	}
	for _, b := range branches {
		if b == "master" {
			return branches, "master"
		}
	}
	if len(branches) > 0 {
		return branches, branches[0]
	}
	return branches, "main"
}
