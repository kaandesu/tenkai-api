package deployer

import (
	"fmt"
	"log"
	"net/http"
	"os/exec"
	"strings"
	"time"
)

// Preflight logs config and tests external connections. Non-fatal — logs warnings only.
func (d *Deployer) Preflight() {
	log.Println("[preflight] ─────────────────────────────────────────")
	log.Printf("[preflight] CoolifyURL             = %s", d.cfg.CoolifyURL)
	log.Printf("[preflight] CoolifyToken           = %s", mask(d.cfg.CoolifyToken))
	log.Printf("[preflight] CoolifyProjectUUID     = %s", d.cfg.CoolifyProjectUUID)
	log.Printf("[preflight] CoolifyEnvironmentUUID = %s", d.cfg.CoolifyEnvironmentUUID)
	log.Printf("[preflight] CoolifyServerUUID      = %s", d.cfg.CoolifyServerUUID)
	log.Printf("[preflight] CoolifyPrivateKeyUUID  = %s", d.cfg.CoolifyPrivateKeyUUID)
	log.Printf("[preflight] GiteaURL               = %s", d.cfg.GiteaURL)
	log.Printf("[preflight] GiteaOrg               = %s", d.cfg.GiteaOrg)
	log.Printf("[preflight] GiteaToken             = %s", mask(d.cfg.GiteaToken))
	log.Printf("[preflight] GiteaSSHHost           = %q", d.cfg.GiteaSSHHost)
	log.Printf("[preflight] BaseDomain             = %s", d.cfg.BaseDomain)
	log.Printf("[preflight] WorkerCount            = %d", d.cfg.WorkerCount)
	log.Println("[preflight] ─────────────────────────────────────────")

	checkCoolify(d.cfg)
	checkGiteaHTTPS(d.cfg)
	checkGiteaSSH(d.cfg)

	log.Println("[preflight] done ─────────────────────────────────────")
}

func checkCoolify(cfg *Config) {
	client := &http.Client{Timeout: 5 * time.Second}
	url := strings.TrimRight(cfg.CoolifyURL, "/") + "/api/v1/version"
	req, _ := http.NewRequest(http.MethodGet, url, nil)
	req.Header.Set("Authorization", "Bearer "+cfg.CoolifyToken)
	resp, err := client.Do(req)
	if err != nil {
		log.Printf("[preflight] FAIL  Coolify API  → %v", err)
		return
	}
	resp.Body.Close()
	if resp.StatusCode == http.StatusOK {
		log.Printf("[preflight] OK    Coolify API  → %s (status %d)", url, resp.StatusCode)
	} else {
		log.Printf("[preflight] WARN  Coolify API  → status %d (check COOLIFY_TOKEN)", resp.StatusCode)
	}
}

func checkGiteaHTTPS(cfg *Config) {
	client := &http.Client{Timeout: 5 * time.Second}
	base := strings.TrimRight(cfg.GiteaURL, "/")
	url := fmt.Sprintf("%s/api/v1/orgs/%s", base, cfg.GiteaOrg)
	req, _ := http.NewRequest(http.MethodGet, url, nil)
	if cfg.GiteaToken != "" {
		req.Header.Set("Authorization", "token "+cfg.GiteaToken)
	}
	resp, err := client.Do(req)
	if err != nil {
		log.Printf("[preflight] FAIL  Gitea HTTPS  → %v", err)
		return
	}
	resp.Body.Close()
	if resp.StatusCode == http.StatusOK {
		log.Printf("[preflight] OK    Gitea HTTPS  → %s", url)
	} else {
		log.Printf("[preflight] WARN  Gitea HTTPS  → status %d at %s", resp.StatusCode, url)
	}
}

func checkGiteaSSH(cfg *Config) {
	sshHost := cfg.GiteaSSHHost
	if sshHost == "" {
		base := strings.TrimRight(cfg.GiteaURL, "/")
		sshHost = strings.TrimPrefix(strings.TrimPrefix(base, "https://"), "http://")
	}

	host := sshHost
	port := "22"
	if strings.Contains(sshHost, ":") {
		parts := strings.SplitN(sshHost, ":", 2)
		host, port = parts[0], parts[1]
	}

	exampleURL := fmt.Sprintf("git@%s:%s/example.git", sshHost, cfg.GiteaOrg)
	if strings.Contains(sshHost, ":") {
		exampleURL = fmt.Sprintf("ssh://git@%s/%s/example.git", sshHost, cfg.GiteaOrg)
	}
	log.Printf("[preflight] INFO  SSH repo URL will be: %s", exampleURL)

	cmd := exec.Command("ssh",
		"-o", "StrictHostKeyChecking=no",
		"-o", "BatchMode=yes",
		"-o", "ConnectTimeout=5",
		"-p", port,
		fmt.Sprintf("git@%s", host),
	)
	out, err := cmd.CombinedOutput()
	output := strings.TrimSpace(string(out))
	if err != nil {
		// Gitea returns exit 1 with "Hi <user>!" on successful auth — that's OK
		if strings.Contains(output, "Hi ") || strings.Contains(output, "PTY allocation") {
			log.Printf("[preflight] OK    Gitea SSH    → authenticated (%s:%s)", host, port)
		} else {
			log.Printf("[preflight] FAIL  Gitea SSH    → %v | output: %s", err, output)
			log.Printf("[preflight]       Add Coolify's public key to Gitea org deploy keys")
		}
	} else {
		log.Printf("[preflight] OK    Gitea SSH    → %s:%s reachable", host, port)
	}
}

func mask(s string) string {
	if len(s) <= 8 {
		return strings.Repeat("*", len(s))
	}
	return s[:4] + strings.Repeat("*", len(s)-8) + s[len(s)-4:]
}
