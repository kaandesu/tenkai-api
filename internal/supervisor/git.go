package supervisor

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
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
	rawURL = strings.TrimPrefix(rawURL, "https://")
	rawURL = strings.TrimPrefix(rawURL, "http://")
	return "https://" + token + "@" + rawURL
}

// commitAndPush stages all changes, commits (gracefully skipping if nothing
// to commit), then always pushes.
func commitAndPush(ctx context.Context, dir, message string) error {
	run := func(args ...string) ([]byte, error) {
		cmd := exec.CommandContext(ctx, "git", args...)
		cmd.Dir = dir
		cmd.Env = gitEnv()
		return cmd.CombinedOutput()
	}

	if out, err := run("add", "-A"); err != nil {
		return fmt.Errorf("git add: %w\n%s", err, string(out))
	}

	out, err := run("commit", "-m", message)
	if err != nil {
		msg := string(out)
		if !strings.Contains(msg, "nothing to commit") && !strings.Contains(msg, "nothing added") {
			return fmt.Errorf("git commit: %w\n%s", err, msg)
		}
	}

	if out, err := run("push", "origin", "HEAD"); err != nil {
		return fmt.Errorf("git push: %w\n%s", err, string(out))
	}
	return nil
}

// headCommit returns the current HEAD commit hash.
func headCommit(ctx context.Context, dir string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", "rev-parse", "HEAD")
	cmd.Dir = dir
	cmd.Env = gitEnv()
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git rev-parse HEAD: %w", err)
	}
	return strings.TrimSpace(string(out)), nil
}

// remoteHeadCommit returns the commit hash of remote/branch after it has been fetched.
func remoteHeadCommit(ctx context.Context, dir, remote, branch string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", "rev-parse", remote+"/"+branch)
	cmd.Dir = dir
	cmd.Env = gitEnv()
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git rev-parse %s/%s: %w", remote, branch, err)
	}
	return strings.TrimSpace(string(out)), nil
}

// mergeOriginIntoWorkspace is best-effort: errors are logged but not returned
// so the analyze path can continue regardless.
func mergeOriginIntoWorkspace(ctx context.Context, dir, originURL, branch string) {
	if err := mergeOrigin(ctx, dir, originURL, branch); err != nil {
		log.Printf("[supervisor] origin merge (best-effort): %v", err)
	}
}

// mergeOrigin fetches the user's origin and merges it into the working copy,
// preferring origin changes on conflict (-X theirs). Returns an error if the
// fetch or merge fails so callers can decide whether to fall back to the agent.
func mergeOrigin(ctx context.Context, dir, originURL, branch string) error {
	if branch == "" {
		branch = "main"
	}
	run := func(args ...string) (string, error) {
		cmd := exec.CommandContext(ctx, "git", args...)
		cmd.Dir = dir
		cmd.Env = gitEnv()
		out, err := cmd.CombinedOutput()
		return string(out), err
	}

	run("remote", "remove", "vc_origin") // noop if not present
	if _, err := run("remote", "add", "vc_origin", originURL); err != nil {
		return fmt.Errorf("remote add: %w", err)
	}
	if out, err := run("fetch", "vc_origin", branch); err != nil {
		return fmt.Errorf("fetch vc_origin/%s: %w\n%s", branch, err, out)
	}
	if out, err := run("merge", "--no-edit", "--allow-unrelated-histories", "-X", "theirs", "vc_origin/"+branch); err != nil {
		run("merge", "--abort") // leave workspace clean
		return fmt.Errorf("merge vc_origin/%s: %w\n%s", branch, err, out)
	}
	return nil
}

// scaffoldFilesChangedSince returns true if any scaffold-relevant file changed
// between fromCommit and toRef (can be a commit hash, branch, or remote ref).
// Returns true (assume changed) on any git error so we default to the safe path.
func scaffoldFilesChangedSince(ctx context.Context, dir, fromCommit, toRef string) (bool, error) {
	cmd := exec.CommandContext(ctx, "git", "diff", "--name-only", fromCommit, toRef)
	cmd.Dir = dir
	cmd.Env = gitEnv()
	out, err := cmd.Output()
	if err != nil {
		return true, fmt.Errorf("git diff: %w", err)
	}
	for _, f := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if f != "" && isScaffoldRelevant(f) {
			return true, nil
		}
	}
	return false, nil
}

// scaffoldRelevantFiles is the set of filenames whose presence in a diff
// means the agent needs to re-evaluate the Dockerfile / compose setup.
var scaffoldRelevantFiles = map[string]bool{
	// Node
	"package.json": true, "yarn.lock": true, "pnpm-lock.yaml": true, "package-lock.json": true,
	// Go
	"go.mod": true, "go.sum": true,
	// Python
	"requirements.txt": true, "pyproject.toml": true, "setup.py": true, "Pipfile": true, "Pipfile.lock": true,
	// Ruby
	"Gemfile": true, "Gemfile.lock": true,
	// Rust
	"Cargo.toml": true, "Cargo.lock": true,
	// JVM
	"pom.xml": true, "build.gradle": true, "build.gradle.kts": true,
	// Elixir
	"mix.exs": true, "mix.lock": true,
	// PHP
	"composer.json": true, "composer.lock": true,
	// Docker (if user already has their own)
	"Dockerfile": true, "docker-compose.yml": true, "docker-compose.yaml": true,
}

func isScaffoldRelevant(path string) bool {
	return scaffoldRelevantFiles[filepath.Base(path)]
}
