# 🎸 Elvis — Go Microservices Framework

[Español](README.es.md)

[![Go Version](https://img.shields.io/github/go-mod/go-version/celsiainternet/elvis?style=flat-square&logo=go)](https://golang.org)
[![Latest Release](https://img.shields.io/github/v/release/celsiainternet/elvis?style=flat-square&logo=github)](https://github.com/celsiainternet/elvis/releases)
[![Documentation](https://img.shields.io/badge/docs-godoc-blue?style=flat-square&logo=go)](https://pkg.go.dev/github.com/celsiainternet/elvis)

## 🚀 Installation

To start a project with Elvis, run these commands in a new folder:

```bash
go mod init github.com/<organizacion>/<proyecto>

go get github.com/celsiainternet/elvis@v1.1.336
go run github.com/celsiainternet/elvis/cmd/install
go run github.com/celsiainternet/elvis/cmd/create go
```

| Command                                           | What it does                                                                                                                                                                   |
| ------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `go mod init ...`                                 | Creates `go.mod`. The next two commands need it: they read the module path from it and stop if it does not exist.                                                              |
| `go get github.com/celsiainternet/elvis@v1.1.336` | Adds Elvis as a dependency and writes the `go.sum` entries the following `go run` commands need; without this step they fail with `missing go.sum entry`.                      |
| `go run .../cmd/install`                          | Prepares the project: runs `go mod tidy` when there are already Go packages and installs the agents framework (see the note below). It pins no versions of other dependencies. |
| `go run .../cmd/create go`                        | Opens an interactive menu to generate code: **Project** (full project), **Microservice**, **Modelo** (a `linq` model + CRUD in an existing package) or **Rpc**.                |

Requirements: **Go 1.23** or later and, to run the generated service, **PostgreSQL** (database), **Redis** (cache, JWT tokens and RPC registry) and **NATS** (events).

> Both `cmd/install` and the **Project** option of `cmd/create` install a framework for coding agents (Claude Code, Codex and compatible tools): they copy the guides to `.claude/guides/elvis/` and add a block to `CLAUDE.md` and `AGENTS.md` that references them. Running it again updates the guides to the installed Elvis version without touching the rest of those files. If the project uses jdb, `go run github.com/celsiainternet/jdb/cmd/install` adds its guide. See [`agentsguide/MARCO.md`](agentsguide/MARCO.md).

## 📚 Documentation

The full documentation (what it is, features, usage per package, configuration and development) lives in **[DOCUMENTATION.md](DOCUMENTATION.md)**.
