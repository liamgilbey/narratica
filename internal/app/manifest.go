package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// InitializeProject adds a Narratica manifest to an existing directory and
// indexes the entities already present there.
func InitializeProject(projectDir, authorName string, now time.Time) error {
	absProjectDir, err := filepath.Abs(projectDir)
	if err != nil {
		return fmt.Errorf("resolve project directory: %w", err)
	}
	manifestPath := filepath.Join(projectDir, manifestFileName)
	if _, err := os.Stat(manifestPath); err == nil {
		return fmt.Errorf("%q is already a narratica project", projectDir)
	} else if !os.IsNotExist(err) {
		return err
	}
	info, err := os.Stat(projectDir)
	if err != nil { return fmt.Errorf("inspect project directory: %w", err) }
	if !info.IsDir() { return fmt.Errorf("%q is not a directory", projectDir) }
	name := filepath.Base(filepath.Clean(absProjectDir))
	if name == "." || name == string(filepath.Separator) || name == "" {
		return fmt.Errorf("could not determine project name from directory")
	}
	entries, err := scanEntityEntries(projectDir)
	if err != nil { return err }
	data := manifestYAML(name, authorName, now)
	var document yaml.Node
	if err := yaml.Unmarshal(data, &document); err != nil { return err }
	setManifestEntities(document.Content[0], entries)
	return writeManifestAtomic(manifestPath, &document, 0o644)
}

// RebuildManifest replaces the entity index with entries derived from graph Markdown files.
func RebuildManifest(projectDir string) error {
	path := filepath.Join(projectDir, manifestFileName)
	data, err := os.ReadFile(path)
	if err != nil { return fmt.Errorf("read manifest: %w", err) }
	var document yaml.Node
	if err := yaml.Unmarshal(data, &document); err != nil { return fmt.Errorf("parse manifest YAML: %w", err) }
	if len(document.Content) != 1 || document.Content[0].Kind != yaml.MappingNode {
		return fmt.Errorf("manifest must contain a YAML mapping")
	}
	entries, err := scanEntityEntries(projectDir)
	if err != nil { return err }
	setManifestEntities(document.Content[0], entries)
	info, err := os.Stat(path)
	if err != nil { return err }
	return writeManifestAtomic(path, &document, info.Mode().Perm())
}

func scanEntityEntries(projectDir string) (map[string][]entityManifestEntry, error) {
	result := make(map[string][]entityManifestEntry)
	graphDir := filepath.Join(projectDir, "graph")
	err := filepath.WalkDir(graphDir, func(path string, entry os.DirEntry, walkErr error) error {
		if os.IsNotExist(walkErr) { return nil }
		if walkErr != nil { return walkErr }
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".md" || entry.Name() == "template.md" { return nil }
		data, err := os.ReadFile(path)
		if err != nil { return err }
		frontMatter, ok := extractFrontMatter(data)
		if !ok { return fmt.Errorf("%s: missing or unterminated YAML front matter", path) }
		if err := validateEntityYAML(frontMatter); err != nil { return fmt.Errorf("%s: %w", path, err) }
		var record entityFrontMatter
		if err := yaml.Unmarshal(frontMatter, &record); err != nil { return fmt.Errorf("%s: parse entity front matter: %w", path, err) }
		if !validEntityType(record.Type) { return fmt.Errorf("%s: invalid entity type %q", path, record.Type) }
		if filepath.Base(filepath.Dir(path)) != record.Type { return fmt.Errorf("%s: entity type %q does not match directory", path, record.Type) }
		rel, err := filepath.Rel(projectDir, path)
		if err != nil { return err }
		result[record.Type] = append(result[record.Type], entityManifestEntry{ID: record.ID, Type: record.Type, Name: record.Name, Path: filepath.ToSlash(rel)})
		return nil
	})
	if os.IsNotExist(err) { return result, nil }
	if err != nil { return nil, fmt.Errorf("scan graph directory: %w", err) }
	return result, nil
}

func setManifestEntities(root *yaml.Node, entries map[string][]entityManifestEntry) {
	entities := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	// WalkDir returns lexical paths, so insertion order is deterministic.
	types := make([]string, 0, len(entries))
	for typ := range entries { types = append(types, typ) }
	// Small stable insertion sort avoids adding another dependency.
	for i := 1; i < len(types); i++ { for j := i; j > 0 && strings.Compare(types[j], types[j-1]) < 0; j-- { types[j], types[j-1] = types[j-1], types[j] } }
	for _, typ := range types {
		key := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: typ}
		seq := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		for _, entry := range entries[typ] {
			n := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
			for _, field := range []struct{ k, v string }{{"id", entry.ID}, {"type", entry.Type}, {"name", entry.Name}, {"path", entry.Path}} {
				n.Content = append(n.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: field.k}, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: field.v})
			}
			seq.Content = append(seq.Content, n)
		}
		entities.Content = append(entities.Content, key, seq)
	}
	for i := 0; i+1 < len(root.Content); i += 2 {
		if root.Content[i].Value == "entities" { root.Content[i+1] = entities; return }
	}
	root.Content = append(root.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "entities"}, entities)
}

func writeManifestAtomic(path string, document *yaml.Node, mode os.FileMode) error {
	data, err := yaml.Marshal(document)
	if err != nil { return err }
	temp, err := os.CreateTemp(filepath.Dir(path), ".manifest-*.yaml")
	if err != nil { return err }
	tempPath := temp.Name()
	defer os.Remove(tempPath)
	if err := temp.Chmod(mode); err != nil { temp.Close(); return err }
	if _, err := temp.Write(data); err != nil { temp.Close(); return err }
	if err := temp.Sync(); err != nil { temp.Close(); return err }
	if err := temp.Close(); err != nil { return err }
	return os.Rename(tempPath, path)
}
