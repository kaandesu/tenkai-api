package video

import (
	"context"
	"fmt"
	"founders-toolkit-api/internal/bucket"
	"log"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/nlpodyssey/openai-agents-go/agents"
)

// MusicBucketName returns the bucket holding background tracks, or "" if not configured.
func MusicBucketName() string {
	return os.Getenv("BUCKET_MUSIC_NAME")
}

const musicPickerInstructions = `You are a music director picking a background track for a short vertical marketing video.

You are given a list of filenames and a short description of the video's mood/topic.
Pick the ONE filename that best fits. Reply with ONLY the filename, exactly as given — no quotes, no commentary, no path, just the filename.`

// SelectAndDownloadMusic lists the music bucket, asks gpt-4.1-mini which
// filename fits the hint best, and downloads that file to a temp path.
// Returns the local file path. Falls back to a random track if the LLM fails
// or replies with something unrecognised.
func SelectAndDownloadMusic(bkt *bucket.Service, hint string) (string, error) {
	bucketName := MusicBucketName()
	if bucketName == "" {
		return "", fmt.Errorf("BUCKET_MUSIC_NAME not set")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	keys, err := bkt.ListObjectsIn(ctx, bucketName)
	if err != nil {
		return "", fmt.Errorf("list music bucket: %w", err)
	}
	audio := filterAudio(keys)
	if len(audio) == 0 {
		return "", fmt.Errorf("no audio files in bucket %q", bucketName)
	}

	chosen := pickWithAI(ctx, audio, hint)
	if chosen == "" {
		chosen = audio[rand.Intn(len(audio))]
		log.Printf("[music] AI pick failed, falling back to random: %s", chosen)
	} else {
		log.Printf("[music] AI selected %q for hint=%.100s", chosen, hint)
	}

	tmpDir, err := os.MkdirTemp("", "music-*")
	if err != nil {
		return "", err
	}
	dest := filepath.Join(tmpDir, filepath.Base(chosen))
	f, err := os.Create(dest)
	if err != nil {
		return "", err
	}
	defer f.Close()

	if err := bkt.DownloadObjectIn(ctx, bucketName, chosen, f); err != nil {
		return "", fmt.Errorf("download music: %w", err)
	}
	return dest, nil
}

func filterAudio(keys []string) []string {
	var out []string
	for _, k := range keys {
		switch strings.ToLower(filepath.Ext(k)) {
		case ".mp3", ".m4a", ".aac", ".wav", ".ogg":
			out = append(out, k)
		}
	}
	return out
}

func pickWithAI(ctx context.Context, names []string, hint string) string {
	if os.Getenv("OPENAI_API_KEY") == "" && os.Getenv("OPENAIAPIKEY") == "" {
		return ""
	}
	agent := agents.New("Music Picker").
		WithInstructions(musicPickerInstructions).
		WithModel("gpt-4.1-mini")

	input := "Filenames:\n- " + strings.Join(names, "\n- ") + "\n\nVideo mood/topic:\n" + hint
	result, err := agents.Run(ctx, agent, input)
	if err != nil {
		log.Printf("[music] agent error: %v", err)
		return ""
	}
	raw, _ := result.FinalOutput.(string)
	raw = strings.TrimSpace(raw)
	raw = strings.Trim(raw, "`\"' \n")
	for _, n := range names {
		if n == raw || filepath.Base(n) == raw {
			return n
		}
	}
	return ""
}
