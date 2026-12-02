# 🎸 Elvis — Framework para Microservicios en Go

[English](README.md)

[![Go Version](https://img.shields.io/github/go-mod/go-version/celsiainternet/elvis?style=flat-square&logo=go)](https://golang.org)
[![Latest Release](https://img.shields.io/github/v/release/celsiainternet/elvis?style=flat-square&logo=github)](https://github.com/celsiainternet/elvis/releases)
[![Documentation](https://img.shields.io/badge/docs-godoc-blue?style=flat-square&logo=go)](https://pkg.go.dev/github.com/celsiainternet/elvis)

## 🚀 Instalación

Para empezar un proyecto con Elvis, ejecuta estos comandos en una carpeta nueva:

```bash
go mod init github.com/<organizacion>/<proyecto>

go get github.com/celsiainternet/elvis@v1.1.335
go run github.com/celsiainternet/elvis/cmd/install
go run github.com/celsiainternet/elvis/cmd/create go
```

| Comando                                           | Qué hace                                                                                                                                                                     |
| ------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `go mod init ...`                                 | Crea el `go.mod`. Los dos comandos siguientes lo necesitan: toman de ahí la ruta del módulo y se detienen si no existe.                                                      |
| `go get github.com/celsiainternet/elvis@v1.1.335` | Agrega Elvis como dependencia y deja en `go.sum` las entradas que necesitan los `go run` siguientes; sin este paso fallan con `missing go.sum entry`.                        |
| `go run .../cmd/install`                          | Prepara el proyecto: ejecuta `go mod tidy` si ya hay paquetes Go e instala el marco de trabajo para agentes (ver la nota de abajo). No fija versiones de otras dependencias. |
| `go run .../cmd/create go`                        | Abre un menú interactivo para generar código: **Project** (proyecto completo), **Microservice**, **Modelo** (modelo `linq` + CRUD en un paquete existente) o **Rpc**.        |

Requisitos: **Go 1.23** o superior y, para correr el servicio generado, **PostgreSQL** (base de datos), **Redis** (caché, tokens JWT y registro de RPC) y **NATS** (eventos).

> Tanto `cmd/install` como la opción **Project** de `cmd/create` instalan un marco de trabajo para agentes (Claude Code, Codex y compatibles): copian las guías en `.claude/guides/elvis/` y agregan un bloque en `CLAUDE.md` y `AGENTS.md` que las referencia. Volver a ejecutarlo actualiza las guías a la versión instalada de Elvis sin tocar el resto de esos archivos. Si el proyecto usa jdb, `go run github.com/celsiainternet/jdb/cmd/install` agrega su guía. Ver [`agentsguide/MARCO.md`](agentsguide/MARCO.md).

## 📚 Documentación

La documentación completa (qué es, funcionalidades, uso por paquete, configuración y desarrollo) está en **[DOCUMENTATION.es.md](DOCUMENTATION.es.md)**.
