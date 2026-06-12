package deployer

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
)

// ServerUsage is a point-in-time snapshot of a Coolify server's Docker resource
// usage. The numbers come from `docker stats` + host commands read over SSH —
// Coolify's public API does not expose live CPU/RAM, and its Sentinel agent does
// not work for compose/service deployments.
type ServerUsage struct {
	CPUCores       int              `json:"cpu_cores"`
	MemTotalBytes  uint64           `json:"mem_total_bytes"`
	MemUsedBytes   uint64           `json:"mem_used_bytes"`
	DiskTotalBytes uint64           `json:"disk_total_bytes"`
	DiskUsedBytes  uint64           `json:"disk_used_bytes"`
	Containers     []ContainerUsage `json:"containers"`
}

// ContainerUsage is per-container usage keyed back to a Coolify application UUID
// via the `coolify.applicationId` Docker label.
type ContainerUsage struct {
	AppUUID    string  `json:"app_uuid"` // "" when the container has no Coolify app label
	Name       string  `json:"name"`
	CPUPercent float64 `json:"cpu_percent"`
	MemBytes   uint64  `json:"mem_bytes"`
	MemPercent float64 `json:"mem_percent"`
	NetIO      string  `json:"net_io"`
	BlockIO    string  `json:"block_io"`
}

// ServerUUID returns the configured default Coolify server UUID.
func (c *CoolifyClient) ServerUUID() string { return c.serverUUID }

const usageCacheTTL = 8 * time.Second

type usageCacheEntry struct {
	usage *ServerUsage
	at    time.Time
}

var (
	usageCacheMu sync.Mutex
	usageCache   = map[string]usageCacheEntry{}
)

// GetServerUsage returns a (briefly cached) snapshot of Docker resource usage for
// the given Coolify server. Pass "" to use the configured default server.
func (c *CoolifyClient) GetServerUsage(serverUUID string) (*ServerUsage, error) {
	if serverUUID == "" {
		serverUUID = c.serverUUID
	}

	usageCacheMu.Lock()
	if e, ok := usageCache[serverUUID]; ok && time.Since(e.at) < usageCacheTTL {
		usageCacheMu.Unlock()
		return e.usage, nil
	}
	usageCacheMu.Unlock()

	ip, err := c.getServerIP(serverUUID)
	if err != nil {
		return nil, fmt.Errorf("resolve server ip: %w", err)
	}
	u, err := readDockerUsage(ip)
	if err != nil {
		return nil, err
	}

	usageCacheMu.Lock()
	usageCache[serverUUID] = usageCacheEntry{usage: u, at: time.Now()}
	usageCacheMu.Unlock()
	return u, nil
}

type dockerStat struct {
	ID       string `json:"ID"`
	Name     string `json:"Name"`
	CPUPerc  string `json:"CPUPerc"`
	MemUsage string `json:"MemUsage"`
	MemPerc  string `json:"MemPerc"`
	NetIO    string `json:"NetIO"`
	BlockIO  string `json:"BlockIO"`
}

// readDockerUsage opens one SSH session to the host and collects per-container
// stats plus whole-host denominators.
func readDockerUsage(host string) (*ServerUsage, error) {
	client, err := sshClient(host)
	if err != nil {
		return nil, fmt.Errorf("ssh dial %s: %w", host, err)
	}
	defer client.Close()

	statsOut, err := runSSH(client, `docker stats --no-stream --format '{{json .}}'`)
	if err != nil {
		return nil, fmt.Errorf("docker stats: %w", err)
	}
	// Map full container ID -> coolify.applicationId label. Best-effort: a missing
	// label just leaves the container unattributed to a user.
	psOut, _ := runSSH(client, `docker ps --no-trunc --format '{{.ID}}|{{.Label "coolify.applicationId"}}'`)
	// nproc, then "memTotal|memUsed", then "diskSize diskUsed".
	hostOut, _ := runSSH(client, `nproc; free -b | awk '/^Mem:/{print $2"|"$3}'; df -B1 --output=size,used / 2>/dev/null | tail -1`)

	idToApp := parsePS(psOut)

	u := &ServerUsage{}
	parseHost(hostOut, u)

	sc := bufio.NewScanner(strings.NewReader(statsOut))
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var ds dockerStat
		if err := json.Unmarshal([]byte(line), &ds); err != nil {
			continue
		}
		cu := ContainerUsage{
			Name:       ds.Name,
			CPUPercent: parsePercent(ds.CPUPerc),
			MemPercent: parsePercent(ds.MemPerc),
			MemBytes:   parseMemUsage(ds.MemUsage),
			NetIO:      ds.NetIO,
			BlockIO:    ds.BlockIO,
			AppUUID:    matchApp(idToApp, ds.ID),
		}
		u.Containers = append(u.Containers, cu)
	}
	return u, nil
}

// matchApp resolves a (possibly short) docker stats ID to its application UUID.
// docker stats prints 12-char IDs while docker ps --no-trunc prints full IDs.
func matchApp(idToApp map[string]string, statID string) string {
	if app, ok := idToApp[statID]; ok {
		return app
	}
	for fullID, app := range idToApp {
		if strings.HasPrefix(fullID, statID) {
			return app
		}
	}
	return ""
}

func parsePS(out string) map[string]string {
	m := map[string]string{}
	sc := bufio.NewScanner(strings.NewReader(out))
	for sc.Scan() {
		parts := strings.SplitN(strings.TrimSpace(sc.Text()), "|", 2)
		if len(parts) < 2 || parts[0] == "" || parts[1] == "" {
			continue
		}
		m[parts[0]] = parts[1]
	}
	return m
}

func parseHost(out string, u *ServerUsage) {
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) >= 1 {
		u.CPUCores, _ = strconv.Atoi(strings.TrimSpace(lines[0]))
	}
	if len(lines) >= 2 {
		mp := strings.Split(strings.TrimSpace(lines[1]), "|")
		if len(mp) == 2 {
			u.MemTotalBytes = parseUint(mp[0])
			u.MemUsedBytes = parseUint(mp[1])
		}
	}
	if len(lines) >= 3 {
		fields := strings.Fields(lines[2])
		if len(fields) >= 2 {
			u.DiskTotalBytes = parseUint(fields[0])
			u.DiskUsedBytes = parseUint(fields[1])
		}
	}
}

// ---- SSH plumbing ----

func sshClient(host string) (*ssh.Client, error) {
	keyData, err := loadSSHKey()
	if err != nil {
		return nil, err
	}
	signer, err := ssh.ParsePrivateKey(keyData)
	if err != nil {
		return nil, fmt.Errorf("parse ssh key: %w", err)
	}
	cfg := &ssh.ClientConfig{
		User:            envOr("COOLIFY_SSH_USER", "root"),
		Auth:            []ssh.AuthMethod{ssh.PublicKeys(signer)},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(), // single trusted infra host
		Timeout:         10 * time.Second,
	}
	return ssh.Dial("tcp", net.JoinHostPort(host, envOr("COOLIFY_SSH_PORT", "22")), cfg)
}

// loadSSHKey reads the private key from COOLIFY_SSH_KEY (raw PEM contents or a
// path) or COOLIFY_SSH_KEY_PATH.
func loadSSHKey() ([]byte, error) {
	if v := os.Getenv("COOLIFY_SSH_KEY"); v != "" {
		if strings.Contains(v, "PRIVATE KEY") {
			return []byte(normalizePEMKey(v)), nil
		}
		return os.ReadFile(v)
	}
	if p := os.Getenv("COOLIFY_SSH_KEY_PATH"); p != "" {
		return os.ReadFile(p)
	}
	return nil, fmt.Errorf("no SSH key configured (set COOLIFY_SSH_KEY or COOLIFY_SSH_KEY_PATH)")
}

var (
	pemHdrRe = regexp.MustCompile(`-----BEGIN [^-]+-----`)
	pemFtrRe = regexp.MustCompile(`-----END [^-]+-----`)
)

// normalizePEMKey repairs PEM keys mangled by env-var storage. Coolify/.env hosts
// commonly store multi-line keys as literal "\n" sequences, or flatten the real
// newlines into spaces — both break ssh.ParsePrivateKey. We unescape "\n", then,
// if there are still no real newlines, rebuild a valid PEM from the BEGIN/END
// markers and the re-wrapped base64 body. (Same fix as GITHUB_APP_PRIVATE_KEY.)
func normalizePEMKey(s string) string {
	s = strings.TrimSpace(s)
	s = strings.Trim(s, "\"'")
	if strings.Contains(s, "\\n") {
		s = strings.ReplaceAll(s, "\\n", "\n")
	}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	if strings.Contains(s, "\n") {
		return strings.TrimSpace(s) + "\n" // OpenSSH keys require a trailing newline
	}
	h := pemHdrRe.FindStringIndex(s)
	f := pemFtrRe.FindStringIndex(s)
	if h == nil || f == nil || f[0] < h[1] {
		return s
	}
	header, footer := s[h[0]:h[1]], s[f[0]:f[1]]
	body := strings.Join(strings.Fields(s[h[1]:f[0]]), "")
	var b strings.Builder
	b.WriteString(header)
	b.WriteByte('\n')
	for i := 0; i < len(body); i += 64 {
		end := i + 64
		if end > len(body) {
			end = len(body)
		}
		b.WriteString(body[i:end])
		b.WriteByte('\n')
	}
	b.WriteString(footer)
	b.WriteByte('\n')
	return b.String()
}

func runSSH(client *ssh.Client, cmd string) (string, error) {
	sess, err := client.NewSession()
	if err != nil {
		return "", err
	}
	defer sess.Close()
	var out strings.Builder
	sess.Stdout = &out
	if err := sess.Run(cmd); err != nil {
		return out.String(), err
	}
	return out.String(), nil
}

// ---- parse helpers for Docker's human-readable strings ----

func parsePercent(s string) float64 {
	s = strings.TrimSuffix(strings.TrimSpace(s), "%")
	f, _ := strconv.ParseFloat(strings.TrimSpace(s), 64)
	return f
}

// parseMemUsage takes "1.5GiB / 2GiB" and returns the used side in bytes.
func parseMemUsage(s string) uint64 {
	if i := strings.Index(s, "/"); i >= 0 {
		s = s[:i]
	}
	return parseSize(strings.TrimSpace(s))
}

// parseSize parses a value like "1.5GiB", "512MB", "0B" into bytes.
func parseSize(s string) uint64 {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	i := 0
	for i < len(s) && (s[i] >= '0' && s[i] <= '9' || s[i] == '.') {
		i++
	}
	num, _ := strconv.ParseFloat(s[:i], 64)
	switch strings.ToLower(strings.TrimSpace(s[i:])) {
	case "kb", "kib", "k":
		num *= 1 << 10
	case "mb", "mib", "m":
		num *= 1 << 20
	case "gb", "gib", "g":
		num *= 1 << 30
	case "tb", "tib", "t":
		num *= 1 << 40
	}
	return uint64(num)
}

func parseUint(s string) uint64 {
	v, _ := strconv.ParseUint(strings.TrimSpace(s), 10, 64)
	return v
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
