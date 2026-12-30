package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCreateProjectWritesManifest(t *testing.T) {
	parentDir := t.TempDir()
	startDate := time.Date(2025, time.March, 8, 12, 0, 0, 0, time.UTC)

	err := createProjectAt(parentDir, "My Novel", "A. Writer", startDate)
	if err != nil {
		t.Fatalf("createProjectAt() error = %v", err)
	}

	manifestPath := filepath.Join(parentDir, "My Novel", manifestFileName)
	got, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}

	want := "manifest_version: 1\n" +
		"project_name: \"My Novel\"\n" +
		"author_name: \"A. Writer\"\n" +
		"writing_start_date: \"2025-03-08\"\n"
	if string(got) != want {
		t.Errorf("manifest contents = %q, want %q", got, want)
	}
}
