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
	if len(args) > 0 && (args[0] == "-C" || args[0] == "--working-dir" || args[0] == "--working_dir") {
		if len(args) < 2 {
			fmt.Fprintln(stderr, "-C/--working-dir/--working_dir requires a directory")
			return 2
		}
		workingDir = args[1]
		args = args[2:]
	} else if len(args) > 0 && (strings.HasPrefix(args[0], "--working-dir=") || strings.HasPrefix(args[0], "--working_dir=")) {
		workingDir = strings.SplitN(args[0], "=", 2)[1]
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
	case "init":
		return runInit(args[1:], workingDir, stdout, stderr)
	case "manifest":
		return runManifest(args[1:], workingDir, stdout, stderr)
	case "entity":
		return runEntity(args[1:], workingDir, stdout, stderr)
	case "validate":
		flags := flag.NewFlagSet("validate", flag.ContinueOnError)
		flags.SetOutput(stderr)
		verbose := flags.Bool("verbose", false, "show every successful validation check")
		flags.BoolVar(verbose, "v", false, "show every successful validation check")
		addWorkingDirFlags(flags, &workingDir, "directory of the Narratica project to validate")
		if err := flags.Parse(args[1:]); err != nil {
			return 2
		}
		if len(flags.Args()) != 0 {
			fmt.Fprintln(stderr, "Usage: narratica validate [--working-dir DIR|--working_dir DIR] [--verbose|-v]")
			return 2
		}
		report := app.ValidateProjectReport(workingDir)
		if *verbose {
			for _, check := range report.Passed {
				fmt.Fprintf(stdout, "%s %s\n", validationMark("✓", "32", stdout), check)
			}
		}
		fmt.Fprintf(stdout, "Summary: %s %d passed, %s %d failed\n",
			validationMark("✓", "32", stdout), len(report.Passed),
			validationMark("✗", "31", stdout), len(report.Issues))
		if len(report.Issues) > 0 {
			for _, issue := range report.Issues {
				fmt.Fprintf(stderr, "%s %v\n", validationMark("✗", "31", stderr), issue)
			}
			return 1
		}
		fmt.Fprintf(stdout, "%s Project is valid\n", validationMark("✓", "32", stdout))
		return 0
	default:
		fmt.Fprintf(stderr, "unknown command %q\n\n", args[0])
		printUsage(stderr)
		return 2
	}
}

func validationMark(mark, color string, output io.Writer) string {
	if !supportsColor(output) {
		return mark
	}
	return "\x1b[" + color + "m" + mark + "\x1b[0m"
}

func supportsColor(output io.Writer) bool {
	if os.Getenv("NO_COLOR") != "" || os.Getenv("TERM") == "dumb" {
		return false
	}
	file, ok := output.(*os.File)
	if !ok {
		return false
	}
	info, err := file.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

func runEntity(args []string, projectDir string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "Usage: narratica entity <new|relationship>")
		return 2
	}
	if args[0] == "relationship" {
		return runRelationship(args[1:], projectDir, stdout, stderr)
	}
	if args[0] != "new" {
		fmt.Fprintln(stderr, "Usage: narratica entity new --type TYPE --name NAME [--working-dir DIR]")
		return 2
	}
	flags := flag.NewFlagSet("entity new", flag.ContinueOnError)
	flags.SetOutput(stderr)
	typeName := flags.String("type", "", "entity type")
	name := flags.String("name", "", "entity name")
	addWorkingDirFlags(flags, &projectDir, "project directory")
	if err := flags.Parse(args[1:]); err != nil {
		return 2
	}
	if *typeName == "" || *name == "" || len(flags.Args()) != 0 {
		fmt.Fprintln(stderr, "Usage: narratica entity new --type TYPE --name NAME [--working-dir DIR]")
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

func runRelationship(args []string, projectDir string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] != "add" {
		fmt.Fprintln(stderr, "Usage: narratica entity relationship add --from ID --to ID --type TYPE [--bidirectional] [--working-dir DIR]")
		return 2
	}
	flags := flag.NewFlagSet("entity relationship add", flag.ContinueOnError)
	flags.SetOutput(stderr)
	sourceID := flags.String("from", "", "source entity ID")
	targetID := flags.String("to", "", "target entity ID")
	relationshipType := flags.String("type", "", "relationship type")
	bidirectional := flags.Bool("bidirectional", false, "also add the reciprocal relationship")
	addWorkingDirFlags(flags, &projectDir, "project directory")
	if err := flags.Parse(args[1:]); err != nil {
		return 2
	}
	if *sourceID == "" || *targetID == "" || *relationshipType == "" || len(flags.Args()) != 0 {
		fmt.Fprintln(stderr, "Usage: narratica entity relationship add --from ID --to ID --type TYPE [--bidirectional] [--working-dir DIR]")
		return 2
	}
	ids, err := app.CreateRelationship(projectDir, *sourceID, *targetID, *relationshipType, *bidirectional, time.Now())
	if err != nil {
		fmt.Fprintf(stderr, "could not create relationship: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "Created relationship %s from %s to %s\n", ids[0], *sourceID, *targetID)
	if len(ids) == 2 {
		fmt.Fprintf(stdout, "Created reciprocal relationship %s from %s to %s\n", ids[1], *targetID, *sourceID)
	}
	return 0
}

func runNew(args []string, workingDir string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("new", flag.ContinueOnError)
	flags.SetOutput(stderr)
	author := flags.String("author", "", "author name to record in the project manifest")
	addWorkingDirFlags(flags, &workingDir, "parent directory for the new project")
	flags.Usage = func() {
		fmt.Fprintln(stderr, "Usage: narratica new [--author NAME] [--working-dir DIR] <project-name>")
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

func runInit(args []string, projectDir string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("init", flag.ContinueOnError)
	flags.SetOutput(stderr)
	author := flags.String("author", "", "author name to record in the project manifest")
	addWorkingDirFlags(flags, &projectDir, "directory to initialize as a Narratica project")
	if err := flags.Parse(args); err != nil { return 2 }
	if len(flags.Args()) != 0 {
		fmt.Fprintln(stderr, "Usage: narratica init [--author NAME] [--working-dir DIR]")
		return 2
	}
	if err := app.InitializeProject(projectDir, *author, time.Now()); err != nil {
		fmt.Fprintf(stderr, "could not initialize project: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "Initialized narratica project in %s\n", projectDir)
	return 0
}

func runManifest(args []string, projectDir string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] != "rebuild" {
		fmt.Fprintln(stderr, "Usage: narratica manifest rebuild")
		return 2
	}
	flags := flag.NewFlagSet("manifest rebuild", flag.ContinueOnError)
	flags.SetOutput(stderr)
	addWorkingDirFlags(flags, &projectDir, "project directory")
	if err := flags.Parse(args[1:]); err != nil {
		return 2
	}
	if len(flags.Args()) != 0 {
		fmt.Fprintln(stderr, "Usage: narratica manifest rebuild [--working-dir DIR]")
		return 2
	}
	if err := app.RebuildManifest(projectDir); err != nil {
		fmt.Fprintf(stderr, "could not rebuild manifest: %v\n", err)
		return 1
	}
	fmt.Fprintln(stdout, "Rebuilt entity index in narratica.yaml")
	return 0
}

func addWorkingDirFlags(flags *flag.FlagSet, dir *string, usage string) {
	flags.StringVar(dir, "working-dir", *dir, usage)
	flags.StringVar(dir, "working_dir", *dir, usage)
}

func printUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage: narratica <command> [options]")
	fmt.Fprintln(w, "Global option: -C, --working-dir DIR  Run relative to DIR")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Commands:")
	fmt.Fprintln(w, "  new   Create a project directory and manifest")
	fmt.Fprintln(w, "  init  Initialize the current directory as a Narratica project")
	fmt.Fprintln(w, "  entity Create graph entities and relationships")
	fmt.Fprintln(w, "  manifest rebuild  Rebuild the manifest entity index")
	fmt.Fprintln(w, "  validate [--verbose] Validate the manifest and entities")
	fmt.Fprintln(w, "  help  Show this help")
}
