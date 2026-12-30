package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v5"
	"gopkg.in/yaml.v3"
)

// ValidateProject checks a Narratica project's manifest and every Markdown
// entity under graph against the embedded schemas and its type template.
// It returns all validation issues together so callers can fix them at once.
func ValidateProject(projectDir string) []error {
	var issues []error
	manifestPath := filepath.Join(projectDir, manifestFileName)
	manifestData, err := os.ReadFile(manifestPath)
	if err != nil {
		return []error{fmt.Errorf("read manifest %s: %w", manifestPath, err)}
	}
	if err := validateYAMLAgainstSchema(manifestData, "schemas/manifest.schema.json", "manifest"); err != nil {
		issues = append(issues, err)
	}

	graphDir := filepath.Join(projectDir, "graph")
	if _, err := os.Stat(graphDir); os.IsNotExist(err) {
		return issues
	} else if err != nil {
		return append(issues, fmt.Errorf("inspect graph directory: %w", err))
	}
	seen := make(map[string]string)
	err = filepath.WalkDir(graphDir, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".md" || entry.Name() == "template.md" {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			issues = append(issues, fmt.Errorf("read entity %s: %w", path, err))
			return nil
		}
		frontMatter, ok := extractFrontMatter(data)
		if !ok {
			issues = append(issues, fmt.Errorf("%s: missing or unterminated YAML front matter", path))
			return nil
		}
		if err := validateEntityYAML(frontMatter); err != nil {
			issues = append(issues, fmt.Errorf("%s: %w", path, err))
			return nil
		}
		var record struct {
			ID   string `yaml:"id"`
			Type string `yaml:"type"`
			Name string `yaml:"name"`
		}
		if err := yaml.Unmarshal(frontMatter, &record); err != nil {
			return nil
		}
		if prior, exists := seen[record.ID]; exists {
			issues = append(issues, fmt.Errorf("%s: duplicate entity ID %q also used by %s", path, record.ID, prior))
		} else {
			seen[record.ID] = path
		}
		if err := validateEntityTemplate(path, data, record.Type, record.Name); err != nil {
			issues = append(issues, err)
		}
		return nil
	})
	if err != nil {
		issues = append(issues, fmt.Errorf("scan graph directory: %w", err))
	}
	return issues
}

func validateEntityTemplate(path string, data []byte, entityType, name string) error {
	typeDir := filepath.Dir(path)
	if filepath.Base(typeDir) != entityType {
		return fmt.Errorf("%s: entity type %q does not match directory %q", path, entityType, filepath.Base(typeDir))
	}
	templateData, err := os.ReadFile(filepath.Join(typeDir, "template.md"))
	if err != nil {
		return fmt.Errorf("%s: read template for type %q: %w", path, entityType, err)
	}
	text := strings.TrimPrefix(string(data), "\ufeff")
	marker := strings.Index(text[4:], "\n---")
	if marker < 0 {
		return fmt.Errorf("%s: missing or unterminated YAML front matter", path)
	}
	body := strings.TrimSpace(text[4+marker+len("\n---"):])
	want := "# " + name
	if template := strings.TrimSpace(string(templateData)); template != "" {
		want += "\n\n" + template
	}
	if body != want {
		return fmt.Errorf("%s: body does not match template for type %q", path, entityType)
	}
	return nil
}

func validateYAMLAgainstSchema(data []byte, schemaPath, label string) error {
	var document any
	if err := yaml.Unmarshal(data, &document); err != nil {
		return fmt.Errorf("invalid %s YAML: %w", label, err)
	}
	jsonData, err := json.Marshal(document)
	if err != nil {
		return fmt.Errorf("convert %s to JSON: %w", label, err)
	}
	var instance any
	if err := json.Unmarshal(jsonData, &instance); err != nil {
		return fmt.Errorf("convert %s to JSON: %w", label, err)
	}
	schemaBytes, err := entitySchemaFS.ReadFile(schemaPath)
	if err != nil {
		return err
	}
	compiler := jsonschema.NewCompiler()
	compiler.AssertFormat = true
	resourceName := filepath.Base(schemaPath)
	if err := compiler.AddResource(resourceName, bytes.NewReader(schemaBytes)); err != nil {
		return err
	}
	schema, err := compiler.Compile(resourceName)
	if err != nil {
		return fmt.Errorf("compile %s schema: %w", label, err)
	}
	if err := schema.Validate(instance); err != nil {
		return fmt.Errorf("%s does not match schema: %w", label, err)
	}
	return nil
}
