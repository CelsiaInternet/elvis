# 🎸 Elvis — Documentación

[English](DOCUMENTATION.md) · [← Instalación (README)](README.es.md)

## 📖 Qué es

**Elvis** (`github.com/celsiainternet/elvis`) es una librería Go con las primitivas de infraestructura de los microservicios de Celsia Internet: base de datos, ORM, caché, eventos, autenticación, router HTTP y RPC entre servicios. No es una aplicación: la consumen otros servicios, y su CLI genera proyectos nuevos que ya la usan.

## ✨ Funcionalidades

| Área                                            | Qué ofrece                                                                                                                                                |
| ----------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Tipos (`et`)                                    | `et.Json`, `et.Item`, `et.Items`, `et.List` y `et.Any`, con accesores tipados (`Str`, `Int`, `Bool`, …).                                                  |
| Base de datos (`jdb`)                           | Conexión a PostgreSQL, MySQL u Oracle desde variables de entorno, consultas directas y tablas core (series, auditoría, papelera).                         |
| ORM (`linq`)                                    | Modelos con columnas, atributos JSONB, referencias y triggers; CRUD fluido y `linq.RunQuery` para el contrato jsql de `POST /query`.                      |
| SQL desde JSON (`jquery`)                       | Traduce un `et.Json` (from/join/select/wheres/…) a un `SELECT`, con dialecto intercambiable.                                                              |
| Caché (`cache`, `mem`)                          | Redis con pub/sub y caché en memoria con TTL.                                                                                                             |
| Eventos (`event`)                               | Eventos locales y por NATS (`Subscribe`, `Queue`, `Stack`), trabajos con estado (`Work`) y reporte al registro central de errores (`event.Error`).        |
| Autenticación (`claim`, `middleware`)           | Tokens JWT guardados en Redis (normales, con proyecto/perfil y efímeros) y middleware de autenticación, autorización, CORS, logger, request id y recover. |
| Router (`router`, `response`)                   | Rutas chi públicas, protegidas y con permisos que se publican solas en el API Gateway, más rutas static para frontends (`PushStatic`); helpers de respuesta y streaming paginado. |
| Backend for Frontend (`bff`)                    | Sirve una SPA embebida con sesión por cookie en Redis, CSRF, CSP con nonce, límites por sesión y por IP, config en runtime y un proxy que agrega el token de servicio. |
| RPC (`jrpc`)                                    | RPC TCP entre servicios con registro en Redis, llamadas tipadas y proxy único opcional (`PIPE_HOST`).                                                     |
| Envíos (`service`)                              | SMS, WhatsApp, email y OTP por RPC a los servicios send y otp, con respaldo a `event.Work`.                                                               |
| Cliente HTTP (`request`)                        | Verbos HTTP con TLS, timeout, JSON, formulario y `multipart/form-data`.                                                                                   |
| Secretos (`secret`)                             | Cifrado AES-256-GCM de secretos que un servicio guarda.                                                                                                   |
| Resiliencia y flujos (`resilience`, `workflow`) | Reintentos automáticos y flujos multi-paso con rollback.                                                                                                  |
| Otros                                           | Crontab, Excel (`xls`), cola por lotes (`queue`), certificados TLS (`jtls`), zonas horarias, logging (`console`, `logs`).                                 |
| Generador (`cmd/create`)                        | Proyecto, microservicio, modelo o RPC, con manifiestos de docker-compose y Kubernetes y el marco para agentes.                                            |

## 🧭 Uso

### ⚡ Servicio mínimo

**Un servicio HTTP con una ruta pública y una protegida.** Conecta la base y Redis desde las variables de entorno y registra las rutas, que se publican en el API Gateway.

```go
package main

import (
    "net/http"

    "github.com/celsiainternet/elvis/cache"
    "github.com/celsiainternet/elvis/envar"
    "github.com/celsiainternet/elvis/et"
    "github.com/celsiainternet/elvis/jdb"
    "github.com/celsiainternet/elvis/logs"
    "github.com/celsiainternet/elvis/middleware"
    "github.com/celsiainternet/elvis/response"
    "github.com/celsiainternet/elvis/router"
    "github.com/go-chi/chi/v5"
)

func main() {
    // Conectar a la base de datos
    db, err := jdb.Load()
    if err != nil {
        logs.Alert(err)
        return
    }
    defer db.Close()

    // Conectar a Redis
    _, err = cache.Load()
    if err != nil {
        logs.Alert(err)
        return
    }
    defer cache.Close()

    // Crear router chi
    r := chi.NewRouter()
    r.Use(middleware.AllowAll(nil).Handler)
    r.Use(middleware.Logger)

    host        := envar.GetStr("localhost", "HOST")
    packagePath := "/api/v1"

    // Ruta pública
    router.PublicRoute(r, "GET", "/health", func(w http.ResponseWriter, req *http.Request) {
        response.JSON(w, req, http.StatusOK, et.Json{"status": "ok"})
    }, "mi-servicio", packagePath, host)

    // Ruta protegida (requiere JWT)
    router.ProtectRoute(r, "GET", "/me", func(w http.ResponseWriter, req *http.Request) {
        response.JSON(w, req, http.StatusOK, et.Json{"mensaje": "autenticado"})
    }, "mi-servicio", packagePath, host)

    addr := envar.GetStr(":3400", "ADDR")
    logs.Logf("HTTP", "Escuchando en %s", addr)
    http.ListenAndServe(addr, r)
}
```

### 🧱 Tipos de Datos Centrales (`et`)

El paquete `et` es la base de toda la librería. Define los tipos de dato comunes usados en toda la API.

#### `et.Json`

`map[string]interface{}` con métodos de acceso tipados:

```go
data := et.Json{
    "nombre": "Elvis",
    "edad":   42,
    "activo": true,
}

nombre := data.Str("nombre")   // "Elvis"
edad   := data.Int("edad")     // 42
activo := data.Bool("activo")  // true

// Escribir valores
data.Set("pais", "Colombia")

// Serializar a string JSON
str := data.ToString()
```

#### `et.Item`

Resultado unitario de una consulta:

```go
// Uso típico
item, err := modelo.QueryOne("SELECT * FROM tabla WHERE _id=$1", id)
if item.Ok {
    nombre := item.Result.Str("nombre")
}
```

#### `et.Items`

Resultado paginado de una consulta:

```go
// Acceder al primer elemento
first := items.First()

// Iterar
for _, item := range items.Result {
    fmt.Println(item.Str("nombre"))
}
```

#### `et.List`

Resultado con metadatos completos de paginación: `Rows`, `All`, `Count`, `Page`, `Start`, `End`, `Result`.

### 🗄️ Base de Datos (`jdb`)

Abstracción multi-driver que soporta **PostgreSQL**, **MySQL** y **Oracle**.

#### Conexión

```go
import "github.com/celsiainternet/elvis/jdb"

// Carga usando variables de entorno
db, err := jdb.Load()

// Conexión a una base de datos específica
db, err := jdb.LoadTo("nombre_base_datos")

// Conexión manual con parámetros
db, err := jdb.ConnectTo(et.Json{
    "driver":           "postgres",
    "host":             "localhost",
    "port":             5432,
    "dbname":           "mi_db",
    "user":             "postgres",
    "password":         "secreto",
    "application_name": "mi-servicio",
})
```

#### Consultas directas

```go
// Consulta múltiples filas
items, err := db.Query("SELECT * FROM usuarios WHERE activo = $1", true)

// Consulta una fila
item, err := db.QueryOne("SELECT * FROM usuarios WHERE _id = $1", id)

// Ejecutar DDL
err := db.Ddl("CREATE TABLE IF NOT EXISTS ejemplo (_id VARCHAR(80) PRIMARY KEY)")

// Ejecutar comando DML
items, err := db.Command("INSERT INTO tabla (_id, nombre) VALUES ($1, $2) RETURNING *", id, nombre)
```

#### Core Tables

Cuando `USE_CORE=true` (default), `jdb.Load()` inicializa tres tablas internas:

- **series** — secuencias auto-incrementales por tag
- **records** — auditoría de cambios
- **recycling** — papelera (soft deletes)

```go
// Siguiente valor de serie numérica
siguiente := jdb.NextSerie(db, "mi.tabla")

// Siguiente código con prefijo
codigo := jdb.NextCode(db, "mi.tabla", "USR")
// Resultado: "USR000001"
```

### 🔍 ORM / Query Builder (`linq`)

Basado en LINQ, permite definir modelos tipados y construir consultas de forma fluida.

#### Definir Schema y Modelo

```go
import (
    "github.com/celsiainternet/elvis/jdb"
    "github.com/celsiainternet/elvis/linq"
)

// Schema = esquema PostgreSQL
schema := linq.NewSchema(db, "public")

// Modelo = tabla dentro del schema
modelo := linq.NewModel(schema, "USUARIOS", "Tabla de usuarios", 1)

// Columnas reales
modelo.DefineColum(jdb.KEY,       "", "VARCHAR(80)",  "-1")    // llave primaria (_id)
modelo.DefineColum("NOMBRE",      "", "VARCHAR(250)", "")
modelo.DefineColum("EMAIL",       "", "VARCHAR(250)", "")
modelo.DefineColum("DATE_MAKE",   "", "TIMESTAMP",    "NOW()") // activa UseDateMake
modelo.DefineColum("DATE_UPDATE", "", "TIMESTAMP",    "NOW()") // activa UseDateUpdate
modelo.DefineColum("_STATE",      "", "VARCHAR(20)",  "0")     // activa UseState
modelo.DefineColum("_DATA",       "", "JSONB",        "{}")    // activa UseSource (modo JSONB)

// Atributos JSONB (sub-campos dentro de _DATA)
modelo.DefineAtrib("telefono", "Teléfono", "VARCHAR(20)",  "")
modelo.DefineAtrib("ciudad",   "Ciudad",   "VARCHAR(100)", "")

// Llave primaria
modelo.DefinePrimaryKey([]string{jdb.KEY})

// Índices
modelo.DefineIndex([]string{"EMAIL"})

// Campos requeridos (campo:mensaje_error)
modelo.DefineRequired([]string{"NOMBRE:El nombre es requerido", "EMAIL"})

// Crear tabla en base de datos (CREATE TABLE IF NOT EXISTS)
err := modelo.Init()
```

#### Triggers

```go
modelo.Trigger(linq.BeforeInsert, func(m *linq.Model, old, new *et.Json, data et.Json) error {
    new.Set("NOMBRE", strings.ToUpper(new.Str("NOMBRE")))
    return nil
})

modelo.Trigger(linq.AfterInsert, func(m *linq.Model, old, new *et.Json, data et.Json) error {
    event.Emit("usuario.creado", *new)
    return nil
})

// Constantes: linq.BeforeInsert, linq.AfterInsert,
//             linq.BeforeUpdate, linq.AfterUpdate,
//             linq.BeforeDelete, linq.AfterDelete
```

#### Consultas CRUD

```go
// INSERT
item, err := modelo.Insert(et.Json{
    jdb.KEY:  utility.UUID(),
    "NOMBRE": "Juan Pérez",
    "EMAIL":  "juan@ejemplo.com",
}).CommandOne()

// UPDATE
item, err := modelo.Update(et.Json{"NOMBRE": "Juan Pablo"}).
    Where(modelo.Col(jdb.KEY).Eq(id)).
    CommandOne()

// UPSERT
item, err := modelo.Upsert(et.Json{
    jdb.KEY:  id,
    "NOMBRE": "Juan",
}).CommandOne()

// DELETE
item, err := modelo.Delete().
    Where(modelo.Col(jdb.KEY).Eq(id)).
    CommandOne()

// SELECT múltiple
items, err := modelo.Select().
    Where(modelo.Col("_STATE").Eq("0")).
    OrderBy(modelo.Col("NOMBRE"), true).
    All()

// SELECT paginado (et.Items, sin conteo total)
items, err := modelo.Select().
    Where(modelo.Col("_STATE").Eq("0")).
    Page(1, 20)

// SELECT paginado con metadatos de paginación (et.List: rows, all, count, page...)
list, err := modelo.Select().
    Where(modelo.Col("_STATE").Eq("0")).
    List(1, 20)

// SELECT uno
item, err := modelo.Select().
    Where(modelo.Col(jdb.KEY).Eq(id)).
    First()
```

> Los comandos de escritura (`Insert`, `Update`, `Upsert`, `Delete`) se ejecutan con `.Command()` (`et.Items`) o `.CommandOne()` (`et.Item`, primer resultado); las consultas (`Select`, `Data`) usan `.All()`, `.Page(page, rows)`, `.List(page, rows)` o `.First()`, no `.One()`.

#### Condiciones disponibles

```go
col.Eq(val)       // =
col.Neg(val)      // !=
col.In(vals...)   // IN (...)
col.Like(val)     // ILIKE
col.More(val)     // >
col.Less(val)     // <
col.MoreEq(val)   // >=
col.LessEq(val)   // <=
col.Search(val)   // @@ (búsqueda full-text)
```

> Estas condiciones pasan el valor por `et.Unquote`, que escapa la comilla simple (la duplica, `'`→`''`) para que el valor no se salga de su literal SQL — para textos y, desde F-108, también dentro de valores JSON/JSONB (la columna `_DATA` y los atributos JSONB que escriben `SqlInsert`/`SqlUpdate`). Todavía no usa parámetros `$1`, así que para consultas que llegan del cliente prefiere `linq.RunQuery`, que además valida las columnas y los operadores.

#### Consulta jsql (`linq.RunQuery`)

`RunQuery(model, query, wheres...)` arma la consulta desde un `et.Json` con el contrato de `jdb.RunQuery` y devuelve la página (`et.List`):

```go
query := et.Json{
    "wheres": []et.Json{
        {"owner_id": et.Json{"in": []string{"cc:1", "id_deal:2"}}},
        {"or": et.Json{"name": et.Json{"like": "%acta%"}}},
        {"concat": et.Json{"fields": []string{"name", "description"}, "like": "%juan%"}},
    },
    "search":   et.Json{"value": "ana gomez", "fields": []string{"name", "description"}},
    "selects":  []string{"_id", "name"},
    "order_by": et.Json{"desc": []string{"date_make"}},
    "page":     1,
    "rows":     50, // alias limit; 100 por defecto (QUERY_DEFAULT_ROWS), máximo 1000 (QUERY_MAX_LIMIT)
}
projectWhere := modelo.Column("project_id").In("-1", projectId)
list, err := linq.RunQuery(modelo, query, projectWhere)
```

> Publicado desde `v1.1.324`: un servicio que compila fuera del `go.work` necesita esa versión o una posterior en su `go.mod`.

**Formato de `query`**

| Llave      | Forma                                                         | Qué hace                                                                                                   |
| ---------- | ------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------- |
| `selects`  | `["_id", "name"]`                                             | Columnas del resultado. Vacío o ausente: todas.                                                            |
| `wheres`   | `[{ campo: { operador: valor } }, …]`                         | Condiciones con AND. `{ "and": { campo: {…} } }` u `{ "or": { campo: {…} } }` usan ese conector.           |
| `order_by` | `{ "asc": [...], "desc": [...] }`                             | Primero los `asc`, luego los `desc`.                                                                       |
| `search`   | `{ "value": "ana gomez", "fields": ["name", "description"] }` | Búsqueda de texto libre (contrato de los `/query` de catalog), ver abajo.                                  |
| `page`     | número                                                        | Página pedida; 1 si no viene o es menor que 1.                                                             |
| `rows`     | número                                                        | Filas por página (alias `limit`). 100 por defecto (`QUERY_DEFAULT_ROWS`), máximo 1000 (`QUERY_MAX_LIMIT`). |

- Operadores: `eq` (`=`), `neg` (`!=`), `in` (lista), `like` (`ILIKE`, sin distinguir mayúsculas; los `%` los pone el cliente), `more` (`>`), `less` (`<`), `moreEq` (`>=`), `lessEq` (`<=`). Los nombres de operador distinguen mayúsculas; `and`/`or` no.
- Un campo puede llevar varios operadores (`{ "date_make": { "more": "2026-01-01", "less": "2026-12-31" } }`): el primero lleva el conector y los demás van con AND.
- Un grupo `and`/`or` puede traer varios campos: cada uno va con el conector del grupo, en orden alfabético, y sus operadores adicionales con AND. `{ "or": { "a": { "eq": 1 }, "b": { "eq": 2 } } }` es `OR A = 1 OR B = 2`. El grupo debe ser un objeto con al menos un campo.
- `concat`: `{ "concat": { "fields": ["name", "description"], "like": "%juan%" } }` compara contra los campos unidos con un espacio. `fields` es obligatorio y todos deben existir y ser visibles; además de `fields` lleva al menos un operador.
- Los campos pueden ser columnas o atributos de `_data` (`DefineAtrib`).
- `wheres` (variádico) son condiciones fijas del llamador, por ejemplo el proyecto del token: van con AND y las del cliente van entre paréntesis si traen `or`, así un `or` no las salta.
- Los textos se escapan (comilla simple duplicada) sin pasar por `et.Unquote`. Solo se aceptan textos, números y booleanos; `in` acepta cualquier lista (`[]any`, `[]string`, …) no vacía de esos valores.
- `search`: cada palabra de `value` (separadas por espacios, máximo 5: `SEARCH_MAX_WORDS`; las demás se ignoran) debe aparecer, sin distinguir mayúsculas, en los `fields` unidos con un espacio: `CONCAT(A.NAME, ' ', A.DESCRIPTION)::TEXT ILIKE '%ana%' AND ... ILIKE '%gomez%'`. Cada palabra es una condición AND que va **después** de los `wheres` fijos y de los del cliente (fuera de su paréntesis), así la búsqueda no salta el alcance. `%`, `_` y `\` de `value` se buscan como texto. Sin `value`, o si `search` no es un objeto (por ejemplo el texto suelto de `jdb.RunQuery`), no filtra. `fields` admite columnas y atributos visibles (1 a 5: `SEARCH_MAX_FIELDS`), no JSON ni binarios. No usa índice (es `ILIKE` sobre un `CONCAT`).

**Respuesta**: `et.List` (`rows`, `all` = total de registros que cumplen, `count` = registros de la página, `page`, `start`, `end`, `result`). Cada elemento de `result` es el objeto del registro (consulta `model.Data`).

**Errores**

- `Llave no valida en la consulta (<llave>)` (`MSG_QUERY_KEY_NOT_VALID`) si `query` trae una llave raíz distinta de `wheres`, `selects`, `order_by`, `search`, `page`, `rows` y `limit` (por ejemplo `project_id` o `folder`: el servicio que las use las saca antes de llamar a `RunQuery`).
- `Columna no valida en la consulta (<campo>)` (`MSG_QUERY_COLUMN_NOT_VALID`) si un campo de `selects`, `order_by` o `wheres` (también dentro de un grupo `and`/`or` y en `concat.fields`) no existe o es oculto (`DefineHidden`).
- `Operador no valido en la consulta (<campo>.<operador>)` (`MSG_QUERY_OPERATOR_NOT_VALID`) si el operador no es uno de los soportados (por ejemplo `isNull`, `notIn`, `between`, `search`).
- `Valor no valido en la consulta (<campo>[.<operador>])` (`MSG_QUERY_VALUE_NOT_VALID`) si el valor no es texto, número ni booleano (`null`, objeto, lista fuera de `in`), si `in` no es una lista, está vacío o trae un elemento no válido, si un campo no trae un objeto con al menos un operador, si un grupo `and`/`or` no es un objeto o está vacío, si `concat` no trae `fields`, o si `wheres` no es una lista de objetos (`(wheres)`).
- En `search`: `MSG_SEARCH_LENGTH` si `value` pasa de 100 caracteres (`SEARCH_MAX_LENGTH`), `MSG_SEARCH_FIELDS` si `fields` está vacío o trae más de 5, y `MSG_SEARCH_FIELD_NOT_VALID` si un campo no existe, es oculto o es JSON/binario.
- El error de la base, si la consulta falla.

Estos errores salen antes de consultar la base, así que un filtro mal escrito responde 400 en vez de devolver todo lo que permiten los `wheres` fijos. Los `wheres` fijos del llamador (variádicos) no se validan. Sin `value`, o si `search` no es un objeto, la búsqueda sigue sin filtrar ni dar error.

**No soporta** (sí están en `jdb.RunQuery`): `isNull`, `notNull`, `notIn`, `between`, el operador `search` dentro de `wheres` ni la llave raíz `search` como texto (`DefineSearch` de jdb), ni rutas JSON (`_data.campo`). Para "sin valor" en un texto usa `{ "eq": "" }`.

**Handler `POST /query`**

```go
func (s *Router) query(w http.ResponseWriter, r *http.Request) {
    body, err := response.GetBody(r)
    if err != nil {
        response.HTTPError(w, r, http.StatusBadRequest, err.Error())
        return
    }

    // El proyecto sale del token, nunca del body.
    projectId := claim.ProjectId(r)
    projectWhere := Documents.Column("project_id").Eq(projectId)
    list, err := linq.RunQuery(Documents, body, projectWhere)
    if err != nil {
        response.HTTPError(w, r, http.StatusBadRequest, err.Error())
        return
    }

    response.LIST(w, r, http.StatusOK, list) // {"ok": true, "rows", "all", "count", "page", "start", "end", "result"}
}
```

#### Referencias entre modelos

```go
// Llave foránea
modeloOrden.DefineForeignKey("USUARIO_ID", modeloUsuario.Col(jdb.KEY))

// Referencia (columna virtual que trae el nombre del otro modelo)
modeloOrden.DefineReference("USUARIO_ID", "USUARIO", jdb.KEY, modeloUsuario.Col("NOMBRE"), false)
```

### 💾 Cache (`cache` / `mem`)

#### Redis (`cache`)

```go
import (
    "time"
    "github.com/celsiainternet/elvis/cache"
)

// Conectar (usa REDIS_HOST, REDIS_PASSWORD, REDIS_DB)
_, err := cache.Load()
defer cache.Close()

// Operaciones básicas
err = cache.Set("clave", "valor", 30*time.Minute)
valor, err := cache.Get("clave", "default")
_, err = cache.Delete("clave")

// Verificar conexión
ok := cache.HealthCheck()
```

#### Memoria (`mem`)

Cache in-process con TTL, inicializado automáticamente:

```go
import (
    "time"
    "github.com/celsiainternet/elvis/mem"
)

mem.Set("clave", "valor", 5*time.Minute)
valor, err := mem.Get("clave", "default")
mem.Del("clave")
mem.Clear("prefijo") // elimina todas las claves que contienen "prefijo"
```

### 🔄 Eventos (`event`)

El sistema de eventos tiene dos modos: **local** (in-process) y **distribuido** (NATS).

#### Eventos locales (in-process)

```go
import "github.com/celsiainternet/elvis/event"

// Registrar handler
event.On("usuario.creado", func(msg event.EvenMessage) {
    fmt.Println("Usuario:", msg.Data.Str("nombre"))
})

// Emitir evento
event.Emit("usuario.creado", et.Json{"nombre": "Juan"})
```

#### Eventos distribuidos (NATS)

```go
// Conectar a NATS (usa NATS_HOST, NATS_USER, NATS_PASSWORD)
conn, err := event.Load()
defer event.Close()

// Suscribirse (un consumidor por mensaje)
err = event.Subscribe("pedido.nuevo", func(msg event.EvenMessage) {
    fmt.Println("Pedido:", msg.Data)
})

// Queue: reparto de carga entre múltiples instancias del mismo servicio
err = event.Queue("pedido.nuevo", "mi-grupo", func(msg event.EvenMessage) {
    fmt.Println("Pedido:", msg.Data)
})

// Stack: Queue con grupo fijo ("stack"); se re-registra automáticamente tras reconexión
event.Stack("canal/reset", func(msg event.EvenMessage) {
    // re-sincronización
})

// Publicar
event.Publish("pedido.nuevo", et.Json{"pedido_id": "123"})
```

> Los handlers de `Subscribe`, `Queue` y `Stack` están protegidos con `recover()`. Un panic dentro del handler se loguea como error en lugar de matar el goroutine de NATS.

#### Reportar errores al registro central (`event.Error`)

Publica un error en `EVENT_ERROR` (`"event:error"`). Catalog lo guarda en su registro central: agrupa los iguales y el front abre el ticket en ADA o GLPI. `Error` valida el reporte y devuelve ese error; si es válido publica en otra goroutine, así que nunca bloquea ni hace fallar a quien reporta. Sin conexión a NATS no hace nada.

```go
err := event.Error(event.ErrorReport{
    App:         "app.vcore",                // obligatorio
    Service:     "vcore-api",
    Level:       event.ERROR_LEVEL_ERROR,    // error (por defecto), warning o critical
    Code:        "CRM-LEAD-SAVE",            // con code, los mismos errores se agrupan aunque cambie el mensaje
    Message:     "No se pudo guardar el lead", // obligatorio
    Detail:      et.Json{"request_id": "r-1"},
    OwnerKind:   "lead",                     // obligatorio: entidad afectada
    OwnerId:     "L-1234",                   // obligatorio
    UserId:      userId,                     // opcional: usuario que tuvo el error
    TicketKind:  "incidente",                // opcional
    TicketId:    "45871",                    // opcional; si viene, TicketOwner es obligatorio
    TicketOwner: event.TICKET_OWNER_GLPI,    // ADA o GLPI
})
```

`OccurredAt` es la hora actual si no se envía. Quien consume el canal lee el mensaje con `event.ParseErrorReport(msg.Data)`, que normaliza y valida igual.

#### Work y WorkState

Utilidades para trazabilidad de tareas asíncronas:

```go
// Emite EVENT_WORK ("event:worker") y el evento propio del canal
work := event.Work("factura.generar", et.Json{"factura_id": "F-001"})
workId := work.Str("_id")

// Actualizar estado de la tarea (emite EVENT_WORK_STATE)
event.WorkState(workId, event.WorkStatusProcessing, et.Json{})
event.WorkState(workId, event.WorkStatusCompleted, et.Json{"url": "..."})
// Estados: WorkStatusPending, WorkStatusAccepted, WorkStatusProcessing, WorkStatusCompleted, WorkStatusFailed
```

### 📨 Envíos y OTP (`service`)

`service.SendSms`, `SendWhatsapp`, `SendEmail`, `SendEmailByTemplate` y `SendEmailToByTemplate` llaman por RPC (`jrpc`) al servicio send; `SendOtpSms`, `SendOtpWhatsapp` y `SendOtpEmail`, al servicio otp. La llamada es síncrona y usa `RPC_TIMEOUT`, así que quien envía recibe el resultado o el error del proveedor.

| Función                 | Método RPC                         | Evento de respaldo       |
| ----------------------- | ---------------------------------- | ------------------------ |
| `SendSms`               | `<SEND_RPC>.SendSMS`               | `send/sms`               |
| `SendWhatsapp`          | `<SEND_RPC>.SendWhatsapp`          | `send/whatsapp`          |
| `SendEmail`             | `<SEND_RPC>.SendEmail`             | `send/email`             |
| `SendEmailByTemplate`   | `<SEND_RPC>.SendEmailByTemplate`   | `send/emailbytemplate`   |
| `SendEmailToByTemplate` | `<SEND_RPC>.SendEmailToByTemplate` | `send/emailtobytemplate` |
| `SendOtpSms`            | `<OTP_RPC>.GenerateOTPSMS`         | `generate/otp/sms`       |
| `SendOtpWhatsapp`       | `<OTP_RPC>.GenerateOTPWhatsapp`    | `generate/otp/whatsapp`  |
| `SendOtpEmail`          | `<OTP_RPC>.GenerateOTPEmail`       | `generate/otp/email`     |

`SEND_RPC` vale por defecto `Service-send.Services` y `OTP_RPC`, `Service-otp.Services`. La firma no cambia: devuelven `et.Json` con el `result` del RPC más `ok`, `service_id` y, si la llamada falló, `error` con el texto.

```go
result := service.SendSms(projectId, "", []string{"3001234567"}, "Hola {{name}}", []et.Json{{"name": "Ana"}}, service.TpTransactional, user)
if !result.Bool("ok") {
	console.Alert(result.Str("error"))
}
serviceId := result.Str("service_id") // id del envío en send
```

Respaldo: si `jrpc.GetSolver` no resuelve el método (send u otp no registrados en Redis, Redis sin cargar o nombre inválido), la llamada no se intenta y se publica `event.Work` como antes; el retorno es entonces el sobre del trabajo (`_id`, `event`, `data`, `created_at`) más `service_id`. Si la llamada falla después de resolverse, se devuelve el error y no se reenvía por NATS, para no duplicar mensajes. Con `PIPE_HOST` el solver siempre se resuelve, así que no hay respaldo.

### 🔐 Autenticación y Autorización (`claim` / `middleware`)

#### Generar tokens JWT

```go
import (
    "time"
    "github.com/celsiainternet/elvis/claim"
)

// Token básico (almacenado en Redis para soporte de logout)
token, err := claim.NewToken(userId, "mi-app", "Juan", "juan@e.com", "web", 24*time.Hour)

// Token con autorización (incluye projectId y profileId)
token, err := claim.NewAuthorization(userId, "mi-app", "Juan", "juan@e.com", "web", projectId, profileId, 8*time.Hour)

// Token efímero (vida corta, requiere tag descriptivo)
token, err := claim.NewEphemeralToken(userId, "mi-app", "Juan", "juan@e.com", "web", "descarga-reporte", 15*time.Minute)
```

La variable de entorno `SECRET` (default `"1977"`) es la clave de firma JWT.

#### Validar y parsear tokens

```go
// Parsear sin validar en Redis
c, err := claim.ParceToken(token)

// Validar (parsea + verifica que el token esté activo en Redis)
c, err := claim.ValidToken(token)

// Logout
err = claim.DeleteToken(app, device, userId)
err = claim.DeleteTokeByToken(token)
```

#### Leer datos del cliente desde el request

```go
import "github.com/celsiainternet/elvis/claim"

func handler(w http.ResponseWriter, r *http.Request) {
    clientId  := claim.ClientId(r)
    nombre    := claim.ClientName(r)
    username  := claim.Username(r)
    projectId := claim.ProjectId(r)
    profileId := claim.ProfileId(r)
    device    := claim.Device(r)
    tag       := claim.Tag(r)

    // O todo en un et.Json:
    cliente := claim.GetClient(r)
}
```

#### Middleware HTTP

```go
import (
    "github.com/celsiainternet/elvis/middleware"
    "github.com/go-chi/chi/v5"
)

r := chi.NewRouter()
r.Use(middleware.AllowAll(nil).Handler) // CORS (origins vacío = permitir todos)
r.Use(middleware.Logger)
r.Use(middleware.Recoverer)
r.Use(middleware.RequestID)

// Ruta con autenticación
r.With(middleware.Autentication).Get("/perfil", handler)

// Ruta con autenticación + verificación de permisos
r.With(middleware.Autentication).With(middleware.Authorization).Get("/admin", handler)

// Ruta con token efímero
r.With(middleware.Ephemeral).Get("/descarga", handler)
```

#### Evento de telemetría (`telemetry`)

`middleware.NewMetric(r)` mide un request HTTP y `DoneTelemetry(rw)` lo publica en el canal NATS `telemetry` (el apigateway lo hace en cada request que reenvía; `jrpc` lo hace en cada llamada RPC con `NewRpcMetric` y `DoneRpc`). El evento nunca lleva el token:

- `token_hash`: `middleware.TokenHash(authorization)`, sha256 del token sin `Bearer`, primeros 16 caracteres hex.
- `client_id`, `app`, `device` (opcionales, solo en requests autenticados): salen de los claims que `Autentication` deja en el contexto o, si la métrica se crea antes de autenticar (el apigateway), del JWT de `Authorization` después de verificar su firma con `SECRET` (sin consultar Redis). Un token inválido no agrega nada. `Metrics.SetIdentity(r)` los recalcula.
- `status_code`: el status HTTP real. `ResponseWriterWrapper` guarda el primer `WriteHeader` (200 si el handler solo llama `Write`). Las llamadas RPC dan 200 si salen bien, 502 si no se llega al host, 504 por timeout y 500 si falla el método remoto (`DoneRpcError(err, status)`).

### 🌐 HTTP Router y Respuestas (`router` / `response`)

#### Registro de rutas

Todas las rutas registradas se publican automáticamente al API Gateway vía NATS.

```go
import (
    "github.com/celsiainternet/elvis/router"
    "github.com/go-chi/chi/v5"
)

r := chi.NewRouter()
packageName := "usuarios-service"
packagePath := "/api/v1/usuarios"
host        := "http://localhost:3400"

// Pública
router.PublicRoute(r, "GET",  "/",    listar,     packageName, packagePath, host)
router.PublicRoute(r, "POST", "/",    crear,      packageName, packagePath, host)

// Protegida (requiere JWT válido)
router.ProtectRoute(r, "GET",    "/{id}", obtener,    packageName, packagePath, host)
router.ProtectRoute(r, "PUT",    "/{id}", actualizar, packageName, packagePath, host)
router.ProtectRoute(r, "DELETE", "/{id}", eliminar,   packageName, packagePath, host)

// Con autenticación + verificación de permisos
router.AuthorizationRoute(r, "GET", "/admin", adminHandler, packageName, packagePath, host)

// Con middlewares personalizados
router.With(r, "POST", "/upload", []func(http.Handler)http.Handler{miMiddleware}, upload, packageName, packagePath, host)
```

#### Helpers de respuesta

```go
import (
    "net/http"
    "github.com/celsiainternet/elvis/response"
)

func handler(w http.ResponseWriter, r *http.Request) {
    body,   err := response.GetBody(r)    // et.Json del body
    params       := response.GetQuery(r)  // et.Json de query params
    id           := response.GetParam(r, "id") // URL param chi

    // Respuestas
    response.JSON(w, r, http.StatusOK, data)               // {"ok": true, "result": data}
    response.ITEM(w, r, http.StatusOK, item)               // et.Item
    response.ITEMS(w, r, http.StatusOK, items)             // et.Items
    response.LIST(w, r, http.StatusOK, list)               // et.List: {"ok": true, "rows", "all", "count", "page", "start", "end", "result"}
    response.HTTPError(w, r, http.StatusBadRequest, "msg") // {"ok": false, "result": {"message": "msg"}}
    response.HTTPAlert(w, r, "alerta")                     // 400
    response.Unauthorized(w, r)                            // 401
    response.Forbidden(w, r)                               // 403
    response.InternalServerError(w, r, err)                // 500

    // Streaming paginado (útil para exportaciones grandes)
    response.Stream(w, r, 100, func(page, rows int) (et.Items, error) {
        return modelo.Select().Page(page, rows)
    })
}
```

#### Rutas static para frontends (`PushStatic`)

`router.PushStatic(path, origin, mode, fallback, version, packageName)` publica en `event:apigateway:set:router` una ruta con `kind: "static"`, `method: GET`, `path: <path>/*` y `resolve: <origin>/*`, con los mismos campos que `github.com/cgalvisleon/et/router` (`_id`/`id` = `router.StaticId(path)` = `GET:<path>/*`, `mode`, `fallback`, `version`, `package_name`). `mode` es `router.ModeProxy` (el gateway copia los archivos) o `router.ModeRedirect` (responde 302 al origen); `fallback` es el archivo de entrada de la SPA (`index.html`). `router.RemoveStatic(id)` publica `event:apigateway:remove:router` con `{id}`. Las rutas quedan en memoria: cuando el gateway publica `event:apigateway:reset:router` (o `<ese>:<packageName>`), una réplica por paquete (cola `stack:<packageName>`) vuelve a publicar sus rutas static, y el `APIGATEWAY_RESET` de siempre ahora vuelve a publicar cada ruta en su evento (las static en `set:router`, las demás en `APIGATEWAY_SET_RESOLVE`). Prueba: `go test ./router/`.

```go
import "github.com/celsiainternet/elvis/router"

// GET /components/payments/* -> http://component-payment/*
id := router.PushStatic("/components/payments", "http://component-payment", router.ModeProxy, "index.html", 1, "component-payment")

// Más tarde, para quitarla del gateway
router.RemoveStatic(id) // id == router.StaticId("/components/payments")
```

### 🧩 Backend for Frontend (`bff`)

`bff.New(bff.Config{...})` arma el servidor de un frontend con su `dist` embebido como `fs.FS`; `Handler()` devuelve el `http.Handler`. El navegador nunca ve un token ni una clave: la sesión es una cookie opaca y el token de servicio lo agrega el BFF.

- **Sesión**: `GET <prefijo><api>/session` (`ApiPrefix`, por defecto `/api`) crea o renueva la sesión y responde `{csrf, header, ttl}`; `DELETE` la revoca (exige la cabecera CSRF). La cookie es `__Host-sid` (`CookieName`): HttpOnly, Secure, SameSite=Strict, `Path=/` y sin `Domain`, así que todos los BFF del mismo host comparten una sesión por navegador. Sus datos viven en el `Store` bajo `bff:session:<id>` con TTL deslizante (`SessionTTL`, 30 min). `Store` es `RedisStore` (por defecto, exige `cache.Load`) o `MemoryStore` (pruebas).
- **Llamadas al API**: cualquier otro request a `<api>/...` exige `Sec-Fetch-Site`/`Origin` del mismo host (por `X-Forwarded-Host` o `AllowedOrigins`; si no, 403), una `Route` permitida (método + prefijo del path; si no, 404), una sesión (401), la cabecera CSRF (`X-CSRF-Token`) en POST/PUT/PATCH/DELETE (403) y los límites de su grupo (429). `IPLimits` y `SessionLimits` son ventanas fijas por grupo; `bff.AllGroups` (`*`) cuenta todas las llamadas al API y `bff.SessionGroup` limita las sesiones nuevas por IP. La IP del cliente sale de `X-Forwarded-For` con `TrustedProxyHops`. La llamada se reenvía en streaming a `ApiURL` con `Authorization: Bearer <ApiKey>`, `X-Forwarded-For`, las `ForwardHeaders` y las cabeceras o campos JSON de `Inject` (credenciales del env o de un Secret), nunca las cookies ni el `Authorization` del navegador; el `Set-Cookie` del API nunca llega al navegador. Cuerpo con tope `MaxBody` (1 MiB, 413). Sin CORS en el API.
- **Archivos**: `index.html` (y el fallback de la SPA para un path sin extensión que pide `text/html`) lleva un nonce nuevo en cada `<script>` y `<link rel="modulepreload">`, una CSP con ese nonce (`CSP` agrega fuentes; `CSPReportOnly` solo avisa), `nosniff`, `Referrer-Policy`, HSTS y `frame-ancestors`. Los archivos de entrada van `no-cache`, los que llevan hash `immutable`, el resto 5 minutos. `CorsOrigins` activa CORS solo en los archivos (hosts de Module Federation).
- **Config en runtime**: `PublicConfig` (valores del env/ConfigMap, nunca secretos) más `apiPath` y `csrfHeader` van en `window.__APP_CONFIG__` (`ConfigVar`) y en `/config.json`, así una imagen sirve todos los ambientes.
- **Registro**: `Register()` publica `GET <prefijo>/*` con `router.PushStatic` y `<prefijo><api>/*` para GET, POST, PUT, PATCH y DELETE con `router.PushApiGateway` (la ruta static no pasa cookies y el API las necesita). Exige `Name`, `Prefix` y `Origin`; `Routes()` devuelve esas rutas sin publicarlas. El handler acepta el path con o sin el prefijo.

```go
import (
    "embed"
    "io/fs"
    "net/http"
    "os"
    "time"

    "github.com/celsiainternet/elvis/bff"
    "github.com/celsiainternet/elvis/cache"
    "github.com/celsiainternet/elvis/event"
)

//go:embed all:dist
var embedded embed.FS

func main() {
    cache.Load() // las sesiones y los límites viven en Redis (RedisStore)
    dist, _ := fs.Sub(embedded, "dist")

    server, err := bff.New(bff.Config{
        Name:   "component-payment",
        Prefix: "/components/payments",
        Origin: "http://component-payment", // a dónde reenvía el apigateway
        Files:  dist,
        ApiURL: "http://apigateway:3300/services",
        ApiKey: os.Getenv("API_KEY"), // token de servicio: nunca llega al navegador
        Routes: []bff.Route{
            {Method: http.MethodPost, Prefix: "/payments/search", Group: "search"},
        },
        IPLimits:      map[string]bff.Limit{bff.AllGroups: {Max: 10, Window: time.Second}},
        SessionLimits: map[string]bff.Limit{"search": {Max: 30, Window: 15 * time.Minute}},
        PublicConfig:  map[string]any{"campaign": os.Getenv("CAMPAIGN")},
    })
    if err != nil {
        panic(err)
    }

    if _, err := event.Load(); err == nil {
        server.Register() // PushStatic + rutas <prefijo>/api/* en el apigateway
    }

    http.ListenAndServe(":3600", server.Handler())
}
```

Pruebas: `go test ./bff/` (con `MemoryStore`; no se probó contra Redis ni NATS).

### 🌍 Cliente HTTP saliente (`request`)

Cliente para llamar a otros servicios. Todas las funciones devuelven `(*request.Body, request.Status)`.

```go
import (
    "time"

    "github.com/celsiainternet/elvis/et"
    "github.com/celsiainternet/elvis/request"
)

header := et.Json{"Content-Type": "application/json", "Authorization": "Bearer " + token}

body, status := request.Post("https://api.example.com/users", header, et.Json{"name": "Ana"})
if !status.Ok {
    return fmt.Errorf("%d %s", status.Code, status.Message)
}

user, err := body.ToJson() // también: ToItem, ToItems, ToArrayJson, ToString, ToInt, ToInt64, ToFloat, ToBool, ToTime
```

| Familia                             | Firma (después del `path`/`method`)                                   | Uso                                                      |
| ----------------------------------- | --------------------------------------------------------------------- | -------------------------------------------------------- |
| `Get/Post/Put/Delete/Patch/Options` | `header[, body]`                                                      | Llamada simple                                           |
| `<Verbo>WithTls`                    | `header[, body], tlsConfig`                                           | mTLS / CA propia (`request.NewTlsConfig(ca, cert, key)`) |
| `<Verbo>WithTimeout`                | `header[, body], timeout, defaultValue`                               | Con límite de tiempo                                     |
| `<Verbo>WithTlsTimeout`             | `header[, body], tlsConfig, timeout, defaultValue`                    | TLS + límite de tiempo                                   |
| `Http` / `HttpWithTimeout`          | `method, path, header, body, tlsConfig[, timeout, defaultValue]`      | Método dinámico                                          |
| `HttpCtx` / `HttpCtxWithTimeout`    | `ctx, method, path, header, body, tlsConfig[, timeout, defaultValue]` | Con `context.Context`                                    |

Comportamiento a tener en cuenta:

- `Content-Type` decide cómo se serializa el body: `application/json` (el valor si el header no viene), `application/x-www-form-urlencoded` o `multipart/form-data`. Con otro tipo no se envía body.
- `timeout == 0` espera sin límite. Si vence el timeout se devuelve `Status{Ok: false, Code: 408, Message: "timeout"}` y un `Body` con `defaultValue`.
- En cualquier otro error (red, método inválido, `Content-Type` inválido) el `*Body` es **`nil`**: revisa `status.Ok` antes de llamar a `body.ToJson()` y compañía.
- En `multipart/form-data`, los valores `request.File{Name, Data}` (o `*request.File`) van como archivo y el resto como texto; el `Content-Type` con el boundary reemplaza al del header.
- Limitación conocida: el timeout abandona el resultado pero no cancela la petición en curso (sigue viva hasta el timeout del cliente, 120 min).

```go
// Con timeout: si tarda más de 3s devuelve 408 y el defaultValue
body, status := request.GetWithTimeout(url, header, 3*time.Second, []byte(`{}`))
```

```go
// Subir un archivo como multipart/form-data
header := et.Json{"Content-Type": "multipart/form-data"}
body, status := request.Post(url, header, et.Json{
    "folder": "actas",
    "file":   request.File{Name: "acta.pdf", Data: data},
})
```

### 🔒 Secretos guardados (`secret`)

Cifra y descifra secretos que un servicio guarda en su base (por ejemplo la contraseña de una base origen) con **AES-256-GCM**. El texto guardado es `"v1:" + base64(nonce || cifrado)`, con un nonce aleatorio en cada cifrado, y la llave es `sha256` del secreto configurado, así que acepta una llave de cualquier largo. Guardar o no el secreto lo decide cada servicio; el paquete solo cifra y descifra. Úsalo en lugar de `utility.EncryptMessage` (CFB con `SECRET` tal cual como llave, sin detectar un texto alterado), que se mantiene sin cambios.

```go
// Llave de la primera variable no vacía: MIGRATION_SECRET o, si no está, SECRET
c, err := secret.FromEnv("MIGRATION_SECRET", "SECRET")
if err != nil {
    return err // secret.ErrKeyRequired
}

stored, err := c.Encrypt(password) // "v1:..."
plain, err := c.Decrypt(stored)    // secret.ErrInvalid si se alteró, la llave cambió o no tiene "v1:"

// Atajos sin crear el Cipher (sin nombres usa SECRET)
stored, err = secret.Encrypt(password, "MIGRATION_SECRET", "SECRET")
plain, err = secret.Decrypt(stored, "MIGRATION_SECRET", "SECRET")

// En tests, llave fija sin pasar por envar (envar guarda el primer valor que lee)
c, _ = secret.New("llave-de-pruebas")
```

- `secret.New(key)` / `secret.FromEnv(names...)` → `(*secret.Cipher, error)`; `secret.EnvKey(names...)` devuelve el valor de la primera variable no vacía.
- Errores: `secret.ErrKeyRequired` (llave vacía) y `secret.ErrInvalid` (sin prefijo, base64 roto, texto alterado u otra llave). Cuando GCM no abre el texto el error es `*secret.InvalidError`: `errors.Is(err, secret.ErrInvalid)` es verdadero y `errors.Unwrap(err)` da el error de GCM. Los servicios los traducen a sus propios mensajes con `errors.Is`.
- Cambiar la llave deja ilegible lo ya guardado: hay que volver a escribir esos secretos.

### 🛡️ Resiliencia

Sistema de reintentos automáticos para operaciones que pueden fallar.

```go
import (
    "github.com/celsiainternet/elvis/et"
    "github.com/celsiainternet/elvis/resilience"
)

// Registrar operación con reintentos
// Configurar con RESILIENCE_TOTAL_ATTEMPTS (default 3) y RESILIENCE_TIME_ATTEMPTS en segundos (default 30)
instance := resilience.Add(
    "",                           // id (vacío = generado automáticamente)
    "email-bienvenida",           // tag
    "Enviar email de bienvenida", // descripción
    et.Json{"user_id": "123"},    // metadata
    "growth",                     // equipo
    "critical",                   // nivel
    func(to, asunto string) error {
        return enviarEmail(to, asunto)
    },
    "juan@ejemplo.com", // arg 1
    "¡Bienvenido!",     // arg 2
)

// Con parámetros personalizados
instance = resilience.AddCustom(
    "",
    "pago",
    "Procesar pago",
    5,               // intentos totales
    10*time.Second,  // tiempo entre intentos
    et.Json{},
    "pagos", "high",
    procesarPago, datoPago,
)

// Control de instancias
resilience.Stop(instance.Id)
resilience.Restart(instance.Id)
```

### 🔁 Workflows

Orquestación de procesos multi-paso con soporte a rollback y expresiones condicionales.

Llama `workflow.Load(store)` al arrancar: conecta a NATS y a Redis y devuelve el error (importar el paquete no conecta). Si nadie conectó, el primer evento del paquete intenta conectar una vez y registra el fallo en el log en vez de hacer panic.

```go
import (
    "time"
    "github.com/celsiainternet/elvis/et"
    "github.com/celsiainternet/elvis/workflow"
)

// Definir el flujo
flow := workflow.New(
    "onboarding-usuario",
    "v1",
    "Onboarding",
    "Proceso completo de alta de usuario",
    func(inst *workflow.Instance, ctx et.Json) (et.Json, error) {
        return et.Json{"iniciado": true}, nil
    },
    false,     // modo debug
    "sistema", // equipo
)

// Resiliencia del flujo
flow.Resilence(3, 30*time.Second, "growth", "critical")

// Agregar pasos
flow.Step("CrearUsuario", "Crear usuario en BD", func(inst *workflow.Instance, ctx et.Json) (et.Json, error) {
    return et.Json{"user_id": utility.UUID()}, nil
}, false) // false = continúa automáticamente

// Rollback del paso anterior
flow.Rollback(func(inst *workflow.Instance, ctx et.Json) (et.Json, error) {
    return et.Json{"revertido": true}, nil
})

flow.Step("EnviarEmail", "Enviar email de bienvenida", func(inst *workflow.Instance, ctx et.Json) (et.Json, error) {
    return et.Json{"email_enviado": true}, nil
}, true) // true = paso de parada (se detiene hasta reanudar)

// Ejecutar instancia
result, err := workflow.Run(
    "",                              // instanceId (vacío = generado automáticamente)
    "onboarding-usuario",            // tag del flow
    -1,                              // step (-1 = ejecutar siguiente paso)
    et.Json{"env": "prod"},          // contexto
    et.Json{"email": "juan@e.com"},  // datos de entrada
    "sistema",
)
```

### 🔔 Eventos del Sistema

Eventos internos que emite la librería y a los que se puede suscribir:

**Event / Workers**
| Canal | Descripción |
|---|---|
| `event:worker` | Se disparó un trabajo (`event.Work`) |
| `event:worker:state` | Cambio de estado de un trabajo (`event.WorkState`) |
| `event:source` | Acción de modelo publicada (`event.Source`) |
| `event:subscribed` | Nueva suscripción registrada |
| `event:requests:overflow` | Desbordamiento de solicitudes |

**Workflows**
| Evento | Descripción |
|---|---|
| `workflow:set` | Se creó o actualizó un flujo |
| `workflow:delete` | Se eliminó un flujo |
| `workflow:status` | Cambio de estado de una instancia |
| `workflow:awaiting` | Instancia en espera |
| `workflow:results` | Resultados disponibles |

**Resiliencia**
| Evento | Descripción |
|---|---|
| `resilience:status` | Cambio de estado de una instancia |
| `resilience:stop` | Detener instancia por id |
| `resilience:restart` | Reiniciar instancia por id |
| `resilience:failed` | Instancia agotó todos los intentos |

**Base de Datos (JDB)**
| Evento | Descripción |
|---|---|
| `sql:error` | Error en consulta SQL |
| `sql:query` | Consulta SQL ejecutada |
| `sql:definition` | DDL ejecutado |
| `sql:command` | Comando DML ejecutado |

**API Gateway (Router)**
| Canal | Descripción |
|---|---|
| `apigateway/set/resolve` | Nueva ruta registrada |
| `apigateway/delete/resolve` | Ruta eliminada |
| `apigateway/reset` | Solicitud de re-sincronización de rutas |
| `apigateway/set/proxy` | Nuevo proxy registrado |
| `apigateway/delete/proxy` | Proxy eliminado |

## ⚙️ Configuración

Variables de entorno que lee Elvis (`envar` carga también un `.env`):

| Variable                    | Paquete       | Default                 | Descripción                                                     |
| --------------------------- | ------------- | ----------------------- | --------------------------------------------------------------- |
| `DB_DRIVER`                 | jdb           | —                       | `postgres`, `mysql` u `oracle`                                  |
| `DB_HOST`                   | jdb           | —                       | Host de la base de datos                                        |
| `DB_PORT`                   | jdb           | `5432`                  | Puerto de la base de datos                                      |
| `DB_NAME`                   | jdb           | —                       | Nombre de la base de datos                                      |
| `DB_USER`                   | jdb           | —                       | Usuario de la base de datos                                     |
| `DB_PASSWORD`               | jdb           | —                       | Contraseña de la base de datos                                  |
| `DB_APPLICATION_NAME`       | jdb           | `elvis`                 | Nombre de la aplicación en PostgreSQL                           |
| `USE_CORE`                  | jdb           | `true`                  | Inicializar tablas core (series, records, recycling)            |
| `REDIS_HOST`                | cache         | —                       | Host de Redis (ej. `localhost:6379`)                            |
| `REDIS_PASSWORD`            | cache         | —                       | Contraseña de Redis                                             |
| `REDIS_DB`                  | cache         | `0`                     | Número de base de datos Redis                                   |
| `NATS_HOST`                 | event         | —                       | URL de conexión NATS                                            |
| `NATS_USER`                 | event         | —                       | Usuario NATS                                                    |
| `NATS_PASSWORD`             | event         | —                       | Contraseña NATS                                                 |
| `SECRET`                    | claim         | `1977`                  | Clave de firma JWT                                              |
| `HOST`                      | jrpc / router | `localhost`             | Host del servicio actual                                        |
| `PORT`                      | servicio      | `3400`                  | Puerto HTTP                                                     |
| `RPC_HOST`                  | jrpc          | `HOST`                  | Host para RPC entre servicios                                   |
| `RPC_PORT`                  | jrpc          | `4200`                  | Puerto RPC                                                      |
| `AUTHORIZATION_METHOD`      | router        | —                       | Método RPC para verificar permisos                              |
| `RESILIENCE_TOTAL_ATTEMPTS` | resilience    | `3`                     | Intentos totales por operación                                  |
| `RESILIENCE_TIME_ATTEMPTS`  | resilience    | `30`                    | Segundos entre reintentos                                       |
| `PIPE_HOST`                 | jrpc          | —                       | Host del proxy RPC único (se combina con `PIPE_PORT`)           |
| `PIPE_PORT`                 | jrpc          | `4200`                  | Puerto del proxy RPC único                                      |
| `RPC_TIMEOUT`               | jrpc          | `600`                   | Segundos de espera de una llamada RPC (también los envíos)      |
| `SEND_RPC`                  | service       | `Service-send.Services` | Paquete RPC de send para `service.Send*`                        |
| `OTP_RPC`                   | service       | `Service-otp.Services`  | Paquete RPC de otp para `service.SendOtp*`                      |
| `STAGE`                     | event         | `local`                 | Prefijo de entorno para canal pipe (`pipe:<stage>:<canal>`)     |
| `PRODUCTION`                | dt            | `true`                  | Habilita persistencia en Redis del cache de objetos `dt.Object` |

## 🔧 Desarrollo

```bash
# Compilar y revisar (la verificación principal: hay pocas pruebas)
go build ./...
go vet ./...

# Pruebas
go test ./...
go test ./secret/ -run TestNombre -v   # un test
go test ./jquery/...                    # las pruebas de jquery están en jquery/test/

# Generador desde esta copia
gofmt -w . && go run ./cmd/create go

# Publicar una versión: crea el tag y hace push (solo cuando se va a publicar)
./version.sh --request   # v1.1.X
```

Hay pruebas en `secret`, `linq` (SQL de `RunQuery`), `jquery/test`, `service` (envíos por RPC), `event` (`ParseErrorReport`), `request`, `queue` y `create/v1` (las plantillas del generador compilan y pasan `gofmt`). En el resto de paquetes `go test ./...` solo comprueba que compilan.

`version.sh` reemplaza la versión del comando de instalación en los dos README pero no hace commit de ese cambio.

Para proyectos con el ORM jdb (layout `internal/models` + `internal/services`) el generador está en el repo jdb: `go run github.com/celsiainternet/jdb/cmd/create go`.

La documentación se mantiene en tres archivos: `README.md` (inglés), este `README.es.md` (la misma estructura en español) y [`spec.md`](spec.md), con los requisitos, su estado verificado y la brecha. El contexto para agentes está en `CLAUDE.md`.

### 📁 Estructura

```
elvis/
├── agentsguide/    # Marco de trabajo para agentes; Install() lo escribe en CLAUDE.md y AGENTS.md
├── authorization/  # Modelo de permisos (linq) con eventos set/del
├── bff/            # Backend for Frontend: SPA embebida, sesión por cookie, CSRF, CSP, límites, proxy al API
├── cache/          # Cliente Redis (Set, Get, Delete, Pub/Sub)
├── claim/          # JWT: generación, validación, invalidación
├── cmd/
│   ├── create/     # CLI del generador (usa create/v1)
│   ├── install/    # Prepara un proyecto consumidor (tidy + marco para agentes)
│   └── crontab/, flow/, jql/  # Ejemplos de los paquetes correspondientes
├── config/         # Carga de configuración
├── console/        # Logging de las aplicaciones: imprime y publica cada entrada como evento `logs` en NATS
├── create/v1/      # Generador de proyectos (plantillas en model.go)
├── crontab/        # Tareas programadas (cron)
├── dt/             # Contador de pasos por resiliencia y caché de objetos respaldado en Redis
├── envar/          # Variables de entorno (carga .env)
├── et/             # Tipos centrales: Json, Item, Items, List, Any
├── event/          # Eventos local (emitter) y distribuido (NATS)
├── file/           # Manejo de archivos
├── health/         # Health check
├── inbox/          # Bandeja de notificaciones por usuario (linq)
├── instances/      # Registro persistente de instancias de workflow/resiliencia en BD
├── jdb/            # Abstracción de base de datos (Postgres/MySQL/Oracle)
├── jquery/         # Traduce un et.Json (from/join/where/...) a SQL SELECT, dialecto intercambiable
├── jrpc/           # RPC TCP entre servicios (net/rpc); Redis guarda el registro de métodos
├── jtls/           # Certificados TLS auto-firmados
├── linq/           # ORM / query builder
├── logs/           # Logging local, para los paquetes de elvis que no pueden importar console
├── mem/            # Caché en memoria con TTL
├── middleware/     # Middleware HTTP chi (auth, cors, logger, etc.)
├── msg/            # Mensajes compartidos
├── queue/          # Cola por lotes en proceso (queue.Queue[T])
├── race/           # Helpers de concurrencia
├── reg/            # Registro de IDs
├── request/        # Cliente HTTP saliente
├── resilience/     # Reintentos automáticos
├── response/       # Helpers de respuesta HTTP
├── router/         # Registro de rutas chi con API Gateway
├── secret/         # Cifrado de secretos guardados (AES-256-GCM, formato v1:)
├── service/        # Envíos (send) y OTP (otp) por RPC, con respaldo a event.Work
├── stdrout/        # Salida estándar / terminal
├── strs/           # Utilidades de strings
├── timezone/       # Zonas horarias
├── utility/        # Utilidades generales (UUID, OTP, crypto, etc.)
├── workflow/       # Orquestación de flujos multi-paso
└── xls/            # Lectura/escritura de Excel (excelize)
```

## 📄 Licencia

Distribuido bajo la licencia MIT. Ver [LICENSE](LICENSE) para más detalles.
