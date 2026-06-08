package supervisor

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	openai "github.com/openai/openai-go/v2"
	"github.com/openai/openai-go/v2/option"
)

// repoProfile is the result of a deterministic file scan of the workspace.
type repoProfile struct {
	hasDockerfile bool
	hasCompose    bool
	isStaticOnly  bool // only .html/.css/.js/.ico/.png/etc., no server-side files
}

// serverSideFiles are indicators that this is not a pure static project.
var serverSideFiles = map[string]bool{
	"package.json": true, "go.mod": true, "requirements.txt": true,
	"pyproject.toml": true, "setup.py": true, "Pipfile": true,
	"Gemfile": true, "Cargo.toml": true, "pom.xml": true,
	"build.gradle": true, "mix.exs": true, "composer.json": true,
	"*.py": true, "*.go": true, "*.rb": true, "*.rs": true,
	"*.java": true, "*.kt": true, "*.php": true, "*.ex": true,
}

// staticExtensions are file extensions that are OK in a pure static site.
var staticExtensions = map[string]bool{
	".html": true, ".htm": true, ".css": true, ".js": true,
	".json": true, ".ico": true, ".png": true, ".jpg": true,
	".jpeg": true, ".gif": true, ".svg": true, ".webp": true,
	".woff": true, ".woff2": true, ".ttf": true, ".eot": true,
	".map": true, ".txt": true, ".xml": true, ".webmanifest": true,
}

// scanRepoProfile performs a deterministic file check on the workspace directory.
func scanRepoProfile(workspaceDir string) repoProfile {
	profile := repoProfile{}

	// Check for Dockerfile variants.
	for _, name := range []string{"Dockerfile", "dockerfile"} {
		if _, err := os.Stat(filepath.Join(workspaceDir, name)); err == nil {
			profile.hasDockerfile = true
			break
		}
	}

	// Check for docker-compose variants.
	for _, name := range []string{"docker-compose.yml", "docker-compose.yaml", "compose.yml", "compose.yaml"} {
		if _, err := os.Stat(filepath.Join(workspaceDir, name)); err == nil {
			profile.hasCompose = true
			break
		}
	}

	// Determine if this is a pure static site by scanning top-level files.
	entries, err := os.ReadDir(workspaceDir)
	if err != nil {
		return profile
	}

	hasHTMLFile := false
	allStatic := true
	for _, entry := range entries {
		if entry.IsDir() {
			// Ignore hidden dirs (.git, .tenkai, etc.) and common static dirs.
			name := entry.Name()
			if strings.HasPrefix(name, ".") || name == "dist" || name == "public" || name == "static" || name == "assets" {
				continue
			}
			// Any non-trivial directory suggests a server-side project.
			allStatic = false
			continue
		}
		name := entry.Name()
		ext := strings.ToLower(filepath.Ext(name))

		if serverSideFiles[name] {
			allStatic = false
			continue
		}
		if ext == ".html" || ext == ".htm" {
			hasHTMLFile = true
		}
		if !staticExtensions[ext] {
			allStatic = false
		}
	}
	profile.isStaticOnly = allStatic && hasHTMLFile

	return profile
}

// validateAndFixWithOpenAI reads the existing Dockerfile + docker-compose, calls
// OpenAI to fix the compose (expose vs ports, service name), and writes the result
// back. Also writes .tenkai/stack.json. Returns error only on hard failure.
func validateAndFixWithOpenAI(ctx context.Context, workspaceDir string) error {
	apiKey := os.Getenv("OPENAI_API_KEY")
	if apiKey == "" {
		return fmt.Errorf("OPENAI_API_KEY not set")
	}

	dockerfileContent, err := readFileIfExists(workspaceDir, "Dockerfile", "dockerfile")
	if err != nil || dockerfileContent == "" {
		return fmt.Errorf("could not read Dockerfile: %w", err)
	}

	composeFile, composeContent, err := readComposeFile(workspaceDir)
	if err != nil || composeContent == "" {
		return fmt.Errorf("could not read docker-compose: %w", err)
	}

	client := openai.NewClient(option.WithAPIKey(apiKey))

	systemPrompt := `You are a deployment engineer for a Coolify + Traefik infrastructure.
Rules:
1. The primary web service MUST be named "app".
2. The app MUST use expose: ["3000"] — NEVER use ports: mapping. Traefik handles external routing.
3. The app MUST listen on port 3000 (set PORT=3000 or equivalent in the Dockerfile).
4. Do NOT add database containers — databases are provisioned separately.
5. Detect the language/framework from the Dockerfile.

Return ONLY valid JSON, no markdown, no explanation:
{"compose": "<full fixed docker-compose.yml content>", "language": "<detected language>", "framework": "<framework or empty>", "issues": ["<fix applied>"]}`

	userMsg := fmt.Sprintf("Dockerfile:\n%s\n\ndocker-compose:\n%s", dockerfileContent, composeContent)

	callCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	resp, err := client.Chat.Completions.New(callCtx, openai.ChatCompletionNewParams{
		Model: "gpt-4.1-mini",
		Messages: []openai.ChatCompletionMessageParamUnion{
			openai.SystemMessage(systemPrompt),
			openai.UserMessage(userMsg),
		},
	})
	if err != nil {
		return fmt.Errorf("OpenAI call failed: %w", err)
	}

	if len(resp.Choices) == 0 {
		return fmt.Errorf("OpenAI returned no choices")
	}

	raw := strings.TrimSpace(resp.Choices[0].Message.Content)
	// Strip markdown fences if present.
	raw = strings.TrimPrefix(raw, "```json")
	raw = strings.TrimPrefix(raw, "```")
	raw = strings.TrimSuffix(raw, "```")
	raw = strings.TrimSpace(raw)

	var result struct {
		Compose   string   `json:"compose"`
		Language  string   `json:"language"`
		Framework string   `json:"framework"`
		Issues    []string `json:"issues"`
	}
	if err := json.Unmarshal([]byte(raw), &result); err != nil {
		return fmt.Errorf("parse OpenAI response: %w\nraw: %s", err, raw)
	}

	if result.Compose != "" {
		if err := os.WriteFile(filepath.Join(workspaceDir, composeFile), []byte(result.Compose), 0644); err != nil {
			return fmt.Errorf("write fixed compose: %w", err)
		}
	}
	if len(result.Issues) > 0 {
		log.Printf("[supervisor] OpenAI compose fixes: %s", strings.Join(result.Issues, "; "))
	}

	// Write stack.json so the deployer has detected language info.
	stack := map[string]string{
		"language":  result.Language,
		"framework": result.Framework,
		"source":    "user-provided",
	}
	if stackJSON, jerr := json.Marshal(stack); jerr == nil {
		_ = os.MkdirAll(filepath.Join(workspaceDir, ".tenkai"), 0755)
		_ = os.WriteFile(filepath.Join(workspaceDir, ".tenkai", "stack.json"), stackJSON, 0644)
	}

	return nil
}

// writeStaticSiteScaffold writes a minimal alpine+busybox Dockerfile and docker-compose
// for a pure static HTML site. No agent or OpenAI call needed.
func writeStaticSiteScaffold(workspaceDir string) error {
	dockerfile := `FROM alpine:3.20
RUN apk add --no-cache busybox-extras
WORKDIR /www
COPY . .
CMD ["httpd", "-f", "-p", "3000", "-h", "/www"]
`
	compose := `services:
  app:
    build: .
    expose:
      - "3000"
`
	stack := `{"language":"html","framework":"static","source":"auto-detected"}`

	if err := os.WriteFile(filepath.Join(workspaceDir, "Dockerfile"), []byte(dockerfile), 0644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(workspaceDir, "docker-compose.yml"), []byte(compose), 0644); err != nil {
		return err
	}
	_ = os.MkdirAll(filepath.Join(workspaceDir, ".tenkai"), 0755)
	return os.WriteFile(filepath.Join(workspaceDir, ".tenkai", "stack.json"), []byte(stack), 0644)
}

// readFileIfExists tries each candidate filename and returns the first found content.
func readFileIfExists(dir string, names ...string) (string, error) {
	for _, name := range names {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err == nil {
			return string(data), nil
		}
	}
	return "", fmt.Errorf("none of %v found in %s", names, dir)
}

// readComposeFile finds the compose file and returns its name + content.
func readComposeFile(dir string) (name, content string, err error) {
	for _, candidate := range []string{"docker-compose.yml", "docker-compose.yaml", "compose.yml", "compose.yaml"} {
		data, e := os.ReadFile(filepath.Join(dir, candidate))
		if e == nil {
			return candidate, string(data), nil
		}
	}
	return "", "", fmt.Errorf("no docker-compose file found")
}
