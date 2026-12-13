package storage

import (
	"context"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"time"
)

// StoredFile represents a retrieved file stream and its metadata.
type StoredFile struct {
	Reader      io.ReadCloser
	Size        int64
	ContentType string
}

// FileStorage abstracts book file persistence across MinIO and local disk.
type FileStorage interface {
	UploadFile(ctx context.Context, originalFilename string, r io.Reader, size int64, contentType string) (string, error)
	GetFile(ctx context.Context, objectKey string) (*StoredFile, error)
	DeleteFile(ctx context.Context, objectKey string) error
}

// buildObjectKey produces a unique key that fits within books.file VARCHAR(100).
func buildObjectKey(filename string) string {
	base := filepath.Base(strings.TrimSpace(filename))
	if base == "" || base == "." {
		base = "file.pdf"
	}
	base = strings.ReplaceAll(base, " ", "_")

	prefix := fmt.Sprintf("%d_", time.Now().UnixNano())
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)

	maxStem := 100 - len(prefix) - len(ext)
	if maxStem < 1 {
		key := prefix + base
		if len(key) > 100 {
			return key[:100]
		}
		return key
	}
	if len(stem) > maxStem {
		stem = stem[:maxStem]
	}
	return prefix + stem + ext
}
