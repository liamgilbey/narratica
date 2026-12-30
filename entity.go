package main

import (
	"bytes"
	"embed"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/santhosh-tekuri/jsonschema/v5"
	"gopkg.in/yaml.v3"
)

//go:embed entity.schema.json
var entitySchemaFS embed.FS

var entityIDPattern = regexp.MustCompile(`^([a-z][a-z0-9]*)-([0-9]+)$`)
var entityTypePattern = regexp.MustCompile(`^[a-z][a-z0-9]*$`)
const defaultEntityTemplate = `## Overview

## Personality

## Background

## Memories

## Relationships

## Motivations

## Internal conflicts

## Open questions
`

type entityFrontMatter struct {
	ID            string         `yaml:"id"`
	Type          string         `yaml:"type"`
	Name          string         `yaml:"name"`
	Status        string         `yaml:"status"`
	Metadata      entityMetadata `yaml:"metadata"`
	Relationships []any          `yaml:"relationships"`
	Attributes    map[string]any `yaml:"attributes"`
}

type entityMetadata struct {
	CreatedAt string `yaml:"created_at"`
	UpdatedAt string `yaml:"updated_at"`
}

func runEntity(args []string, projectDir string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] != "new" {
		fmt.Fprintln(stderr, "Usage: narratica entity new --type TYPE --name NAME")
		return 2
	}
	flags := flag.NewFlagSet("entity new", flag.ContinueOnError)
	flags.SetOutput(stderr)
	typeName := flags.String("type", "", "entity type")
	name := flags.String("name", "", "entity name")
	if err := flags.Parse(args[1:]); err != nil {
		return 2
	}
	if *typeName == "" || *name == "" || len(flags.Args()) != 0 {
		fmt.Fprintln(stderr, "Usage: narratica entity new --type TYPE --name NAME")
		return 2
	}
	path, id, err := createEntity(projectDir, *typeName, *name, time.Now())
	if err != nil {
		fmt.Fprintf(stderr, "could not create entity: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "Created %s (%s) at %s\n", *name, id, path)
	return 0
}

func createEntity(projectDir, entityType, name string, now time.Time) (string, string, error) {
	if _, err := os.Stat(filepath.Join(projectDir, manifestFileName)); err != nil {
		return "", "", fmt.Errorf("%q is not a narratica project (missing %s)", projectDir, manifestFileName)
	}
	name = strings.TrimSpace(name)
	slug := entitySlug(name)
	if slug == "" || len(name) > 200 {
		return "", "", fmt.Errorf("name must contain letters or digits and be at most 200 characters")
	}
	if !validEntityType(entityType) {
		return "", "", fmt.Errorf("unsupported entity type %q", entityType)
	}
	if slug == "template" {
		return "", "", fmt.Errorf("%q is reserved for the entity type template", name)
	}
	graphDir := filepath.Join(projectDir, "graph", entityType)
	if err := os.MkdirAll(graphDir, 0o755); err != nil {
		return "", "", err
	}
	template, err := loadEntityTemplate(graphDir)
	if err != nil {
		return "", "", err
	}
	id, err := nextEntityID(graphDir, entityType)
	if err != nil {
		return "", "", err
	}
	date := now.Format("2006-01-02")
	fm := entityFrontMatter{
		ID: id, Type: entityType, Name: name, Status: "exploratory",
		Metadata: entityMetadata{CreatedAt: date, UpdatedAt: date},
		Relationships: []any{}, Attributes: map[string]any{},
	}
	yamlData, err := yaml.Marshal(fm)
	if err != nil {
		return "", "", err
	}
	if err := validateEntityYAML(yamlData); err != nil {
		return "", "", err
	}
	body := strings.TrimSpace(template)
	if body != "" {
		body = "\n\n" + body
	}
	content := fmt.Sprintf("---\n%s---\n\n# %s%s\n", yamlData, name, body)
	path := filepath.Join(graphDir, slug+".md")
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return "", "", err
	}
	if _, err = io.WriteString(file, content); err != nil {
		file.Close()
		os.Remove(path)
		return "", "", err
	}
	if err = file.Close(); err != nil {
		os.Remove(path)
		return "", "", err
	}
	return path, id, nil
}

func loadEntityTemplate(graphDir string) (string, error) {
	path := filepath.Join(graphDir, "template.md")
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err == nil {
		if _, writeErr := io.WriteString(file, defaultEntityTemplate); writeErr != nil {
			file.Close()
			os.Remove(path)
			return "", writeErr
		}
		if closeErr := file.Close(); closeErr != nil {
			os.Remove(path)
			return "", closeErr
		}
		return defaultEntityTemplate, nil
	}
	if !os.IsExist(err) {
		return "", err
	}
	content, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return string(content), nil
}

func validateEntityYAML(data []byte) error {
	var document any
	if err := yaml.Unmarshal(data, &document); err != nil {
		return fmt.Errorf("invalid entity front matter: %w", err)
	}
	jsonData, err := json.Marshal(document)
	if err != nil {
		return err
	}
	var instance any
	if err := json.Unmarshal(jsonData, &instance); err != nil {
		return err
	}
	schemaBytes, err := entitySchemaFS.ReadFile("entity.schema.json")
	if err != nil {
		return err
	}
	compiler := jsonschema.NewCompiler()
	compiler.AssertFormat = true
	if err := compiler.AddResource("entity.schema.json", bytes.NewReader(schemaBytes)); err != nil {
		return err
	}
	schema, err := compiler.Compile("entity.schema.json")
	if err != nil {
		return fmt.Errorf("compile entity schema: %w", err)
	}
	if err := schema.Validate(instance); err != nil {
		return fmt.Errorf("entity front matter does not match schema: %w", err)
	}
	return nil
}

func nextEntityID(dir, entityType string) (string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	maxID := 0
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".md" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			return "", err
		}
		frontMatter, ok := extractFrontMatter(data)
		if !ok {
			continue
		}
		var record struct { ID string `yaml:"id"` }
		if yaml.Unmarshal(frontMatter, &record) != nil {
			continue
		}
		parts := entityIDPattern.FindStringSubmatch(record.ID)
		if len(parts) != 3 || parts[1] != entityType {
			continue
		}
		n, err := strconv.Atoi(parts[2])
		if err == nil && n > maxID {
			maxID = n
		}
	}
	return fmt.Sprintf("%s-%03d", entityType, maxID+1), nil
}

func extractFrontMatter(data []byte) ([]byte, bool) {
	text := strings.TrimPrefix(string(data), "\ufeff")
	if !strings.HasPrefix(text, "---\n") {
		return nil, false
	}
	end := strings.Index(text[4:], "\n---")
	if end < 0 {
		return nil, false
	}
	return []byte(text[4 : 4+end]), true
}

func entitySlug(name string) string {
	var b strings.Builder
	lastDash := true
	for _, r := range strings.ToLower(name) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
			lastDash = false
		} else if !lastDash {
			b.WriteByte('-')
			lastDash = true
		}
	}
	return strings.Trim(b.String(), "-")
}

func validEntityType(value string) bool {
	return entityTypePattern.MatchString(value)
}

