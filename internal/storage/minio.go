package storage

import (
	"context"
	"fmt"
	"io"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

// MinIOStorage manages book file uploads, downloads, and deletions in MinIO.
type MinIOStorage struct {
	client *minio.Client
	bucket string
}

// NewMinIO creates a MinIO client and ensures the target bucket exists.
func NewMinIO(ctx context.Context, endpoint, accessKey, secretKey, bucket string, useSSL bool) (*MinIOStorage, error) {
	client, err := minio.New(endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(accessKey, secretKey, ""),
		Secure: useSSL,
	})
	if err != nil {
		return nil, fmt.Errorf("init minio client: %w", err)
	}

	s := &MinIOStorage{
		client: client,
		bucket: bucket,
	}

	if err := s.EnsureBucket(ctx); err != nil {
		return nil, err
	}

	return s, nil
}

// EnsureBucket creates the configured bucket if it does not already exist.
func (s *MinIOStorage) EnsureBucket(ctx context.Context) error {
	exists, err := s.client.BucketExists(ctx, s.bucket)
	if err != nil {
		return fmt.Errorf("check minio bucket %q: %w", s.bucket, err)
	}
	if !exists {
		if err := s.client.MakeBucket(ctx, s.bucket, minio.MakeBucketOptions{}); err != nil {
			return fmt.Errorf("create minio bucket %q: %w", s.bucket, err)
		}
	}
	return nil
}

// UploadFile uploads a stream to MinIO and returns the stored object key (<= 100 chars).
func (s *MinIOStorage) UploadFile(ctx context.Context, originalFilename string, r io.Reader, size int64, contentType string) (string, error) {
	if contentType == "" {
		contentType = "application/pdf"
	}

	objectKey := buildObjectKey(originalFilename)
	_, err := s.client.PutObject(ctx, s.bucket, objectKey, r, size, minio.PutObjectOptions{
		ContentType: contentType,
	})
	if err != nil {
		return "", fmt.Errorf("put object %q: %w", objectKey, err)
	}
	return objectKey, nil
}

// GetFile fetches an object stream and its metadata from MinIO.
func (s *MinIOStorage) GetFile(ctx context.Context, objectKey string) (*StoredFile, error) {
	obj, err := s.client.GetObject(ctx, s.bucket, objectKey, minio.GetObjectOptions{})
	if err != nil {
		return nil, fmt.Errorf("get object %q: %w", objectKey, err)
	}

	info, err := obj.Stat()
	if err != nil {
		_ = obj.Close()
		return nil, fmt.Errorf("stat object %q: %w", objectKey, err)
	}

	return &StoredFile{
		Reader:      obj,
		Size:        info.Size,
		ContentType: info.ContentType,
	}, nil
}

// DeleteFile removes an object from MinIO if objectKey is non-empty.
func (s *MinIOStorage) DeleteFile(ctx context.Context, objectKey string) error {
	if objectKey == "" {
		return nil
	}
	if err := s.client.RemoveObject(ctx, s.bucket, objectKey, minio.RemoveObjectOptions{}); err != nil {
		return fmt.Errorf("remove object %q: %w", objectKey, err)
	}
	return nil
}
