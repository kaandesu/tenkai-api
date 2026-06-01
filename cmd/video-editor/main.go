package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"founders-toolkit-api/internal/bucket"
	"founders-toolkit-api/internal/database"
	"founders-toolkit-api/internal/video"
	"founders-toolkit-api/models"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/joho/godotenv"
	"gorm.io/gorm"
)

func main() {
	if os.Getenv("APP_ENV") == "development" {
		if err := godotenv.Load(); err != nil {
			log.Printf("[video-editor] warning: .env not loaded: %v", err)
		}
	}
	if os.Getenv("OPENAIAPIKEY") == "" {
		if k := os.Getenv("OPENAI_API_KEY"); k != "" {
			_ = os.Setenv("OPENAIAPIKEY", k)
		}
	}

	db := database.New()

	bkt, err := bucket.New()
	if err != nil {
		log.Fatalf("[video-editor] failed to init bucket: %v", err)
	}

	host, _ := os.Hostname()
	workerID := fmt.Sprintf("%s-%d", host, os.Getpid())
	log.Printf("[video-editor] started (worker_id=%s)", workerID)

	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	const renderTimeout = 5 * time.Minute

	for range ticker.C {
		if n, err := db.TimeoutStaleRenderJobs(renderTimeout); err != nil {
			log.Printf("[video-editor] timeout reaper error: %v", err)
		} else if n > 0 {
			log.Printf("[video-editor] timed out %d stale job(s)", n)
		}

		for {
			job, err := db.ClaimRenderJob(workerID)
			if errors.Is(err, gorm.ErrRecordNotFound) {
				break // queue empty, wait for next tick
			}
			if err != nil {
				log.Printf("[video-editor] claim error: %v", err)
				break
			}
			processJob(db, bkt, job)
		}
	}
}

func processJob(db *database.Service, bkt *bucket.Service, job models.RenderJob) {
	log.Printf("[video-editor] processing job %s (artifact=%d, company=%d)", job.ID, job.ArtifactID, job.CompanyID)
	_ = db.UpdateSocialArtifact(job.ArtifactID, map[string]any{"status": "rendering"})

	fail := func(msg string, err error) {
		log.Printf("[video-editor] job %s failed: %s: %v", job.ID, msg, err)
		_ = db.FailRenderJob(job.ID, fmt.Sprintf("%s: %v", msg, err))
		_ = db.UpdateSocialArtifact(job.ArtifactID, map[string]any{"status": "failed"})
	}

	var spec video.RenderSpec
	if err := json.Unmarshal([]byte(job.Spec), &spec); err != nil {
		fail("invalid spec", err)
		return
	}

	out, err := os.CreateTemp("", fmt.Sprintf("artifact-%d-*.mp4", job.ArtifactID))
	if err != nil {
		fail("temp file", err)
		return
	}
	outPath := out.Name()
	out.Close()
	defer os.Remove(outPath)

	// Pick + download a background track from the music bucket (best-effort).
	musicPath := ""
	if video.MusicBucketName() != "" {
		hint := buildMusicHint(spec)
		if p, err := video.SelectAndDownloadMusic(bkt, hint); err != nil {
			log.Printf("[video-editor] music selection skipped (non-fatal): %v", err)
		} else {
			musicPath = p
			defer os.RemoveAll(filepath.Dir(p))
		}
	}

	if err := video.RenderWithMusic(spec, outPath, musicPath); err != nil {
		fail("render", err)
		return
	}

	// In development, drop a local copy next to the binary for quick inspection.
	if os.Getenv("APP_ENV") == "development" {
		if p, err := saveDebugCopy(outPath, job); err == nil {
			log.Printf("[video-editor] debug copy saved → %s", p)
		} else {
			log.Printf("[video-editor] debug copy failed (non-fatal): %v", err)
		}
	}

	f, err := os.Open(outPath)
	if err != nil {
		fail("open output", err)
		return
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		fail("stat output", err)
		return
	}

	objectKey := fmt.Sprintf("company-%d/%d.mp4", job.CompanyID, job.ArtifactID)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	if err := bkt.Upload(ctx, objectKey, f, info.Size(), "video/mp4"); err != nil {
		fail("upload", err)
		return
	}

	publicURL := bkt.PublicURL(objectKey)
	if err := db.UpdateSocialArtifact(job.ArtifactID, map[string]any{
		"status":     "completed",
		"public_url": publicURL,
		"object_key": objectKey,
	}); err != nil {
		fail("finalize artifact", err)
		return
	}

	_ = db.CompleteRenderJob(job.ID)
	log.Printf("[video-editor] job %s completed → %s", job.ID, publicURL)
}

// buildMusicHint summarises the spec for the AI music picker.
func buildMusicHint(spec video.RenderSpec) string {
	var parts []string
	if spec.Outro.CompanyName != "" {
		parts = append(parts, "Brand: "+spec.Outro.CompanyName)
	}
	if spec.Outro.Catchphrase != "" {
		parts = append(parts, "Tagline: "+spec.Outro.Catchphrase)
	}
	for _, s := range spec.Scenes {
		if s.Text != "" {
			parts = append(parts, "Scene: "+s.Text)
		}
	}
	return strings.Join(parts, " | ")
}

// saveDebugCopy copies a rendered video into ./debug-videos for local inspection.
func saveDebugCopy(srcPath string, job models.RenderJob) (string, error) {
	dir := "debug-videos"
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	dst := filepath.Join(dir, fmt.Sprintf("company-%d-artifact-%d.mp4", job.CompanyID, job.ArtifactID))

	in, err := os.Open(srcPath)
	if err != nil {
		return "", err
	}
	defer in.Close()

	out, err := os.Create(dst)
	if err != nil {
		return "", err
	}
	defer out.Close()

	if _, err := io.Copy(out, in); err != nil {
		return "", err
	}
	return dst, nil
}
