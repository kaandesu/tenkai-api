package server

import (
	"context"
	"fmt"
	"founders-toolkit-api/internal/bucket"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// BucketCheck is a no-auth debug endpoint to verify MinIO connectivity, bucket
// existence and public access. Pass ?create=true to auto-create the bucket with
// a public-read policy. It uploads a tiny healthcheck object and returns its
// public URL so you can curl it directly.
//
// DEBUG ONLY — remove before production.
func BucketCheck() gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()

		bkt, err := bucket.New()
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{
				"ok":    false,
				"stage": "init_client",
				"error": err.Error(),
				"hint":  "check BUCKET_ENDPOINT (S3 API port, not console), BUCKET_SECURE, and credentials",
			})
			return
		}

		if strings.EqualFold(c.Query("create"), "true") {
			if err := bkt.EnsureBucket(ctx); err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{
					"ok":     false,
					"stage":  "ensure_bucket",
					"bucket": bkt.BucketName(),
					"error":  err.Error(),
				})
				return
			}
		}

		exists, err := bkt.BucketExists(ctx)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{
				"ok":     false,
				"stage":  "bucket_exists",
				"bucket": bkt.BucketName(),
				"error":  err.Error(),
			})
			return
		}
		if !exists {
			c.JSON(http.StatusNotFound, gin.H{
				"ok":     false,
				"stage":  "bucket_exists",
				"bucket": bkt.BucketName(),
				"hint":   "bucket does not exist — call this endpoint again with ?create=true, or create it in MinIO",
			})
			return
		}

		objectKey := "healthcheck.txt"
		body := fmt.Sprintf("ok %s", time.Now().Format(time.RFC3339))
		if err := bkt.Upload(ctx, objectKey, strings.NewReader(body), int64(len(body)), "text/plain"); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{
				"ok":     false,
				"stage":  "upload",
				"bucket": bkt.BucketName(),
				"error":  err.Error(),
			})
			return
		}

		publicURL := bkt.PublicURL(objectKey)
		c.JSON(http.StatusOK, gin.H{
			"ok":         true,
			"bucket":     bkt.BucketName(),
			"object_key": objectKey,
			"public_url": publicURL,
			"hint":       "curl the public_url — if it returns the body text, public read works",
		})
	}
}
