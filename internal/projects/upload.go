package projects

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"founders-toolkit-api/internal/config"
	"founders-toolkit-api/internal/database"
	"founders-toolkit-api/models"
	"io"
	"log"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// UploadFile is a single dropped file with its repo-relative path preserved.
type UploadFile struct {
	Path    string
	Content []byte
}

// MaxUploadBytes is the total post-filter size limit for a drag-and-drop upload.
const MaxUploadBytes = 100 << 20 // 100 MiB

// junkPrefixes are path segments that are never committed: dependency trees,
// VCS metadata, and OS/editor cruft. We deliberately KEEP dist/build/out — a
// dropped folder is usually itself a build output, which is the payload.
var junkDirs = map[string]bool{
	"node_modules":  true,
	".git":          true,
	".svn":          true,
	".hg":           true,
	".cache":        true,
	".turbo":        true,
	".pytest_cache": true,
	"__pycache__":   true,
	".gradle":       true,
	".idea":         true,
	".vscode":       true,
}

var junkFiles = map[string]bool{
	".DS_Store":   true,
	"Thumbs.db":   true,
	"desktop.ini": true,
}

// IsJunkPath reports whether a repo-relative path should be stripped from an
// upload. Applied client-side for UX and re-applied server-side as defense.
func IsJunkPath(p string) bool {
	p = strings.TrimPrefix(filepath.ToSlash(strings.TrimSpace(p)), "/")
	if p == "" {
		return true
	}
	segs := strings.Split(p, "/")
	for _, s := range segs[:len(segs)-1] {
		if junkDirs[s] {
			return true
		}
	}
	if junkFiles[segs[len(segs)-1]] {
		return true
	}
	return false
}

// FilterUploadFiles drops junk paths and enforces the total size limit.
// Returns an error if the post-filter payload is empty or over the cap.
func FilterUploadFiles(files []UploadFile) ([]UploadFile, error) {
	out := make([]UploadFile, 0, len(files))
	var total int64
	for _, f := range files {
		if IsJunkPath(f.Path) {
			continue
		}
		total += int64(len(f.Content))
		if total > MaxUploadBytes {
			return nil, fmt.Errorf("upload exceeds the %d MB limit", MaxUploadBytes>>20)
		}
		out = append(out, f)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no files to upload after filtering")
	}
	return out, nil
}

// ExpandZip unpacks a dropped .zip archive into individual upload files,
// stripping a single common top-level directory (e.g. "my-app/") so the repo
// root matches the project, not a nested folder. Directory entries are skipped.
func ExpandZip(content []byte) ([]UploadFile, error) {
	zr, err := zip.NewReader(bytes.NewReader(content), int64(len(content)))
	if err != nil {
		return nil, fmt.Errorf("read zip: %w", err)
	}
	out := make([]UploadFile, 0, len(zr.File))
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return nil, fmt.Errorf("open %s in zip: %w", f.Name, err)
		}
		data, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			return nil, fmt.Errorf("read %s in zip: %w", f.Name, err)
		}
		out = append(out, UploadFile{Path: f.Name, Content: data})
	}
	return stripCommonPrefix(out), nil
}

// stripCommonPrefix removes a single shared top-level directory from all paths
// (the typical "project/" wrapper inside a zip). No-op if paths don't share one.
func stripCommonPrefix(files []UploadFile) []UploadFile {
	if len(files) == 0 {
		return files
	}
	var prefix string
	for i, f := range files {
		p := filepath.ToSlash(f.Path)
		top := ""
		if idx := strings.IndexByte(p, '/'); idx >= 0 {
			top = p[:idx]
		}
		if top == "" {
			return files // a file sits at the root — no common wrapper
		}
		if i == 0 {
			prefix = top
		} else if top != prefix {
			return files
		}
	}
	for i := range files {
		files[i].Path = strings.TrimPrefix(filepath.ToSlash(files[i].Path), prefix+"/")
	}
	return files
}

// StartUpload creates a project from dropped files and kicks off the
// upload→analyze→deploy pipeline asynchronously. Files have already been
// junk-filtered and size-checked by the caller. Returns the created project.
func StartUpload(db *database.Service, appCfg *config.AppConfig, userID int64, name string, files []UploadFile) (models.Project, error) {
	if name = strings.TrimSpace(name); name == "" {
		name = "app"
	}
	p := models.Project{
		UserID:    userID,
		Slug:      uniqueSlug(db, name),
		Name:      name,
		Source:    "upload",
		Status:    "importing",
		IsPrivate: true,
	}
	if err := db.CreateProject(&p); err != nil {
		return p, err
	}
	// Uploading kicks off the first deploy — charge it (ledger row kind=deploy).
	_ = db.ChargeCredits(p.UserID, DeployCost(appCfg), "deploy", p.Slug, &p.ID)

	go runUploadPipeline(db, appCfg, p, files)
	return p, nil
}

// runUploadPipeline creates a private Gitea repo, pushes the dropped files as the
// initial commit, detects whether the upload is a static build output or a source
// repo, and queues the analyze step. Runs in a goroutine.
func runUploadPipeline(db *database.Service, appCfg *config.AppConfig, p models.Project, files []UploadFile) {
	ctx := context.Background()
	fail := func(stage string, err error) {
		log.Printf("[projects] upload %s failed at %s: %v", p.Slug, stage, err)
		_ = db.UpdateProjectStatus(p.ID, "failed", stage+": "+err.Error())
		_ = db.AddCredits(p.UserID, DeployCost(appCfg), "refund", "upload-failed:"+p.Slug, &p.ID)
	}

	gc := giteaClient(appCfg)
	cloneURL, err := gc.CreateOrgRepoPrivate(ctx, p.Slug)
	if err != nil {
		fail("create repo", err)
		return
	}

	dir, err := os.MkdirTemp("", "tenkai-upload-"+p.Slug+"-")
	if err != nil {
		fail("staging", err)
		return
	}
	defer os.RemoveAll(dir)

	if err := writeUploadFiles(dir, files); err != nil {
		fail("write files", err)
		return
	}

	kind := detectProjectKind(dir)

	if err := gitPushInitial(ctx, dir, cloneURL); err != nil {
		fail("git push", err)
		return
	}

	gc.PingRepo(ctx, p.Slug)
	if lblErr := gc.EnsureLabels(ctx, p.Slug); lblErr != nil {
		_ = lblErr // non-fatal
	}

	p.GiteaRepoURL = cloneURL
	p.DefaultBranch = "main"
	p.Stack = models.JSONB(fmt.Sprintf(`{"kind":%q}`, kind))
	p.Status = "analyzing"
	if err := db.UpdateProject(&p); err != nil {
		log.Printf("[projects] update after upload failed for %s: %v", p.Slug, err)
		return
	}
	if err := queueAnalyze(db, &p); err != nil {
		log.Printf("[projects] queueAnalyze failed for %s: %v", p.Slug, err)
		_ = db.UpdateProjectStatus(p.ID, "failed", "could not queue analysis")
	}
}

// writeUploadFiles materializes the dropped files under dir, preserving relative
// paths and rejecting any path that escapes the staging directory.
func writeUploadFiles(dir string, files []UploadFile) error {
	root := filepath.Clean(dir)
	for _, f := range files {
		rel := filepath.Clean("/" + filepath.ToSlash(f.Path)) // force-absolute then clean to strip .. and leading slash
		dest := filepath.Join(root, rel)
		if dest != root && !strings.HasPrefix(dest, root+string(os.PathSeparator)) {
			return fmt.Errorf("illegal file path %q", f.Path)
		}
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(dest, f.Content, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// detectProjectKind classifies a staging dir as "source" (has a build manifest,
// so the agent should dockerize it) or "static" (a built output with a root
// index.html and no manifest, so it can be served statically). The hint is stored
// on Project.Stack so the supervisor agent can pick the right playbook.
func detectProjectKind(dir string) string {
	manifests := []string{
		"package.json", "go.mod", "requirements.txt", "pyproject.toml",
		"Dockerfile", "docker-compose.yml", "docker-compose.yaml", "compose.yaml",
		"pom.xml", "build.gradle", "Gemfile", "Cargo.toml", "composer.json",
	}
	for _, m := range manifests {
		if fileExists(filepath.Join(dir, m)) {
			return "source"
		}
	}
	if fileExists(filepath.Join(dir, "index.html")) {
		return "static"
	}
	return "source"
}

func fileExists(p string) bool {
	info, err := os.Stat(p)
	return err == nil && !info.IsDir()
}

// gitPushInitial turns the staging dir into a git repo and pushes it as the
// initial commit on main to the (empty) Gitea repo, authenticating with the
// GITEA_TOKEN injected into the remote URL.
func gitPushInitial(ctx context.Context, dir, cloneURL string) error {
	remote, err := authedGitURL(cloneURL, os.Getenv("GITEA_TOKEN"))
	if err != nil {
		return err
	}
	steps := [][]string{
		{"init", "-q", "-b", "main"},
		{"add", "-A"},
		{"-c", "user.name=Tenkai", "-c", "user.email=bot@tenkai.dev", "commit", "-q", "-m", "Initial upload"},
		{"remote", "add", "origin", remote},
		{"push", "-q", "-u", "origin", "main"},
	}
	for _, args := range steps {
		cmd := exec.CommandContext(ctx, "git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("git %s: %v: %s", args[0], err, strings.TrimSpace(string(out)))
		}
	}
	return nil
}

// authedGitURL injects a Gitea access token into an https clone URL so we can
// push without an interactive credential prompt.
func authedGitURL(cloneURL, token string) (string, error) {
	if token == "" {
		return "", fmt.Errorf("GITEA_TOKEN is not set")
	}
	u, err := url.Parse(cloneURL)
	if err != nil {
		return "", fmt.Errorf("parse clone url: %w", err)
	}
	u.User = url.User(token)
	return u.String(), nil
}
