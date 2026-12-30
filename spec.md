# spec — elvis

## Objetivo

Librería Go (`github.com/celsiainternet/elvis`) con las primitivas de infraestructura de los microservicios de Celsia Internet: tipos comunes, base de datos y ORM, caché, eventos, autenticación, router HTTP, RPC entre servicios y envíos, más un generador de proyectos y un marco de trabajo para agentes. La consumen casi todos los servicios Go del workspace; dentro del `go.work` compilan contra esta copia y fuera de él contra el último tag (`v1.1.337`).

## Arquitectura y estado por capa

| Capa | Paquetes | Estado |
|------|----------|--------|
| Tipos y utilidades | `et`, `envar`, `strs`, `utility`, `msg`, `timezone`, `file` | Compila; sin pruebas propias; los usan todos los servicios. |
| Datos | `jdb`, `linq`, `jquery` | Compila; `linq/jsql_test.go` pasa; `jquery/test` tiene una prueba que falla; el resto sin pruebas. |
| Caché y eventos | `cache`, `mem`, `event`, `console`, `logs` | Compila; `event/error_test.go` pasa; sin pruebas contra Redis o NATS. |
| HTTP y auth | `router`, `response`, `middleware`, `claim`, `request`, `bff` | Compila; `request/request_test.go` cubre el `Content-Type` por defecto; `router/static_test.go` y `bff/bff_test.go` pasan (F-166, sin commit ni tag). |
| RPC y envíos | `jrpc`, `service` | Compila; `service/send_test.go` pasa con un servidor net/rpc de prueba; el envío por RPC (F-37) no está en ningún tag. |
| Orquestación | `resilience`, `workflow`, `instances`, `crontab`, `queue` | Compila; solo `queue` tiene un ejemplo. |
| Generador y agentes | `create/v1`, `cmd/create`, `cmd/install`, `agentsguide` | `create/v1/model_test.go` pasa (plantillas válidas y con `gofmt`). |
| Publicación | `version.sh` | `bash -n` pasa; no se ejecutó. |

## Requisitos

| ID | Descripción | Peso | Estado |
|----|-------------|------|--------|
| B1 | Tipos `et` (`Json`, `Item`, `Items`, `List`, `Any`) con accesores tipados | 2 | 0.5 |
| B2 | `jdb`: conexión a PostgreSQL, MySQL y Oracle desde variables de entorno y tablas core (series, records, recycling) | 3 | 0.5 |
| B3 | `linq`: modelos, atributos JSONB, referencias, triggers y CRUD fluido | 3 | 0.5 |
| B4 | `linq.RunQuery`: contrato jsql validado (wheres, selects, order_by, search, paginación) y publicado desde `v1.1.324` | 3 | 1 |
| B5 | `jquery`: `et.Json` a `SELECT` con dialecto intercambiable | 2 | 0.5 |
| C1 | `cache` (Redis, pub/sub) y `mem` (memoria con TTL) | 2 | 0.5 |
| C2 | `event`: eventos locales y por NATS (`Subscribe`, `Queue`, `Stack` con re-registro) y `Work`/`WorkState` | 3 | 0.5 |
| C3 | `event.Error`: reporte validado al registro central de errores | 1 | 1 |
| C4 | `jrpc`: RPC TCP con registro en Redis, llamadas tipadas y `PIPE_HOST` | 3 | 0.5 |
| C5 | `service`: envíos y OTP por RPC con respaldo a `event.Work` (F-37) | 2 | 0.5 |
| H1 | `router`: rutas públicas, protegidas y con permisos publicadas en el API Gateway | 2 | 0.5 |
| H2 | `response`: helpers de respuesta y `Stream` | 1 | 0.5 |
| H3 | `claim` + `middleware`: JWT en Redis, autenticación, autorización, efímeros, CORS, logger, request id, recover | 3 | 0.5 |
| H4 | `request`: verbos, TLS, timeout, JSON, formulario y `multipart/form-data` | 2 | 0.5 |
| H5 | `request`: el timeout cancela la petición en curso (`context.WithTimeout`) | 1 | 0 |
| H6 | `router`: rutas static de frontends con `PushStatic`/`StaticId`/`RemoveStatic` y los eventos V_1 de et/router (`event:apigateway:set|remove|reset:router`) (F-166) | 1 | 0.5 |
| H7 | `bff`: Backend for Frontend (SPA embebida, sesión `__Host-sid` en Redis, CSRF, Origin/Sec-Fetch-Site, límites por sesión e IP, CSP con nonce, proxy con token de servicio e `Inject`, config en runtime, registro en el apigateway) (F-166) | 3 | 0.5 |
| S1 | `secret`: AES-256-GCM con formato `v1:` compatible con catalog y send | 2 | 1 |
| S2 | `linq`: las condiciones `Column.Eq/In/Like/...` escapan la comilla simple | 2 | 1 |
| S3 | `et`/`linq`/`jquery`: el escape de la comilla simple también cubre los valores JSON/JSONB (`et.ToUnquote`/`ToQuote`, el `_DATA` de `SqlInsert`/`SqlUpdate` y `jquery.renderValue`) (F-108) | 2 | 1 |
| G1 | `cmd/create` + `create/v1`: proyecto, microservicio, modelo y RPC con plantillas que compilan contra el último tag | 3 | 1 |
| G2 | `cmd/install` y `agentsguide`: prepara el proyecto e instala el marco para agentes sin fijar versiones | 2 | 0.5 |
| O1 | `resilience` y `workflow`: reintentos y flujos multi-paso con rollback | 2 | 0.5 |
| O2 | `crontab`, `xls`, `queue`, `jtls` | 1 | 0.5 |
| Q1 | `go build ./...` y `go vet ./...` pasan | 1 | 1 |
| Q2 | `go test ./...` pasa completo | 2 | 0 |
| Q3 | Pruebas de `jdb`, `linq` (CRUD), `cache`, `event` NATS y `jrpc` contra servicios reales | 3 | 0 |
| D1 | README en inglés y en español solo con el capítulo de instalación y enlace a la documentación completa (`DOCUMENTATION.md`/`DOCUMENTATION.es.md`), versionada | 1 | 1 |
| D2 | `CLAUDE.md` alineado con el código | 1 | 1 |

Notas de estado:

- **B4**: `linq/jsql_test.go` (SQL, sin base) pasa; `linq/jsql.go` está en los tags `v1.1.324` y `v1.1.325`.
- **C3, S1, G1**: cubiertos por `event/error_test.go`, `secret/secret_test.go` y `create/v1/model_test.go`, que pasan.
- **C5**: `service/send_test.go` pasa con dobles y un servidor net/rpc local; no se llamó a send ni a otp reales. `service/send-rpc.go` y el cambio de `jrpc/handler.go` están sin commit y sin tag, así que los servicios fuera del `go.work` siguen enviando por `event.Work`.
- **H4**: `request/request_test.go` cubre el `Content-Type` por defecto (JSON y formulario); `multipart/form-data` no tiene prueba.
- **H5**: el timeout solo abandona el resultado; la petición sigue viva hasta el timeout del cliente (120 min).
- **H6** (F-166, 2026-12-23): `router/static.go` con los mismos campos y eventos que `et/router`; `go test ./router/` pasa. En 0.5: sin commit ni tag, y no se probó contra NATS ni contra el apigateway desplegado.
- **H7** (F-166, 2026-12-23): paquete `bff/` con 12 pruebas (`go test ./bff/`, `MemoryStore`) que pasan; `components/pagos/cmd/ssr` lo usa (compila con `go.work`). En 0.5: sin commit ni tag, sin prueba contra Redis ni NATS reales y sin piloto en dev.
- **S2**: desde el parche F-99 (2026-12-01) `et.Unquote` escapa la comilla simple duplicándola (`'`→`''`), así que tanto el camino normal (`Column.Eq/In/Like/...`, `SqlInsert`, `SqlUpdate`) como `RunQuery` dejan el valor dentro de su literal SQL. Verificado con `linq/injection_test.go` (`go test ./linq/`, 5/5): `Column.In("-1", "1' or '1'='1")` arma `PROJECT_ID IN ('-1','1'' or ''1''=''1')`. Subido a 1: el requisito pide escapar la comilla, lo cual se cumple y se verifica. Falta aún la parametrización real con `$1` (no es lo que mide S2; queda como mejora futura).
- **S3**: la re-auditoría F-108 (2026-12-14) encontró que `et.ToUnquote`/`ToQuote` envolvían el JSON en comillas simples sin escapar la comilla interna (`json.Marshal` solo escapa `"` y `\`), así que un `'` dentro de un valor JSON/JSONB (el `_DATA` y los atributos de `SqlInsert`/`SqlUpdate`, y los valores objeto en `jquery.renderValue`) se salía del literal. El parche duplica la comilla también en el JSON serializado. Verificado con `linq/injection_test.go` 7/7 (se sumaron `TestInjectionSqlInsertData` y `TestInjectionSqlUpdateData`) y `et/unquote_test.go`. Sigue sin `$1` (mejora futura). Endurecimiento adicional F-108: `jdb/exist.go` valida el nombre de índice con `ValidIdentifier` y se reforzó la doc de `jdb.SQLDDL`/`SQLParse`/`SQLQuote` (no son para datos del cliente). Seguridad del generador: se retiró del template StatefulSet la clave Cloudflare `RECAPTCHA_KEY` hardcodeada (ahora `secretKeyRef`).
- **F-99 (endurecimiento, sin requisito propio)**: además de S2, el parche duplica el carácter de comillado en `QuoteIdent` de los 5 dialectos de `jquery`, valida las llaves raíz del JSON en `jquery/builder.go` (rechaza desconocidas), sanea la clave del atributo JSONB en `linq.SqlUpdate`, valida los identificadores DDL de `jdb` con `ValidIdentifier` (`jdb/identifier.go`, usado en `create.go`/`drop.go`/`connect.go`), deja de publicar los `args` del cliente en `EVENT_SQL_ERROR`/`JDB_SQL_DEBUG` (solo `args_count`) y protege el mapa global `dt.Resilencia` con `sync.Mutex`. Pruebas: `et/unquote_test.go`, `jquery/test/injection_test.go`, `jdb/identifier_test.go`, `dt/resilience_test.go`.
- **Q2**: falla `TestJQuery_MultipleColumnsAreAnded` (`jquery/test/jquery_test.go:84`: `'and' debe ser un arreglo de objetos condicion`); es la única causa de que `go test ./...` no esté verde. Tras el parche F-99 ninguna prueba de inyección falla.
- **B1–B3, B5, C1, C2, C4, H1–H3, G2, O1, O2**: compilan y los usan los servicios en producción, pero no tienen pruebas automáticas ni se probaron en esta revisión.

## Brecha

`brecha = (total − avance) / total × 100 %`

| Bloque | Peso | Avance | Brecha (pts) |
|---|---|---|---|
| B | 13 | 8 | 5 |
| C | 11 | 6 | 5 |
| H | 13 | 6 | 7 |
| S | 6 | 6 | 0 |
| G | 5 | 4 | 1 |
| O | 3 | 1,5 | 1,5 |
| Q | 6 | 1 | 5 |
| D | 2 | 2 | 0 |
| **Total** | **59** | **34,5** | **24,5** |

Brecha actual: 41,5 % (24,5 de 59 pts)

## Orden sugerido

1. Q2: corregir `jquery` o su prueba para que `go test ./...` pase.
2. C5: commit y tag de elvis con el envío por RPC y subir los pins de los servicios (F-37, F-26).
3. H5: cancelar la petición de `request` al vencer el timeout.
4. Q3: pruebas de integración de `jdb`/`linq`, `cache`, `event` y `jrpc` contra Postgres, Redis y NATS locales.
5. Mejora futura: parametrización real (`$1`) en las condiciones de `linq`/`jquery`, más allá del escape de la comilla ya aplicado (F-99).

## Verificación (2026-11-18)

- `go build ./...` y `go vet ./...` pasan.
- `go test ./...`: pasan `create/v1`, `event`, `linq`, `queue`, `request`, `secret` y `service`; falla `jquery/test` (Q2).
- `bash -n version.sh` pasa. No se ejecutó `version.sh`.
- No se probó nada contra Postgres, Redis ni NATS.

### Verificación (2026-12-01, F-99)

- `go test ./linq/ -run TestInjection`, `go test ./et/`, `go test ./dt/`: pasan. `go test ./jquery/...`: solo falla `TestJQuery_MultipleColumnsAreAnded` (Q2); las pruebas de inyección de `jquery/test` pasan.
- `go test ./...` sigue sin estar verde únicamente por Q2; no por inyección.
- No se corrió `go build`/`go vet` completo en esta revisión de docs; no se tocó código `.go`.

### Verificación (2026-12-14, F-108)

- `go build ./...` y `go test ./et/ ./linq/ ./jdb/ ./dt/`: pasan. `go test ./linq/ -run TestInjection`: 7/7. `go test ./jquery/...`: solo falla `TestJQuery_MultipleColumnsAreAnded` (Q2), ningún fallo de inyección nuevo.
- Dependientes del workspace `octopus/api` y `catalog/api`: `go build ./...` pasa contra la copia local de elvis (el cambio de `et` es retrocompatible).
- No se probó contra Postgres/Redis/NATS: las pruebas son del SQL generado.
- Documentación reestructurada: `README.md`/`README.es.md` quedan solo con instalación + enlace; el cuerpo se movió a `DOCUMENTATION.md`/`DOCUMENTATION.es.md` (versionados).

### Verificación (2026-12-23, F-166)

- `go test ./bff/` (12 pruebas) y `go test ./router/` pasan. No se probó contra Redis ni NATS reales.
- Documentación: `DOCUMENTATION.md`/`DOCUMENTATION.es.md` con las rutas static (`PushStatic`) y el paquete `bff`; los README no cambian (solo instalación).

## Historial

| Fecha | Cambio | Brecha |
|-------|--------|--------|
| 2026-11-18 | Spec inicial (F-39): 26 requisitos en 8 bloques, estado según build, vet y pruebas | 46,2 % |
| 2026-11-30 | S2 confirmado con `linq/injection_test.go` (F-99); estado sin cambio | 46,2 % |
| 2026-12-01 | S2 a 1: `et.Unquote` escapa la comilla simple (F-99), `linq/injection_test.go` pasa 5/5; endurecimiento en `jquery`/`jdb`/`dt` | 42,5 % |
| 2026-12-14 | S3 nuevo (F-108): el escape cubre también los valores JSON/JSONB (`et.ToUnquote`/`ToQuote`), `linq/injection_test.go` 7/7; `jdb/exist.go` valida el índice; se retiró la clave Cloudflare del template. D1 actualizado al split README/DOCUMENTATION | 40,9 % |
| 2026-12-23 | H6 (rutas static con `PushStatic`) y H7 (paquete `bff`) nuevos, en 0.5 (F-166: pruebas unitarias pasan, sin commit ni tag ni prueba contra Redis/NATS); `DOCUMENTATION` actualizada | 41,5 % |
