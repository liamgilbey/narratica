package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/liamgilbey/narratica/internal/app"
)

func TestInitAcceptsDirectoryFlagsAfterCommand(t *testing.T) {
	for _, flag := range []string{"--working-dir", "--working_dir"} {
		t.Run(flag, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "existing-project")
			if err := os.Mkdir(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			var stdout, stderr bytes.Buffer
			code := run([]string{"init", flag, dir}, &stdout, &stderr)
			if code != 0 {
				t.Fatalf("run() = %d, stderr = %q", code, stderr.String())
			}
			if _, err := os.Stat(filepath.Join(dir, "narratica.yaml")); err != nil {
				t.Errorf("init did not create manifest: %v", err)
			}
		})
	}
}

func TestManifestRebuildAcceptsDirectoryFlagsAfterCommand(t *testing.T) {
	for _, flag := range []string{"--working-dir", "--working_dir"} {
		t.Run(flag, func(t *testing.T) {
			dir := t.TempDir()
			if err := app.InitializeProject(dir, "", time.Date(2027, time.January, 1, 0, 0, 0, 0, time.UTC)); err != nil {
				t.Fatal(err)
			}
			manifestPath := filepath.Join(dir, "narratica.yaml")
			if err := os.WriteFile(manifestPath, []byte("manifest_version: 1\nproject_name: Rebuild Me\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			var stdout, stderr bytes.Buffer
			code := run([]string{"manifest", "rebuild", flag, dir}, &stdout, &stderr)
			if code != 0 {
				t.Fatalf("run() = %d, stderr = %q", code, stderr.String())
			}
			manifest, err := os.ReadFile(manifestPath)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(manifest), "entities:") {
				t.Errorf("rebuilt manifest has no entity index: %s", manifest)
			}
		})
	}
}

func TestManifestRebuildRejectsUnexpectedArguments(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{"manifest", "rebuild", "extra"}, &stdout, &stderr)
	if code != 2 || !strings.Contains(stderr.String(), "Usage: narratica manifest rebuild") {
		t.Errorf("run() = %d, stderr = %q", code, stderr.String())
	}
}
