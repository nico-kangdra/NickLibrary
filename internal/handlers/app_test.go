package handlers

import (
	"path/filepath"
	"testing"
)

func TestTemplatesParse(t *testing.T) {
	templatesDir := filepath.Join("..", "..", "templates")
	app, err := NewApp(nil, nil, "test-secret", templatesDir)
	if err != nil {
		t.Fatalf("NewApp failed to parse templates: %v", err)
	}
	if len(app.Templates) != 16 {
		t.Fatalf("expected 16 templates, got %d", len(app.Templates))
	}
}

func TestMD5Hash(t *testing.T) {
	got := md5Hash("hello")
	want := "5d41402abc4b2a76b9719d911017c592"
	if got != want {
		t.Fatalf("md5Hash(\"hello\") = %q, want %q", got, want)
	}
}
