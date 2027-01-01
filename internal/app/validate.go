package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v5"
	"gopkg.in/yaml.v3"
)

// ValidationReport contains successful checks and validation issues.
type ValidationReport struct {
	Passed []string
	Issues []error
}

// ValidateProject checks the manifest and all Markdown entities in a project.
func ValidateProject(projectDir string) []error {
	return ValidateProjectReport(projectDir).Issues
}

// ValidateProjectReport performs project validation and records each check,
// allowing callers to display successful checks in verbose output.
func ValidateProjectReport(projectDir string) ValidationReport {
	var report ValidationReport
	manifestPath := filepath.Join(projectDir, manifestFileName)
	manifestData, err := os.ReadFile(manifestPath)
	if err != nil {
		report.Issues = append(report.Issues, fmt.Errorf("read manifest %s: %w", manifestPath, err))
		return report
	}
	if err := validateYAMLAgainstSchema(manifestData, "schemas/manifest.schema.json", "manifest"); err != nil {
		report.Issues = append(report.Issues, err)
	} else {
		report.Passed = append(report.Passed, "manifest matches schema")
	}

	graphDir := filepath.Join(projectDir, "graph")
	if _, err := os.Stat(graphDir); os.IsNotExist(err) {
		return report
	} else if err != nil {
		report.Issues = append(report.Issues, fmt.Errorf("inspect graph directory: %w", err))
		return report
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
			report.Issues = append(report.Issues, fmt.Errorf("read entity %s: %w", path, err))
			return nil
		}
		frontMatter, ok := extractFrontMatter(data)
		if !ok {
			report.Issues = append(report.Issues, fmt.Errorf("%s: missing or unterminated YAML front matter", path))
			return nil
		}
		if err := validateEntityYAML(frontMatter); err != nil {
			report.Issues = append(report.Issues, fmt.Errorf("%s: %w", path, err))
			return nil
		}
		report.Passed = append(report.Passed, fmt.Sprintf("%s: entity matches schema", path))
		var record struct {
			ID   string `yaml:"id"`
			Type string `yaml:"type"`
			Name string `yaml:"name"`
		}
		if err := yaml.Unmarshal(frontMatter, &record); err != nil {
			return nil
		}
		if prior, exists := seen[record.ID]; exists {
			report.Issues = append(report.Issues, fmt.Errorf("%s: duplicate entity ID %q also used by %s", path, record.ID, prior))
		} else {
			seen[record.ID] = path
			report.Passed = append(report.Passed, fmt.Sprintf("%s: ID %q is unique", path, record.ID))
		}
		if err := validateEntityTemplate(path, data, record.Type, record.Name); err != nil {
			report.Issues = append(report.Issues, err)
		} else {
			report.Passed = append(report.Passed, fmt.Sprintf("%s: matches %s template", path, record.Type))
		}
		return nil
	})
	if err != nil {
		report.Issues = append(report.Issues, fmt.Errorf("scan graph directory: %w", err))
	}
	return report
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
	if !strings.HasPrefix(body, "# "+name+"\n") {
		return fmt.Errorf("%s: body must start with title %q", path, name)
	}
	entityHeaders := markdownHeaders(body)
	templateHeaders := markdownHeaders(string(templateData))
	entityHeaderIndex := 0
	for _, templateHeader := range templateHeaders {
		for entityHeaderIndex < len(entityHeaders) && entityHeaders[entityHeaderIndex] != templateHeader {
			entityHeaderIndex++
		}
		if entityHeaderIndex == len(entityHeaders) {
			return fmt.Errorf("%s: missing template heading %q for type %q", path, templateHeader.text, entityType)
		}
		entityHeaderIndex++
	}
	return nil
}

type markdownHeader struct {
	level int
	text  string
}

var atxHeaderPattern = regexp.MustCompile(`^ {0,3}(#{1,6})(?:[ \t]+|$)(.*?)[ \t]*#*[ \t]*$`)

func markdownHeaders(markdown string) []markdownHeader {
	var headers []markdownHeader
	for _, line := range strings.Split(markdown, "\n") {
		match := atxHeaderPattern.FindStringSubmatch(strings.TrimSuffix(line, "\r"))
		if match == nil {
			continue
		}
		headers = append(headers, markdownHeader{level: len(match[1]), text: strings.TrimSpace(match[2])})
	}
	return headers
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
