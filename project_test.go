package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gopkg.in/yaml.v3"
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

func TestCreateEntityAssignsIncrementingIDsAndWritesValidatedMarkdown(t *testing.T) {
	projectDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(projectDir, manifestFileName), []byte("project_name: test\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	createdAt := time.Date(2026, time.December, 29, 0, 0, 0, 0, time.UTC)

	path, id, err := createEntity(projectDir, "identities", "David", createdAt)
	if err != nil {
		t.Fatalf("createEntity() error = %v", err)
	}
	if id != "identities-001" {
		t.Fatalf("first entity ID = %q, want identities-001", id)
	}
	wantPath := filepath.Join(projectDir, "graph", "identities", "david.md")
	if path != wantPath {
		t.Fatalf("entity path = %q, want %q", path, wantPath)
	}

	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	fm, ok := extractFrontMatter(content)
	if !ok {
		t.Fatal("created Markdown has no YAML front matter")
	}
	if err := validateEntityYAML(fm); err != nil {
		t.Fatalf("created front matter fails schema validation: %v", err)
	}

	var parsed struct {
		ID string `yaml:"id"`
	}
	if err := yaml.Unmarshal(fm, &parsed); err != nil {
		t.Fatal(err)
	}
	if parsed.ID != id {
		t.Fatalf("front matter ID = %q, want %q", parsed.ID, id)
	}
	manifestData, err := os.ReadFile(filepath.Join(projectDir, manifestFileName))
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct {
		ProjectName string                `yaml:"project_name"`
		Entities    map[string][]entityManifestEntry `yaml:"entities"`
	}
	if err := yaml.Unmarshal(manifestData, &manifest); err != nil {
		t.Fatalf("parse updated manifest: %v", err)
	}
	if manifest.ProjectName != "test" || len(manifest.Entities["identities"]) != 1 {
		t.Fatalf("manifest after first entity = %+v", manifest)
	}
	if got := manifest.Entities["identities"][0]; got.ID != id || got.Type != "identities" || got.Name != "David" || got.Path != "graph/identities/david.md" {
		t.Errorf("manifest entity entry = %+v", got)
	}
	templatePath := filepath.Join(projectDir, "graph", "identities", "template.md")
	template, err := os.ReadFile(templatePath)
	if err != nil {
		t.Fatalf("read default entity template: %v", err)
	}
	if !strings.Contains(string(content), string(template)) {
		t.Error("new entity does not include the default type template")
	}
	customTemplate := "## Summary\n\n## Sources\n"
	if err := os.WriteFile(templatePath, []byte(customTemplate), 0o644); err != nil {
		t.Fatal(err)
	}

	secondPath, nextID, err := createEntity(projectDir, "identities", "Mary", createdAt)
	if err != nil {
		t.Fatalf("creating second entity: %v", err)
	}
	if nextID != "identities-002" {
		t.Fatalf("second entity ID = %q, want identities-002", nextID)
	}
	secondContent, err := os.ReadFile(secondPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(secondContent), "# Mary\n\n"+customTemplate) {
		t.Errorf("new entity does not use edited template: %s", secondContent)
	}
	manifestData, err = os.ReadFile(filepath.Join(projectDir, manifestFileName))
	if err != nil {
		t.Fatal(err)
	}
	if err := yaml.Unmarshal(manifestData, &manifest); err != nil {
		t.Fatal(err)
	}
	if len(manifest.Entities["identities"]) != 2 {
		t.Errorf("manifest has %d identities entries after second creation, want 2", len(manifest.Entities["identities"]))
	}
	_, eventID, err := createEntity(projectDir, "event", "Meeting", createdAt)
	if err != nil {
		t.Fatalf("creating a different entity type: %v", err)
	}
	if eventID != "event-001" {
		t.Fatalf("first event ID = %q, want event-001", eventID)
	}
	manifestData, err = os.ReadFile(filepath.Join(projectDir, manifestFileName))
	if err != nil {
		t.Fatal(err)
	}
	if err := yaml.Unmarshal(manifestData, &manifest); err != nil {
		t.Fatal(err)
	}
	if len(manifest.Entities["event"]) != 1 {
		t.Errorf("manifest event section has %d entries, want 1", len(manifest.Entities["event"]))
	}
}
