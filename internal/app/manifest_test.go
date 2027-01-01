package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gopkg.in/yaml.v3"
)

func TestInitializeProjectIndexesExistingEntities(t *testing.T) {
	parent := t.TempDir()
	projectDir := filepath.Join(parent, "Existing Story")
	if err := os.Mkdir(projectDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(projectDir, manifestFileName), manifestYAML("Existing Story", "", time.Now()), 0o644); err != nil {
		t.Fatal(err)
	}
	createdAt := time.Date(2026, time.July, 12, 0, 0, 0, 0, time.UTC)
	if _, _, err := CreateEntity(projectDir, "identity", "Mara Vale", createdAt); err != nil {
		t.Fatal(err)
	}
	if _, _, err := CreateEntity(projectDir, "event", "The Crossing", createdAt); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(projectDir, manifestFileName)); err != nil {
		t.Fatal(err)
	}

	now := time.Date(2027, time.January, 1, 0, 0, 0, 0, time.UTC)
	if err := InitializeProject(projectDir, "A. Writer", now); err != nil {
		t.Fatalf("InitializeProject() error = %v", err)
	}
	manifest := readManifestForTest(t, projectDir)
	if manifest.ProjectName != "Existing Story" || manifest.AuthorName != "A. Writer" || manifest.WritingStartDate != "2027-01-01" {
		t.Errorf("initialized metadata = %+v", manifest)
	}
	if got := manifest.Entities["identity"]; len(got) != 1 || got[0].ID != "identity-001" || got[0].Path != "graph/identity/mara-vale.md" {
		t.Errorf("initialized identity entries = %+v", got)
	}
	if got := manifest.Entities["event"]; len(got) != 1 || got[0].ID != "event-001" || got[0].Path != "graph/event/the-crossing.md" {
		t.Errorf("initialized event entries = %+v", got)
	}
}

func TestInitializeProjectRejectsExistingManifest(t *testing.T) {
	projectDir := t.TempDir()
	manifestPath := filepath.Join(projectDir, manifestFileName)
	original := []byte("project_name: keep\n")
	if err := os.WriteFile(manifestPath, original, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := InitializeProject(projectDir, "", time.Now()); err == nil {
		t.Fatal("InitializeProject() succeeded when a manifest already existed")
	}
	got, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(original) {
		t.Errorf("existing manifest changed to %q", got)
	}
}

func TestRebuildManifestReplacesEntityIndexAndPreservesMetadata(t *testing.T) {
	projectDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(projectDir, manifestFileName), []byte("manifest_version: 1\nproject_name: Preserve Me\nauthor_name: Writer\nwriting_start_date: '2026-01-02'\nentities:\n  stale:\n    - id: stale-001\n      type: stale\n      name: Stale\n      path: graph/stale/stale.md\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	createdAt := time.Date(2026, time.July, 12, 0, 0, 0, 0, time.UTC)
	if _, _, err := CreateEntity(projectDir, "identity", "Mara Vale", createdAt); err != nil {
		t.Fatal(err)
	}
	if _, _, err := CreateEntity(projectDir, "identity", "Jon Bell", createdAt); err != nil {
		t.Fatal(err)
	}
	if err := RebuildManifest(projectDir); err != nil {
		t.Fatalf("RebuildManifest() error = %v", err)
	}
	manifest := readManifestForTest(t, projectDir)
	if manifest.ProjectName != "Preserve Me" || manifest.AuthorName != "Writer" || manifest.WritingStartDate != "2026-01-02" {
		t.Errorf("manifest metadata changed: %+v", manifest)
	}
	if _, exists := manifest.Entities["stale"]; exists {
		t.Errorf("stale entity type remains in rebuilt index: %+v", manifest.Entities)
	}
	got := manifest.Entities["identity"]
	if len(got) != 2 {
		t.Fatalf("rebuilt identity entry count = %d, want 2: %+v", len(got), got)
	}
	byID := make(map[string]entityManifestEntry, len(got))
	for _, entry := range got {
		byID[entry.ID] = entry
	}
	if byID["identity-001"].Name != "Mara Vale" || byID["identity-002"].Name != "Jon Bell" {
		t.Errorf("rebuilt identity entries = %+v", got)
	}
}

func TestRebuildManifestClearsIndexWhenGraphIsMissing(t *testing.T) {
	projectDir := t.TempDir()
	manifestPath := filepath.Join(projectDir, manifestFileName)
	if err := os.WriteFile(manifestPath, []byte("project_name: Empty\nentities:\n  identity: []\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := RebuildManifest(projectDir); err != nil {
		t.Fatalf("RebuildManifest() error = %v", err)
	}
	manifest := readManifestForTest(t, projectDir)
	if len(manifest.Entities) != 0 {
		t.Errorf("entities after rebuilding without graph = %+v", manifest.Entities)
	}
}

func TestRebuildManifestRejectsMalformedEntityWithoutChangingManifest(t *testing.T) {
	projectDir := t.TempDir()
	original := []byte("project_name: Keep\nentities: {}\n")
	if err := os.WriteFile(filepath.Join(projectDir, manifestFileName), original, 0o644); err != nil {
		t.Fatal(err)
	}
	entityDir := filepath.Join(projectDir, "graph", "identity")
	if err := os.MkdirAll(entityDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(entityDir, "broken.md"), []byte("no front matter\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := RebuildManifest(projectDir); err == nil || !strings.Contains(err.Error(), "front matter") {
		t.Fatalf("RebuildManifest() error = %v, want missing front matter error", err)
	}
	got, err := os.ReadFile(filepath.Join(projectDir, manifestFileName))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(original) {
		t.Errorf("manifest changed after failed rebuild: %q", got)
	}
}

func readManifestForTest(t *testing.T, projectDir string) struct {
	ProjectName      string                           `yaml:"project_name"`
	AuthorName       string                           `yaml:"author_name"`
	WritingStartDate string                           `yaml:"writing_start_date"`
	Entities         map[string][]entityManifestEntry `yaml:"entities"`
} {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(projectDir, manifestFileName))
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct {
		ProjectName      string                           `yaml:"project_name"`
		AuthorName       string                           `yaml:"author_name"`
		WritingStartDate string                           `yaml:"writing_start_date"`
		Entities         map[string][]entityManifestEntry `yaml:"entities"`
	}
	if err := yaml.Unmarshal(data, &manifest); err != nil {
		t.Fatalf("parse manifest: %v", err)
	}
	return manifest
}
