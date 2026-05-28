package bucket

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

type Service struct {
	client     *minio.Client
	bucketName string
	publicBase string
}

// New builds a MinIO client from env. BUCKET_SECURE controls TLS (defaults to
// true; set to "false" for plain-http MinIO). Returns an error instead of
// fataling so standalone binaries (e.g. video-editor) can degrade gracefully.
func New() (*Service, error) {
	var (
		endpoint        = os.Getenv("BUCKET_ENDPOINT")
		accessKeyID     = os.Getenv("BUCKET_ACCESS_KEY")
		secretAccessKey = os.Getenv("BUCKET_SECRET_KEY")
		bucketName      = os.Getenv("BUCKET_NAME")
		publicBase      = strings.TrimRight(os.Getenv("BUCKET_PUBLIC_BASE_URL"), "/")
	)

	secure := true
	if v := strings.ToLower(os.Getenv("BUCKET_SECURE")); v == "false" || v == "0" || v == "no" {
		secure = false
	}

	client, err := minio.New(endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(accessKeyID, secretAccessKey, ""),
		Secure: secure,
	})
	if err != nil {
		return nil, fmt.Errorf("init minio client: %w", err)
	}

	return &Service{client: client, bucketName: bucketName, publicBase: publicBase}, nil
}

// Upload stores an object in the configured bucket and returns its object key.
func (s *Service) Upload(ctx context.Context, objectKey string, r io.Reader, size int64, contentType string) error {
	_, err := s.client.PutObject(ctx, s.bucketName, objectKey, r, size, minio.PutObjectOptions{
		ContentType: contentType,
	})
	if err != nil {
		return fmt.Errorf("put object %q: %w", objectKey, err)
	}
	return nil
}

// PublicURL returns the externally reachable URL for an object key.
func (s *Service) PublicURL(objectKey string) string {
	return s.publicBase + "/" + objectKey
}

// BucketName returns the configured bucket name.
func (s *Service) BucketName() string { return s.bucketName }

// BucketExists reports whether the configured bucket exists.
func (s *Service) BucketExists(ctx context.Context) (bool, error) {
	return s.client.BucketExists(ctx, s.bucketName)
}

// ListObjectsIn returns the object keys in the given bucket (max 200).
func (s *Service) ListObjectsIn(ctx context.Context, bucketName string) ([]string, error) {
	var keys []string
	ch := s.client.ListObjects(ctx, bucketName, minio.ListObjectsOptions{Recursive: false})
	for obj := range ch {
		if obj.Err != nil {
			return nil, obj.Err
		}
		if obj.Key == "" {
			continue
		}
		keys = append(keys, obj.Key)
		if len(keys) >= 200 {
			break
		}
	}
	return keys, nil
}

// DownloadObjectIn streams an object from any bucket into w.
func (s *Service) DownloadObjectIn(ctx context.Context, bucketName, key string, w io.Writer) error {
	obj, err := s.client.GetObject(ctx, bucketName, key, minio.GetObjectOptions{})
	if err != nil {
		return fmt.Errorf("get object %s/%s: %w", bucketName, key, err)
	}
	defer obj.Close()
	if _, err := io.Copy(w, obj); err != nil {
		return fmt.Errorf("read object: %w", err)
	}
	return nil
}

// EnsureBucket creates the bucket if missing and applies an anonymous
// read-only (public download) policy so objects are served without signing.
func (s *Service) EnsureBucket(ctx context.Context) error {
	exists, err := s.client.BucketExists(ctx, s.bucketName)
	if err != nil {
		return fmt.Errorf("check bucket: %w", err)
	}
	if !exists {
		if err := s.client.MakeBucket(ctx, s.bucketName, minio.MakeBucketOptions{}); err != nil {
			return fmt.Errorf("create bucket: %w", err)
		}
	}

	policy := fmt.Sprintf(`{
  "Version": "2012-10-17",
  "Statement": [
    {
      "Effect": "Allow",
      "Principal": {"AWS": ["*"]},
      "Action": ["s3:GetObject"],
      "Resource": ["arn:aws:s3:::%s/*"]
    }
  ]
}`, s.bucketName)

	if err := s.client.SetBucketPolicy(ctx, s.bucketName, policy); err != nil {
		return fmt.Errorf("set public policy: %w", err)
	}
	return nil
}
