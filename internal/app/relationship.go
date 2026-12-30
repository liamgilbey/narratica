package app

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

type entityFile struct {
	path string
	data []byte
	doc  *yaml.Node
	root *yaml.Node
	id   string
}

type relationshipRecord struct {
	ID     string `yaml:"id"`
	Type   string `yaml:"type"`
	Target string `yaml:"target"`
}

type relationshipUpdate struct {
	entity *entityFile
	id     string
	target string
}

var relationshipIDPattern = regexp.MustCompile(`^relationship-([0-9]+)$`)

// CreateRelationship appends an edge from sourceID to targetID. When
// bidirectional is true, it also appends the reciprocal edge.
func CreateRelationship(projectDir, sourceID, targetID, relationshipType string, bidirectional bool, now time.Time) ([]string, error) {
	if strings.TrimSpace(sourceID) == "" || strings.TrimSpace(targetID) == "" {
		return nil, fmt.Errorf("source and target entity IDs are required")
	}
	if strings.TrimSpace(relationshipType) == "" {
		return nil, fmt.Errorf("relationship type is required")
	}

	entities, err := findEntityFiles(filepath.Join(projectDir, "graph"))
	if err != nil {
		return nil, err
	}
	source, sourceOK := entities[sourceID]
	if !sourceOK {
		return nil, fmt.Errorf("source entity %q does not exist", sourceID)
	}
	target, targetOK := entities[targetID]
	if !targetOK {
		return nil, fmt.Errorf("target entity %q does not exist", targetID)
	}

	if relationshipExists(source, relationshipType, targetID) {
		return nil, fmt.Errorf("relationship %q from %q to %q already exists", relationshipType, sourceID, targetID)
	}
	if bidirectional && sourceID != targetID && relationshipExists(target, relationshipType, sourceID) {
		return nil, fmt.Errorf("reciprocal relationship %q from %q to %q already exists", relationshipType, targetID, sourceID)
	}

	nextID, err := nextRelationshipID(entities)
	if err != nil {
		return nil, err
	}
	firstID := nextID
	secondID := ""
	if bidirectional && sourceID != targetID {
		secondID, err = incrementRelationshipID(nextID)
		if err != nil {
			return nil, err
		}
	}

	updates := []relationshipUpdate{
		{entity: source, id: firstID, target: targetID},
	}
	if secondID != "" {
		updates = append(updates, relationshipUpdate{entity: target, id: secondID, target: sourceID})
	}

	updatedData := make([][]byte, len(updates))
	for i, update := range updates {
		updatedData[i], err = appendRelationship(update.entity, relationshipRecord{
			ID: update.id, Type: relationshipType, Target: update.target,
		}, now)
		if err != nil {
			return nil, fmt.Errorf("update entity %q: %w", update.entity.id, err)
		}
	}

	return commitEntityUpdates(updates, updatedData)
}

func findEntityFiles(graphDir string) (map[string]*entityFile, error) {
	entities := make(map[string]*entityFile)
	err := filepath.WalkDir(graphDir, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			if os.IsNotExist(walkErr) && path == graphDir {
				return fmt.Errorf("no entities found (missing %s)", graphDir)
			}
			return walkErr
		}
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".md" || entry.Name() == "template.md" {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		frontMatter, _, ok := splitFrontMatter(data)
		if !ok {
			return nil
		}
		var doc yaml.Node
		if err := yaml.Unmarshal(frontMatter, &doc); err != nil {
			return nil
		}
		if len(doc.Content) != 1 || doc.Content[0].Kind != yaml.MappingNode {
			return nil
		}
		if err := validateEntityYAML(frontMatter); err != nil {
			return nil
		}
		root := doc.Content[0]
		idNode := mappingValue(root, "id")
		if idNode == nil || idNode.Kind != yaml.ScalarNode || idNode.Value == "" {
			return nil
		}
		id := idNode.Value
		if _, exists := entities[id]; exists {
			return fmt.Errorf("multiple entity files use ID %q", id)
		}
		entities[id] = &entityFile{path: path, data: data, doc: &doc, root: root, id: id}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return entities, nil
}

func relationshipExists(entity *entityFile, relationshipType, targetID string) bool {
	relationships := mappingValue(entity.root, "relationships")
	if relationships == nil || relationships.Kind != yaml.SequenceNode {
		return false
	}
	for _, item := range relationships.Content {
		if item.Kind != yaml.MappingNode {
			continue
		}
		typeNode := mappingValue(item, "type")
		targetNode := mappingValue(item, "target")
		if typeNode != nil && targetNode != nil && typeNode.Value == relationshipType && targetNode.Value == targetID {
			return true
		}
	}
	return false
}

func nextRelationshipID(entities map[string]*entityFile) (string, error) {
	used := make(map[string]struct{})
	max := 0
	for _, entity := range entities {
		relationships := mappingValue(entity.root, "relationships")
		if relationships == nil || relationships.Kind != yaml.SequenceNode {
			continue
		}
		for _, item := range relationships.Content {
			if item.Kind != yaml.MappingNode {
				continue
			}
			idNode := mappingValue(item, "id")
			if idNode == nil {
				continue
			}
			used[idNode.Value] = struct{}{}
			parts := relationshipIDPattern.FindStringSubmatch(idNode.Value)
			if len(parts) != 2 {
				continue
			}
			n, err := strconv.Atoi(parts[1])
			if err == nil && n > max {
				max = n
			}
		}
	}
	if max == int(^uint(0)>>1) {
		return "", fmt.Errorf("relationship ID space is exhausted")
	}
	for candidate := max + 1; ; candidate++ {
		id := fmt.Sprintf("relationship-%03d", candidate)
		if _, exists := used[id]; !exists {
			return id, nil
		}
		if candidate == int(^uint(0)>>1) {
			return "", fmt.Errorf("relationship ID space is exhausted")
		}
	}
}

func incrementRelationshipID(id string) (string, error) {
	parts := relationshipIDPattern.FindStringSubmatch(id)
	if len(parts) != 2 {
		return "", fmt.Errorf("invalid generated relationship ID %q", id)
	}
	n, err := strconv.Atoi(parts[1])
	if err != nil || n == int(^uint(0)>>1) {
		return "", fmt.Errorf("relationship ID space is exhausted")
	}
	return fmt.Sprintf("relationship-%03d", n+1), nil
}

func appendRelationship(entity *entityFile, relationship relationshipRecord, now time.Time) ([]byte, error) {
	relationships := mappingValue(entity.root, "relationships")
	if relationships == nil {
		relationships = &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		setMappingValue(entity.root, "relationships", relationships)
	} else if relationships.Kind != yaml.SequenceNode {
		return nil, fmt.Errorf("relationships field must be an array")
	}
	// Keep relationships in block style so each edge is easy to read and edit.
	relationships.Style = 0

	var recordNode yaml.Node
	if err := recordNode.Encode(relationship); err != nil {
		return nil, err
	}
	if recordNode.Kind == yaml.DocumentNode && len(recordNode.Content) == 1 {
		recordNode = *recordNode.Content[0]
	}
	if recordNode.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("could not encode relationship as a mapping")
	}
	relationships.Content = append(relationships.Content, &recordNode)
	metadata := mappingValue(entity.root, "metadata")
	if metadata == nil || metadata.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("metadata field must be a mapping")
	}
	setMappingValue(metadata, "updated_at", &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: now.Format("2006-01-02")})

	frontMatter, err := yaml.Marshal(entity.doc)
	if err != nil {
		return nil, err
	}
	if err := validateEntityYAML(frontMatter); err != nil {
		return nil, err
	}
	_, body, ok := splitFrontMatter(entity.data)
	if !ok {
		return nil, fmt.Errorf("entity file has invalid YAML front matter")
	}
	result := make([]byte, 0, len(frontMatter)+len(body)+8)
	result = append(result, []byte("---\n")...)
	result = append(result, frontMatter...)
	result = append(result, []byte("---")...)
	result = append(result, body...)
	return result, nil
}

func splitFrontMatter(data []byte) ([]byte, []byte, bool) {
	text := strings.TrimPrefix(string(data), "\ufeff")
	if !strings.HasPrefix(text, "---\n") {
		return nil, nil, false
	}
	end := strings.Index(text[4:], "\n---")
	if end < 0 {
		return nil, nil, false
	}
	frontMatterEnd := 4 + end
	closingEnd := frontMatterEnd + len("\n---")
	return []byte(text[4:frontMatterEnd]), []byte(text[closingEnd:]), true
}

func mappingValue(mapping *yaml.Node, key string) *yaml.Node {
	if mapping == nil || mapping.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		if mapping.Content[i].Value == key {
			return mapping.Content[i+1]
		}
	}
	return nil
}

func setMappingValue(mapping *yaml.Node, key string, value *yaml.Node) {
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		if mapping.Content[i].Value == key {
			mapping.Content[i+1] = value
			return
		}
	}
	mapping.Content = append(mapping.Content,
		&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}, value)
}

func commitEntityUpdates(updates []relationshipUpdate, data [][]byte) ([]string, error) {
	tempPaths := make([]string, len(updates))
	for i, update := range updates {
		temp, err := os.CreateTemp(filepath.Dir(update.entity.path), ".entity-*.md")
		if err != nil {
			cleanupTempFiles(tempPaths)
			return nil, err
		}
		tempPaths[i] = temp.Name()
		info, statErr := os.Stat(update.entity.path)
		if statErr == nil {
			statErr = temp.Chmod(info.Mode().Perm())
		}
		if statErr == nil {
			_, statErr = temp.Write(data[i])
		}
		if statErr == nil {
			statErr = temp.Sync()
		}
		closeErr := temp.Close()
		if statErr != nil {
			cleanupTempFiles(tempPaths)
			return nil, statErr
		}
		if closeErr != nil {
			cleanupTempFiles(tempPaths)
			return nil, closeErr
		}
	}

	committed := 0
	for i, update := range updates {
		if err := os.Rename(tempPaths[i], update.entity.path); err != nil {
			var rollbackErr error
			for j := 0; j < committed; j++ {
				if restoreErr := atomicReplace(updates[j].entity.path, updates[j].entity.data); restoreErr != nil {
					rollbackErr = errors.Join(rollbackErr, restoreErr)
				}
			}
			cleanupTempFiles(tempPaths)
			if rollbackErr != nil {
				return nil, fmt.Errorf("commit relationship update: %w (rollback also failed: %v)", err, rollbackErr)
			}
			return nil, err
		}
		committed++
		tempPaths[i] = ""
	}
	ids := make([]string, len(updates))
	for i, update := range updates {
		ids[i] = update.id
	}
	return ids, nil
}

func atomicReplace(path string, data []byte) error {
	temp, err := os.CreateTemp(filepath.Dir(path), ".entity-rollback-*.md")
	if err != nil {
		return err
	}
	name := temp.Name()
	defer os.Remove(name)
	if info, statErr := os.Stat(path); statErr == nil {
		if err := temp.Chmod(info.Mode().Perm()); err != nil {
			temp.Close()
			return err
		}
	} else {
		temp.Close()
		return statErr
	}
	if _, err := temp.Write(data); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	return os.Rename(name, path)
}

func cleanupTempFiles(paths []string) {
	for _, path := range paths {
		if path != "" {
			_ = os.Remove(path)
		}
	}
}
