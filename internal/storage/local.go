package storage

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
)

// LocalStorage stores book files in a local directory inside the current working directory.
type LocalStorage struct {
	dir string
}

// NewLocalStorage ensures the target directory exists and returns a LocalStorage instance.
func NewLocalStorage(dir string) (*LocalStorage, error) {
	if dir == "" {
		dir = "files"
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create local storage dir %q: %w", dir, err)
	}
	return &LocalStorage{dir: dir}, nil
}

// UploadFile writes the uploaded stream to a file in the local directory.
func (s *LocalStorage) UploadFile(_ context.Context, originalFilename string, r io.Reader, _ int64, _ string) (string, error) {
	objectKey := buildObjectKey(originalFilename)
	dstPath := filepath.Join(s.dir, filepath.Base(objectKey))

	f, err := os.Create(dstPath)
	if err != nil {
		return "", fmt.Errorf("create local file %q: %w", dstPath, err)
	}
	defer f.Close()

	if _, err := io.Copy(f, r); err != nil {
		return "", fmt.Errorf("write local file %q: %w", dstPath, err)
	}
	return objectKey, nil
}

// GetFile opens the stored file from the local directory.
func (s *LocalStorage) GetFile(_ context.Context, objectKey string) (*StoredFile, error) {
	srcPath := filepath.Join(s.dir, filepath.Base(objectKey))
	f, err := os.Open(srcPath)
	if err != nil {
		return nil, fmt.Errorf("open local file %q: %w", srcPath, err)
	}

	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("stat local file %q: %w", srcPath, err)
	}

	buf := make([]byte, 512)
	n, _ := f.Read(buf)
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("seek local file %q: %w", srcPath, err)
	}
	contentType := http.DetectContentType(buf[:n])

	return &StoredFile{
		Reader:      f,
		Size:        info.Size(),
		ContentType: contentType,
	}, nil
}

// DeleteFile removes the stored file from the local directory if objectKey is non-empty.
func (s *LocalStorage) DeleteFile(_ context.Context, objectKey string) error {
	if objectKey == "" {
		return nil
	}
	target := filepath.Join(s.dir, filepath.Base(objectKey))
	if err := os.Remove(target); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("remove local file %q: %w", target, err)
	}
	return nil
}
