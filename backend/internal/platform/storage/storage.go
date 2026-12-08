// Package storage is the S3-compatible object store (ADR 0008 §8). Keys are
// prefixed with the organization ID, and objects reach browsers only through
// API handlers that check access first. Local development uses the compose
// S3Mock; production takes credentials from the standard AWS variables.
package storage

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/aws/smithy-go"
	"github.com/google/uuid"
)

var ErrNotFound = errors.New("storage: object not found")

// Store is what modules depend on; tests may use Memory.
type Store interface {
	Put(ctx context.Context, key, contentType string, body []byte) error
	Get(ctx context.Context, key string) (io.ReadCloser, error)
	// Delete removes an object; a missing one is not an error.
	Delete(ctx context.Context, key string) error
}

// Key builds a tenant-prefixed object key.
func Key(orgID uuid.UUID, kind string, id uuid.UUID) string {
	return orgID.String() + "/" + kind + "/" + id.String()
}

// OwnedBy reports whether key belongs to the organization, a guard for
// keys read back from JSON columns.
func OwnedBy(key string, orgID uuid.UUID) bool {
	return strings.HasPrefix(key, orgID.String()+"/")
}

type S3 struct {
	client *s3.Client
	bucket string
}

// Config: Endpoint empty means AWS itself; set it for S3Mock, MinIO or R2.
type Config struct {
	Endpoint, Bucket, Region string
}

func NewS3(cfg Config) (*S3, error) {
	if cfg.Bucket == "" {
		return nil, errors.New("storage: S3_BUCKET is required")
	}
	region := cfg.Region
	if region == "" {
		region = "us-east-1"
	}
	// Checksums only when an operation requires them: S3-compatible stores
	// (Google Cloud Storage's XML API, S3Mock) reject the SDK's default
	// trailing checksums on uploads.
	opts := s3.Options{Region: region, UsePathStyle: true,
		RequestChecksumCalculation: aws.RequestChecksumCalculationWhenRequired,
		ResponseChecksumValidation: aws.ResponseChecksumValidationWhenRequired}
	if cfg.Endpoint != "" {
		opts.BaseEndpoint = aws.String(cfg.Endpoint)
	}
	if id, secret := os.Getenv("AWS_ACCESS_KEY_ID"), os.Getenv("AWS_SECRET_ACCESS_KEY"); id != "" {
		opts.Credentials = credentials.NewStaticCredentialsProvider(id, secret, os.Getenv("AWS_SESSION_TOKEN"))
	} else {
		// S3Mock accepts any signature; real buckets need real credentials.
		opts.Credentials = credentials.NewStaticCredentialsProvider("local", "local_only", "")
	}
	return &S3{client: s3.New(opts), bucket: cfg.Bucket}, nil
}

func (s *S3) Put(ctx context.Context, key, contentType string, body []byte) error {
	_, err := s.client.PutObject(ctx, &s3.PutObjectInput{Bucket: &s.bucket, Key: &key, Body: bytes.NewReader(body),
		ContentType: aws.String(contentType), ContentLength: aws.Int64(int64(len(body)))})
	if err != nil {
		return fmt.Errorf("storage put: %w", err)
	}
	return nil
}

func (s *S3) Get(ctx context.Context, key string) (io.ReadCloser, error) {
	out, err := s.client.GetObject(ctx, &s3.GetObjectInput{Bucket: &s.bucket, Key: &key})
	var nf *types.NoSuchKey
	if errors.As(err, &nf) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("storage get: %w", err)
	}
	return out.Body, nil
}

func (s *S3) Delete(ctx context.Context, key string) error {
	_, err := s.client.DeleteObject(ctx, &s3.DeleteObjectInput{Bucket: &s.bucket, Key: &key})
	// S3 answers 204 for a missing object; Cloud Storage answers 404
	// NoSuchKey. Either way it's gone, which is what Delete promises.
	var noKey *types.NoSuchKey
	var apiErr smithy.APIError
	if err != nil && !errors.As(err, &noKey) && !(errors.As(err, &apiErr) && apiErr.ErrorCode() == "NoSuchKey") {
		return fmt.Errorf("storage delete: %w", err)
	}
	return nil
}
