# narratica

A structured knowledge-graph framework for modelling, validating and visualising fictional worlds and narratives.

## Installing go

This is a project based on [go](https://go.dev/), the easiest way to get started is to follow the official [download instructions](https://go.dev/doc/install).

## Create a project

Build the CLI from the repository:

```sh
go build -o narratica .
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
