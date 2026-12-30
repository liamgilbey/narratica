package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/liamgilbey/narratica/internal/app"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	workingDir := "."
	if len(args) > 0 && (args[0] == "-C" || args[0] == "--working-dir") {
		if len(args) < 2 {
			fmt.Fprintln(stderr, "-C/--working-dir requires a directory")
			return 2
		}
		workingDir = args[1]
		args = args[2:]
	} else if len(args) > 0 && strings.HasPrefix(args[0], "--working-dir=") {
		workingDir = strings.TrimPrefix(args[0], "--working-dir=")
		args = args[1:]
	}
	if workingDir == "" {
		fmt.Fprintln(stderr, "working directory cannot be empty")
		return 2
	}

	if len(args) == 0 || args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		printUsage(stdout)
		return 0
	}

	switch args[0] {
	case "new":
		return runNew(args[1:], workingDir, stdout, stderr)
	case "entity":
		return runEntity(args[1:], workingDir, stdout, stderr)
	default:
		fmt.Fprintf(stderr, "unknown command %q\n\n", args[0])
		printUsage(stderr)
		return 2
	}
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
	path, id, err := app.CreateEntity(projectDir, *typeName, *name, time.Now())
	if err != nil {
		fmt.Fprintf(stderr, "could not create entity: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "Created %s (%s) at %s\n", *name, id, path)
	return 0
}

func runNew(args []string, workingDir string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("new", flag.ContinueOnError)
	flags.SetOutput(stderr)
	author := flags.String("author", "", "author name to record in the project manifest")
	flags.Usage = func() {
		fmt.Fprintln(stderr, "Usage: narratica new [--author NAME] <project-name>")
		fmt.Fprintln(stderr, "Create a project directory and its narratica.yaml manifest.")
		flags.PrintDefaults()
	}

	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}

	remaining := flags.Args()
	if len(remaining) != 1 {
		flags.Usage()
		return 2
	}

	projectName := strings.TrimSpace(remaining[0])
	if err := app.CreateAt(workingDir, projectName, *author, time.Now()); err != nil {
		fmt.Fprintf(stderr, "could not create project: %v\n", err)
		return 1
	}

	fmt.Fprintf(stdout, "Created narratica project %q in %s\n", projectName, filepath.Join(workingDir, projectName))
	return 0
}

func printUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage: narratica <command> [options]")
	fmt.Fprintln(w, "Global option: -C, --working-dir DIR  Run relative to DIR")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Commands:")
	fmt.Fprintln(w, "  new   Create a project directory and manifest")
	fmt.Fprintln(w, "  entity Create a graph entity Markdown file")
	fmt.Fprintln(w, "  help  Show this help")
}
