# narratica

A structured knowledge-graph framework for modelling, validating and visualising fictional worlds and narratives.

## Installing go

This is a project based on [go](https://go.dev/), the easiest way to get started is to follow the official [download instructions](https://go.dev/doc/install).

## Create a project

Build the CLI from the repository:

```sh
go build -o narratica ./cmd/narratica
```

Create a project by providing its name. The name is used as the new directory name, and the directory contains a `narratica.yaml` manifest:

```sh
./narratica new --author "Alex Writer" "The Glass Kingdom"
```

The author is optional. When omitted, `author_name` is written as an empty string. The manifest records the writing start date as the date the project is created:

```yaml
manifest_version: 1
project_name: "The Glass Kingdom"
author_name: "Alex Writer"
writing_start_date: "2026-12-31"
```

The presence of `narratica.yaml` identifies a Narratica project.

Validate a project from any directory by supplying its path:

```sh
narratica validate --working_dir ~/novels/the-glass-kingdom
```

`--working-dir` is also accepted; the global `-C DIR` option can set the working directory for any command.

To add Narratica to an existing directory, run `narratica init` from that directory (or use `-C DIR`). Existing entities under `graph/` are indexed when the manifest is created:

```sh
narratica -C ~/novels/old-project init --author "Alex Writer"
```

If the entity index gets out of sync, rebuild it from the Markdown front matter:

```sh
narratica -C ~/novels/old-project manifest rebuild
```

Rebuilding keeps the project's other manifest fields and replaces its `entities` index with the files found under `graph/`.

## Create a graph entity

Create an entity by setting the working directory to the Narratica project root:

```sh
narratica --working-dir ~/novels/the-glass-kingdom entity new --type identity --name "David"
```

Use `-C DIR` as a shorter alias. The same option sets the parent directory for `new`:

```sh
narratica -C ~/novels new "The Glass Kingdom"
```

Narratica assigns the next ID for that entity type by reading existing Markdown front matter, then creates a schema-validated file such as `graph/identity/david.md`. New entities start with `exploratory` status, today's creation and update dates, empty relationships and attributes, and sections for writing notes. The entity schema is embedded from `internal/app/schemas/`.

Each type directory has a `template.md` for the Markdown body. Narratica creates it with the default headings the first time an entity of that type is added. Edit `graph/<type>/template.md` to change the body used for future entities; Narratica prepends the entity title automatically. Existing entity files are not changed.

Every created entity is also indexed in the project's `narratica.yaml` under `entities.<type>`. Each type gets its own array of entries containing the ID, type, name, and project-relative Markdown path. Narratica creates a type section the first time it is needed.

Entity types are flexible lowercase alphanumeric slugs starting with a letter. The selected type is stored as-is in front matter, used as the graph subdirectory, and prefixes its auto-incremented IDs. For example, `--type identities` creates `graph/identities/david.md` with an ID such as `identities-001`.


## Define a relationship

Relationships connect entities by their IDs. They are directed by default:

```sh
narratica -C ~/novels/the-glass-kingdom entity relationship add \
  --from identity-001 --to event-001 --type participates_in
```

Add `--bidirectional` to create a reciprocal relationship as well. Each direction gets its own unique relationship ID. Narratica checks that both entities exist and rejects an already existing relationship of the same type between the same entities.


## Repository layout

- `cmd/narratica/` contains the CLI entry point.
- `internal/app/` contains project and entity operations plus schema loading; JSON schemas live in `internal/app/schemas/`.
- `internal/app/app_test.go` covers project and entity behavior.

Keep command startup and argument handling in `cmd/`; put application logic and supporting packages under `internal/`. Add focused packages there as the domain grows.
