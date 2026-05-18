package supervisor

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

func gitEnv() []string {
	return append(os.Environ(),
		"GIT_TERMINAL_PROMPT=0",
		"GIT_AUTHOR_NAME=Kampai Supervisor",
		"GIT_AUTHOR_EMAIL=supervisor@kampai.dev",
		"GIT_COMMITTER_NAME=Kampai Supervisor",
		"GIT_COMMITTER_EMAIL=supervisor@kampai.dev",
	)
}

func cloneOrPull(ctx context.Context, repoURL, destDir string) error {
	gitDir := destDir + "/.git"
	hasGit := true
	if _, err := os.Stat(gitDir); os.IsNotExist(err) {
		hasGit = false
	}

	if !hasGit {
		// Dir may exist but has no .git (e.g. created by MkdirAll on a prior run).
		// Wipe it and do a fresh clone.
		if err := os.RemoveAll(destDir); err != nil {
			return fmt.Errorf("clear broken workspace: %w", err)
		}
		cmd := exec.CommandContext(ctx, "git", "clone", repoURL, destDir)
		cmd.Env = gitEnv()
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("git clone: %w\n%s", err, string(out))
		}
		return nil
	}

	cmd := exec.CommandContext(ctx, "git", "pull", "origin", "main")
	cmd.Dir = destDir
	cmd.Env = gitEnv()
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("git pull: %w\n%s", err, string(out))
	}
	return nil
}

func repoURLWithToken(rawURL, token string) string {
	if token == "" {
		return rawURL
	}
	// Insert token into https://host/path → https://token@host/path
	rawURL = strings.TrimPrefix(rawURL, "https://")
	rawURL = strings.TrimPrefix(rawURL, "http://")
	return "https://" + token + "@" + rawURL
}

func commitAndPush(ctx context.Context, dir, message string) error {
	for _, args := range [][]string{
		{"add", "-A"},
		{"commit", "-m", message},
		{"push", "origin", "main"},
	} {
		cmd := exec.CommandContext(ctx, "git", args...)
		cmd.Dir = dir
		cmd.Env = gitEnv()
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("git %s: %w\n%s", args[0], err, string(out))
		}
	}
	return nil
}
