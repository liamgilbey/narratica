package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const manifestFileName = "narratica.yaml"

func createProject(projectName, authorName string) error {
	return createProjectAt(".", projectName, authorName, time.Now())
}

func createProjectAt(parentDir, projectName, authorName string, now time.Time) error {
	projectName = strings.TrimSpace(projectName)
	if projectName == "" {
		return fmt.Errorf("project name cannot be empty")
	}
	if projectName == "." || projectName == ".." || strings.ContainsAny(projectName, `/\\`) || filepath.VolumeName(projectName) != "" {
		return fmt.Errorf("project name must be a single directory name")
	}

	projectDir := filepath.Join(parentDir, projectName)
	if err := os.Mkdir(projectDir, 0o755); err != nil {
		if os.IsExist(err) {
			return fmt.Errorf("directory %q already exists", projectName)
		}
		return err
	}

	manifestPath := filepath.Join(projectDir, manifestFileName)
	if err := os.WriteFile(manifestPath, manifestYAML(projectName, authorName, now), 0o644); err != nil {
		_ = os.Remove(manifestPath)
		_ = os.Remove(projectDir)
		return err
	}

	return nil
}

func manifestYAML(projectName, authorName string, now time.Time) []byte {
	return []byte(fmt.Sprintf(
		"manifest_version: 1\nproject_name: %s\nauthor_name: %s\nwriting_start_date: %s\n",
		strconv.Quote(projectName),
		strconv.Quote(authorName),
		strconv.Quote(now.Format("2006-01-02")),
	))
}
