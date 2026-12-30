package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		printUsage(stdout)
		return 0
	}

	switch args[0] {
	case "new":
		return runNew(args[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "unknown command %q\n\n", args[0])
		printUsage(stderr)
		return 2
	}
}

func runNew(args []string, stdout, stderr io.Writer) int {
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
	if err := createProject(projectName, *author); err != nil {
		fmt.Fprintf(stderr, "could not create project: %v\n", err)
		return 1
	}

	fmt.Fprintf(stdout, "Created narratica project %q in %s\n", projectName, projectName)
	return 0
}

func printUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage: narratica <command> [options]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Commands:")
	fmt.Fprintln(w, "  new   Create a project directory and manifest")
	fmt.Fprintln(w, "  help  Show this help")
}
