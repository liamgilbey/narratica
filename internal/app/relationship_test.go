package app

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"gopkg.in/yaml.v3"
)

func TestCreateRelationshipValidatesBothEntitiesExist(t *testing.T) {
	projectDir, sourceID, targetID := relationshipProject(t)

	t.Run("missing source", func(t *testing.T) {
		if _, err := CreateRelationship(projectDir, "person-999", targetID, "knows", false, time.Now()); err == nil || !strings.Contains(err.Error(), "source entity") {
			t.Fatalf("CreateRelationship() error = %v, want missing source error", err)
		}
	})

	t.Run("missing target", func(t *testing.T) {
		if _, err := CreateRelationship(projectDir, sourceID, "person-999", "knows", false, time.Now()); err == nil || !strings.Contains(err.Error(), "target entity") {
			t.Fatalf("CreateRelationship() error = %v, want missing target error", err)
		}
	})
}

func TestCreateRelationshipAppendsAndGeneratesUniqueIDs(t *testing.T) {
	projectDir, sourceID, targetID := relationshipProject(t)
	thirdPath, thirdID, err := CreateEntity(projectDir, "person", "Carmen", time.Date(2026, time.December, 31, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("create third entity: %v", err)
	}

	createdAt := time.Date(2026, time.December, 31, 0, 0, 0, 0, time.UTC)
	ids, err := CreateRelationship(projectDir, sourceID, targetID, "knows", false, createdAt)
	if err != nil {
		t.Fatalf("CreateRelationship() error = %v", err)
	}
	if !reflect.DeepEqual(ids, []string{"relationship-001"}) {
		t.Fatalf("relationship IDs = %v, want [relationship-001]", ids)
	}

	ids, err = CreateRelationship(projectDir, sourceID, thirdID, "trusts", false, createdAt)
	if err != nil {
		t.Fatalf("append second relationship: %v", err)
	}
	if !reflect.DeepEqual(ids, []string{"relationship-002"}) {
		t.Fatalf("second relationship IDs = %v, want [relationship-002]", ids)
	}

	sourcePath := filepath.Join(projectDir, "graph", "person", "alice.md")
	source := readTestEntity(t, sourcePath)
	if got := len(source.Relationships); got != 2 {
		t.Fatalf("source has %d relationships, want 2", got)
	}
	if source.Relationships[0] != (relationshipRecord{ID: "relationship-001", Type: "knows", Target: targetID}) {
		t.Errorf("first relationship = %+v", source.Relationships[0])
	}
	if source.Relationships[1] != (relationshipRecord{ID: "relationship-002", Type: "trusts", Target: thirdID}) {
		t.Errorf("second relationship = %+v", source.Relationships[1])
	}
	if source.Metadata.UpdatedAt != "2026-12-31" {
		t.Errorf("updated_at = %q, want 2026-12-31", source.Metadata.UpdatedAt)
	}
	if !strings.Contains(string(source.raw), "# Alice") {
		t.Error("relationship update did not preserve the Markdown body")
	}
	relationshipLines := make(map[string]int)
	for lineNumber, line := range strings.Split(string(source.raw), "\n") {
		for _, id := range []string{"relationship-001", "relationship-002"} {
			if strings.Contains(line, id) {
				relationshipLines[id] = lineNumber
			}
		}
	}
	if len(relationshipLines) != 2 || relationshipLines["relationship-001"] == relationshipLines["relationship-002"] {
		t.Errorf("relationship records are not formatted on separate lines:\n%s", source.raw)
	}
	if _, err := os.Stat(thirdPath); err != nil {
		t.Fatalf("third entity file missing: %v", err)
	}

	target := readTestEntity(t, filepath.Join(projectDir, "graph", "person", "bob.md"))
	if len(target.Relationships) != 0 {
		t.Errorf("unidirectional relationship modified target: %+v", target.Relationships)
	}

	originalSource, err := os.ReadFile(sourcePath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := CreateRelationship(projectDir, sourceID, targetID, "knows", false, createdAt); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("duplicate relationship error = %v, want already exists", err)
	}
	afterDuplicate, err := os.ReadFile(sourcePath)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(afterDuplicate, originalSource) {
		t.Error("duplicate relationship attempt changed the entity file")
	}
}

func TestCreateRelationshipBidirectionalAddsReciprocalEntries(t *testing.T) {
	projectDir, sourceID, targetID := relationshipProject(t)
	createdAt := time.Date(2026, time.December, 31, 0, 0, 0, 0, time.UTC)

	ids, err := CreateRelationship(projectDir, sourceID, targetID, "knows", true, createdAt)
	if err != nil {
		t.Fatalf("CreateRelationship() error = %v", err)
	}
	if !reflect.DeepEqual(ids, []string{"relationship-001", "relationship-002"}) {
		t.Fatalf("relationship IDs = %v, want [relationship-001 relationship-002]", ids)
	}

	source := readTestEntity(t, filepath.Join(projectDir, "graph", "person", "alice.md"))
	target := readTestEntity(t, filepath.Join(projectDir, "graph", "person", "bob.md"))
	if !reflect.DeepEqual(source.Relationships, []relationshipRecord{{ID: ids[0], Type: "knows", Target: targetID}}) {
		t.Errorf("source relationships = %+v", source.Relationships)
	}
	if !reflect.DeepEqual(target.Relationships, []relationshipRecord{{ID: ids[1], Type: "knows", Target: sourceID}}) {
		t.Errorf("target relationships = %+v", target.Relationships)
	}
	if source.Metadata.UpdatedAt != "2026-12-31" || target.Metadata.UpdatedAt != "2026-12-31" {
		t.Errorf("updated_at values = %q and %q", source.Metadata.UpdatedAt, target.Metadata.UpdatedAt)
	}
	if err := validateEntityYAML(source.frontMatter); err != nil {
		t.Errorf("source front matter is invalid: %v", err)
	}
	if err := validateEntityYAML(target.frontMatter); err != nil {
		t.Errorf("target front matter is invalid: %v", err)
	}
}

func TestCreateBidirectionalRelationshipRejectsExistingReciprocal(t *testing.T) {
	projectDir, sourceID, targetID := relationshipProject(t)
	createdAt := time.Date(2026, time.December, 31, 0, 0, 0, 0, time.UTC)

	if _, err := CreateRelationship(projectDir, targetID, sourceID, "knows", false, createdAt); err != nil {
		t.Fatalf("create existing reciprocal edge: %v", err)
	}
	sourcePath := filepath.Join(projectDir, "graph", "person", "alice.md")
	sourceBefore, err := os.ReadFile(sourcePath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := CreateRelationship(projectDir, sourceID, targetID, "knows", true, createdAt); err == nil || !strings.Contains(err.Error(), "reciprocal relationship") {
		t.Fatalf("bidirectional conflict error = %v, want reciprocal relationship conflict", err)
	}
	sourceAfter, err := os.ReadFile(sourcePath)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(sourceAfter, sourceBefore) {
		t.Error("conflicting bidirectional attempt changed the source entity")
	}
}

type testEntity struct {
	Relationships []relationshipRecord
	Metadata      entityMetadata
	frontMatter   []byte
	raw           []byte
}

func readTestEntity(t *testing.T, path string) testEntity {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read entity %s: %v", path, err)
	}
	frontMatter, _, ok := splitFrontMatter(data)
	if !ok {
		t.Fatalf("entity %s has no front matter", path)
	}
	var parsed struct {
		Relationships []relationshipRecord `yaml:"relationships"`
		Metadata      entityMetadata       `yaml:"metadata"`
	}
	if err := yaml.Unmarshal(frontMatter, &parsed); err != nil {
		t.Fatalf("parse entity %s: %v", path, err)
	}
	return testEntity{Relationships: parsed.Relationships, Metadata: parsed.Metadata, frontMatter: frontMatter, raw: data}
}

func relationshipProject(t *testing.T) (projectDir, sourceID, targetID string) {
	t.Helper()
	projectDir = t.TempDir()
	if err := os.WriteFile(filepath.Join(projectDir, manifestFileName), []byte("project_name: relationship-test\n"), 0o644); err != nil {
		t.Fatalf("create project manifest: %v", err)
	}
	createdAt := time.Date(2026, time.December, 30, 0, 0, 0, 0, time.UTC)
	_, sourceID, err := CreateEntity(projectDir, "person", "Alice", createdAt)
	if err != nil {
		t.Fatalf("create source entity: %v", err)
	}
	_, targetID, err = CreateEntity(projectDir, "person", "Bob", createdAt)
	if err != nil {
		t.Fatalf("create target entity: %v", err)
	}
	return projectDir, sourceID, targetID
}
