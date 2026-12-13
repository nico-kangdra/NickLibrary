package storage

import (
	"context"
	"io"
	"strings"
	"testing"
)

func TestLocalStorageRoundTrip(t *testing.T) {
	dir := t.TempDir()
	store, err := NewLocalStorage(dir)
	if err != nil {
		t.Fatalf("NewLocalStorage failed: %v", err)
	}

	ctx := context.Background()
	content := "hello pdf content"
	key, err := store.UploadFile(ctx, "sample book.pdf", strings.NewReader(content), int64(len(content)), "application/pdf")
	if err != nil {
		t.Fatalf("UploadFile failed: %v", err)
	}
	if len(key) > 100 {
		t.Fatalf("key length %d exceeds 100", len(key))
	}

	got, err := store.GetFile(ctx, key)
	if err != nil {
		t.Fatalf("GetFile failed: %v", err)
	}
	data, err := io.ReadAll(got.Reader)
	_ = got.Reader.Close()
	if err != nil {
		t.Fatalf("ReadAll failed: %v", err)
	}
	if string(data) != content {
		t.Fatalf("got %q, want %q", string(data), content)
	}

	if err := store.DeleteFile(ctx, key); err != nil {
		t.Fatalf("DeleteFile failed: %v", err)
	}
	if _, err := store.GetFile(ctx, key); err == nil {
		t.Fatalf("expected error after DeleteFile, got nil")
	}
}
