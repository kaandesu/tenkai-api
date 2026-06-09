package deployer

import (
	"founders-toolkit-api/internal/config"
	"os"
	"strconv"
	"time"
)

type Config struct {
	Enabled                bool
	WorkerCount            int
	PollInterval           time.Duration
	CoolifyURL             string
	CoolifyToken           string
	CoolifyProjectUUID     string
	CoolifyEnvironmentUUID string
	CoolifyServerUUID      string
	BaseDomain             string
	GiteaToken             string
	GiteaURL               string
	GiteaOrg               string
	GiteaSSHHost           string
	TemplatePort           int
	CoolifyPrivateKeyUUID  string
	DBPortStart            int
	DBPortEnd              int
}

func NewConfig(appCfg *config.AppConfig) (*Config, error) {
	pollInterval, err := time.ParseDuration(appCfg.Deployer.PollInterval)
	if err != nil {
		pollInterval = 10 * time.Second
	}

	workerCount := appCfg.Deployer.WorkerCount
	if workerCount <= 0 {
		workerCount = 1
	}

	baseDomain := appCfg.Deployer.BaseDomain
	if baseDomain == "" {
		baseDomain = "apps.kampai.cloud"
	}

	projectUUID := appCfg.Deployer.CoolifyProjectUUID
	if v := os.Getenv("COOLIFY_PROJECT_UUID"); v != "" {
		projectUUID = v
	}

	environmentUUID := appCfg.Deployer.CoolifyEnvironmentUUID
	if v := os.Getenv("COOLIFY_ENVIRONMENT_UUID"); v != "" {
		environmentUUID = v
	}

	serverUUID := appCfg.Deployer.CoolifyServerUUID
	if v := os.Getenv("COOLIFY_SERVER_UUID"); v != "" {
		serverUUID = v
	}

	dbPortStart := 54321
	if v := os.Getenv("COOLIFY_DB_PORT_START"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			dbPortStart = n
		}
	}
	dbPortEnd := 54399
	if v := os.Getenv("COOLIFY_DB_PORT_END"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > dbPortStart {
			dbPortEnd = n
		}
	}

	return &Config{
		Enabled:                appCfg.Deployer.Enabled,
		WorkerCount:            workerCount,
		PollInterval:           pollInterval,
		CoolifyURL:             appCfg.Deployer.CoolifyURL,
		CoolifyToken:           os.Getenv("COOLIFY_TOKEN"),
		CoolifyProjectUUID:     projectUUID,
		CoolifyEnvironmentUUID: environmentUUID,
		CoolifyServerUUID:      serverUUID,
		BaseDomain:             baseDomain,
		GiteaToken:             os.Getenv("GITEA_TOKEN"),
		GiteaURL:              appCfg.Gitea.URL,
		GiteaOrg:              appCfg.Gitea.Org,
		GiteaSSHHost:          func() string {
			if v := os.Getenv("GITEA_SSH_HOST"); v != "" {
				return v
			}
			return appCfg.Gitea.SSHHost
		}(),
		TemplatePort:          appCfg.Deployer.TemplatePort,
		CoolifyPrivateKeyUUID: func() string {
			if v := os.Getenv("COOLIFY_PRIVATE_KEY_UUID"); v != "" {
				return v
			}
			return appCfg.Deployer.CoolifyPrivateKeyUUID
		}(),
		DBPortStart: dbPortStart,
		DBPortEnd:   dbPortEnd,
	}, nil
}
