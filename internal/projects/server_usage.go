package projects

import (
	"net/http"
	"strings"

	"founders-toolkit-api/internal/config"
	"founders-toolkit-api/internal/database"
	"founders-toolkit-api/internal/response"
	"founders-toolkit-api/models"

	"github.com/gin-gonic/gin"
)

// appUsage is the per-deployment slice of resource usage returned to the page.
type appUsage struct {
	Slug       string  `json:"slug"`
	Name       string  `json:"name"`
	Status     string  `json:"status"`
	CPUPercent float64 `json:"cpu_percent"`
	MemBytes   uint64  `json:"mem_bytes"`
	MemPercent float64 `json:"mem_percent"`
	NetIO      string  `json:"net_io,omitempty"`
	BlockIO    string  `json:"block_io,omitempty"`
}

// GetServerUsage handles GET /server/usage — live Docker resource usage for the
// logged-in user's own deployments, aggregated, with whole-host denominators so
// the frontend can render "% of the box" gauges.
func GetServerUsage(db *database.Service, appCfg *config.AppConfig) gin.HandlerFunc {
	return func(c *gin.Context) {
		user := c.MustGet("user").(models.User)

		projects, err := db.ListProjectsByUser(user.ID)
		if err != nil {
			response.Respond(c, http.StatusInternalServerError, "Failed to load projects", nil)
			return
		}

		// Keep only the user's deployed projects, and remember which server each
		// lives on (defaulting to the configured server).
		owned := make([]models.Project, 0, len(projects))
		serverUUID := appCfg.Deployer.CoolifyServerUUID
		for _, p := range projects {
			if p.CoolifyAppUUID == "" {
				continue
			}
			owned = append(owned, p)
			if p.ServerUUID != "" {
				serverUUID = p.ServerUUID
			}
		}

		cc := coolifyClient(appCfg)
		usage, err := cc.GetServerUsage(serverUUID)
		if err != nil {
			response.Respond(c, http.StatusBadGateway, "Could not read server usage: "+err.Error(), nil)
			return
		}

		// Aggregate containers per owning project (a compose app has several).
		// Coolify names containers "app-<uuid>-<suffix>", so we attribute a
		// container by finding the project whose CoolifyAppUUID is in its name.
		agg := map[string]*appUsage{}
		var totalCPU, totalMemPct float64
		var totalMem uint64
		for _, ct := range usage.Containers {
			var p models.Project
			matched := false
			for _, op := range owned {
				if strings.Contains(ct.Name, op.CoolifyAppUUID) {
					p, matched = op, true
					break
				}
			}
			if !matched {
				continue // not this user's container
			}
			a := agg[p.CoolifyAppUUID]
			if a == nil {
				a = &appUsage{Slug: p.Slug, Name: p.Name, Status: p.Status}
				agg[p.CoolifyAppUUID] = a
			}
			a.CPUPercent += ct.CPUPercent
			a.MemBytes += ct.MemBytes
			a.MemPercent += ct.MemPercent
			if a.NetIO == "" {
				a.NetIO = ct.NetIO
				a.BlockIO = ct.BlockIO
			}
			totalCPU += ct.CPUPercent
			totalMem += ct.MemBytes
			totalMemPct += ct.MemPercent
		}

		apps := make([]appUsage, 0, len(agg))
		for _, a := range agg {
			apps = append(apps, *a)
		}

		response.Respond(c, http.StatusOK, "Server usage", gin.H{
			"server": gin.H{
				"cpu_cores":        usage.CPUCores,
				"mem_total_bytes":  usage.MemTotalBytes,
				"mem_used_bytes":   usage.MemUsedBytes,
				"disk_total_bytes": usage.DiskTotalBytes,
				"disk_used_bytes":  usage.DiskUsedBytes,
			},
			"totals": gin.H{
				"cpu_percent": totalCPU,
				"mem_bytes":   totalMem,
				"mem_percent": totalMemPct,
			},
			"apps": apps,
		})
	}
}
