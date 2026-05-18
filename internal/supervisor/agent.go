package supervisor

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

const agentPrompt = `Do not explain steps. Execute immediately with no commentary between actions. read ./init.txt for the prompt and execute it.`

func ensureNpmBinInPath() {
	if npmBin, err := exec.Command("npm", "bin", "-g").Output(); err == nil {
		if binDir := strings.TrimSpace(string(npmBin)); binDir != "" {
			os.Setenv("PATH", binDir+":"+os.Getenv("PATH"))
		}
	}
}

// ensureClaudeInstalled checks if the claude CLI is available and installs it via npm if not.
func ensureClaudeInstalled(ctx context.Context) error {
	for attempt := 0; attempt < 3; attempt++ {
		if path, err := exec.LookPath("claude"); err == nil {
			log.Printf("[agent] claude CLI found at %s", path)
			return nil
		}
		log.Printf("[agent] claude CLI not found (attempt %d/3), installing via npm...", attempt+1)
		cmd := exec.CommandContext(ctx, "npm", "install", "-g", "@anthropic-ai/claude-code")
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if err := cmd.Run(); err != nil {
			log.Printf("[agent] npm install failed: %v", err)
			if attempt < 2 {
				time.Sleep(30 * time.Second)
			}
			continue
		}
		ensureNpmBinInPath()
		if _, err := exec.LookPath("claude"); err == nil {
			return nil
		}
	}
	return fmt.Errorf("claude CLI not available after 3 install attempts; ensure node/npm is installed and try manually: npm install -g @anthropic-ai/claude-code")
}

// writeCodexAuth writes ~/.codex/auth.json so codex can authenticate without an interactive login.
func writeCodexAuth(apiKey string) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("home dir: %w", err)
	}
	dir := filepath.Join(home, ".codex")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return fmt.Errorf("mkdir .codex: %w", err)
	}
	payload := map[string]string{
		"auth_mode":      "apikey",
		"OPENAI_API_KEY": apiKey,
	}
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "auth.json"), data, 0600)
}

// ensureCodexInstalled checks if the codex CLI is available and installs it via npm if not.
func ensureCodexInstalled(ctx context.Context) error {
	for attempt := 0; attempt < 3; attempt++ {
		if path, err := exec.LookPath("codex"); err == nil {
			log.Printf("[agent] codex CLI found at %s", path)
			return nil
		}
		log.Printf("[agent] codex CLI not found (attempt %d/3), installing via npm...", attempt+1)
		cmd := exec.CommandContext(ctx, "npm", "install", "-g", "@openai/codex")
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if err := cmd.Run(); err != nil {
			log.Printf("[agent] npm install failed: %v", err)
			if attempt < 2 {
				time.Sleep(30 * time.Second)
			}
			continue
		}
		ensureNpmBinInPath()
		if _, err := exec.LookPath("codex"); err == nil {
			return nil
		}
	}
	return fmt.Errorf("codex CLI not available after 3 install attempts; ensure node/npm is installed and try manually: npm install -g @openai/codex")
}

// EnsureAgentInstalled installs the configured agent CLI if not already present.
func EnsureAgentInstalled(ctx context.Context, cfg *Config) error {
	switch cfg.AgentProvider {
	case "codex":
		if err := ensureCodexInstalled(ctx); err != nil {
			return err
		}
		if cfg.OpenAIAPIKey != "" {
			if err := writeCodexAuth(cfg.OpenAIAPIKey); err != nil {
				log.Printf("[agent] WARNING: could not write codex auth.json: %v", err)
			} else {
				log.Printf("[agent] wrote ~/.codex/auth.json for codex authentication")
			}
		}
		return nil
	default:
		return ensureClaudeInstalled(ctx)
	}
}

type agentResult struct {
	ExitCode int
	Stdout   string
}

// spawnAgent dispatches to the configured agent provider.
func spawnAgent(ctx context.Context, workspaceDir string, cfg *Config) (*agentResult, error) {
	switch cfg.AgentProvider {
	case "codex":
		return spawnCodexAgent(ctx, workspaceDir, cfg)
	default:
		return spawnClaudeAgent(ctx, workspaceDir, cfg)
	}
}

func spawnClaudeAgent(ctx context.Context, workspaceDir string, cfg *Config) (*agentResult, error) {
	maxTurns := cfg.MaxAgentTurns
	if maxTurns <= 0 {
		maxTurns = 100
	}

	args := []string{
		"--dangerously-skip-permissions",
		"-p", agentPrompt,
		"--output-format", "stream-json",
		"--max-turns", fmt.Sprintf("%d", maxTurns),
		"--model", cfg.AgentModel,
	}

	cmd := exec.CommandContext(ctx, "claude", args...)
	cmd.Dir = workspaceDir
	cmd.Env = append(os.Environ(),
		"ANTHROPIC_API_KEY="+cfg.AnthropicAPIKey,
		"GIT_TERMINAL_PROMPT=0",
	)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}

	return runAgentCmd(ctx, cmd, "claude")
}

func spawnCodexAgent(ctx context.Context, workspaceDir string, cfg *Config) (*agentResult, error) {
	args := []string{
		"exec",
		"--dangerously-bypass-approvals-and-sandbox",
		"-m", cfg.AgentModel,
		"--json",
		agentPrompt,
	}

	cmd := exec.CommandContext(ctx, "codex", args...)
	cmd.Dir = workspaceDir
	cmd.Env = append(os.Environ(),
		"OPENAI_API_KEY="+cfg.OpenAIAPIKey,
		"GIT_TERMINAL_PROMPT=0",
	)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}

	return runAgentCmd(ctx, cmd, "codex")
}

func runAgentCmd(ctx context.Context, cmd *exec.Cmd, name string) (*agentResult, error) {
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("stdout pipe: %w", err)
	}
	cmd.Stderr = os.Stderr

	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start %s: %w", name, err)
	}

	log.Printf("[agent] %s started (pid=%d, dir=%s)", name, cmd.Process.Pid, cmd.Dir)

	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 1024*1024), 1024*1024)
	for scanner.Scan() {
		log.Printf("[agent] %s", scanner.Text())
	}

	if err := cmd.Wait(); err != nil {
		exitCode := -1
		if exitErr, ok := err.(*exec.ExitError); ok {
			exitCode = exitErr.ExitCode()
		}
		return &agentResult{ExitCode: exitCode}, nil
	}
	return &agentResult{ExitCode: 0}, nil
}

// killProcessGroup kills the entire process group of a started command.
func killProcessGroup(cmd *exec.Cmd) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	pgid, err := syscall.Getpgid(cmd.Process.Pid)
	if err != nil {
		cmd.Process.Kill()
		return
	}
	syscall.Kill(-pgid, syscall.SIGKILL)
}
