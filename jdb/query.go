package jdb

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"strings"

	"github.com/celsiainternet/elvis/et"
	"github.com/celsiainternet/elvis/event"
	"github.com/celsiainternet/elvis/logs"
	"github.com/celsiainternet/elvis/msg"
	"github.com/celsiainternet/elvis/strs"
)

// sqlDebug gates per-query NATS event publishing. Off by default to avoid
// network overhead on every DB call; enable with JDB_SQL_DEBUG=true.
var sqlDebug = os.Getenv("JDB_SQL_DEBUG") == "true"

func TipoSQL(query string) string {
	q := strings.TrimSpace(strings.ToUpper(query))

	parts := strings.Fields(q)
	if len(parts) == 0 {
		return "DESCONOCIDO"
	}

	cmd := parts[0]

	switch cmd {
	case "SELECT":
		return "query"
	case "INSERT", "UPDATE", "DELETE", "MERGE":
		return "command"
	case "CREATE", "ALTER", "DROP", "TRUNCATE":
		return "definition"
	case "GRANT", "REVOKE":
		return "control"
	case "COMMIT", "ROLLBACK", "SAVEPOINT", "SET":
		return "transaction"
	default:
		return "desconocido"
	}
}

// SEGURIDAD (SQLQuote, SQLDDL, SQLParse): NO escapan ni parametrizan y NO son
// seguras para datos no confiables (valores del request). Son helpers de DDL del
// desarrollador:
//   - SQLDDL hace una sustitucion cruda de $N por %v del arg; se usa solo con
//     identificadores y fragmentos DDL definidos por el desarrollador (nombres de
//     tabla/esquema/columna de modelos, tipos, funciones). Sus llamadores en jdb
//     (create.go/drop.go/connect.go) validan los identificadores con
//     ValidIdentifier (identifier.go) antes de armar el SQL; el resto viven en
//     linq/ddl.go y arman indices con identificadores del modelo. No se le debe
//     meter un escape '' generico: romperia DDL legitimo (tipos, defaults).
//   - SQLQuote solo cambia ' por " para incrustar un SQL dentro de otro literal.
//   - SQLParse reinyecta los args en los placeholders $N (via et.Unquote) solo
//     para construir el mensaje de error de queryContext, no para ejecutar.
// Para construir SQL ejecutable con datos del cliente usa Query/Command/... con
// args $N (queryContext ya parametriza).

/**
* SQLQuote
* @param sql string
* @return string
**/
func SQLQuote(sql string) string {
	sql = strings.TrimSpace(sql)

	result := strs.Replace(sql, `'`, `"`)
	result = strs.Trim(result)

	return result
}

/**
* SQLDDL
* @param sql string, args ...any
* @return string
**/
func SQLDDL(sql string, args ...any) string {
	sql = strings.TrimSpace(sql)

	for i, arg := range args {
		old := strs.Format(`$%d`, i+1)
		new := strs.Format(`%v`, arg)
		sql = strings.ReplaceAll(sql, old, new)
	}

	return sql
}

/**
* SQLParse
* @param sql string, args ...any
* @return string
**/
func SQLParse(sql string, args ...any) string {
	for i := range args {
		old := strs.Format(`$%d`, i+1)
		new := strs.Format(`{$%d}`, i+1)
		sql = strings.ReplaceAll(sql, old, new)
	}

	for i, arg := range args {
		old := strs.Format(`{$%d}`, i+1)
		new := strs.Format(`%v`, et.Unquote(arg))
		sql = strings.ReplaceAll(sql, old, new)
	}

	return sql
}

/**
* queryContext
* @param ctx context.Context, sql string, args ...any
* @return *sql.Rows, error
**/
func (s *DB) queryContext(ctx context.Context, sql string, args ...any) (*sql.Rows, error) {
	if s == nil {
		return nil, logs.Alertf(msg.NOT_CONNECT_DB)
	}

	rows, err := s.db.QueryContext(ctx, sql, args...)
	if err != nil {
		// No se publican los args: pueden traer datos del cliente (PII, secretos).
		// Solo se informa cuantos hubo. El sql queda con los placeholders $N.
		event.Publish(EVENT_SQL_ERROR, et.Json{
			"db_name":    s.Dbname,
			"sql":        sql,
			"args_count": len(args),
			"error":      err.Error(),
		})
		sql = SQLParse(sql, args...)
		return nil, fmt.Errorf(msg.ERR_SQL, err.Error(), sql)
	}

	if sqlDebug {
		tp := TipoSQL(sql)
		// Igual que arriba: no se publican los valores de args, solo el conteo.
		event.Publish(fmt.Sprintf("sql:%s", tp), et.Json{
			"db_name":    s.Dbname,
			"sql":        sql,
			"args_count": len(args),
		})
	}

	return rows, nil
}

/**
* DdlContext
* @param ctx context.Context, sql string, args ...any
* @return error
**/
func (d *DB) DdlContext(ctx context.Context, sql string, args ...any) error {
	rows, err := d.queryContext(ctx, sql, args...)
	if err != nil {
		return err
	}

	// Sin Close la conexion nunca vuelve al pool (DB_MAX_OPEN_CONNS, 3 por defecto)
	return rows.Close()
}

func (d *DB) Ddl(sql string, args ...any) error {
	return d.DdlContext(context.Background(), sql, args...)
}

/**
* QueryContext
* @param ctx context.Context, sql string, args ...any
* @return et.Items, error
**/
func (d *DB) QueryContext(ctx context.Context, sql string, args ...any) (et.Items, error) {
	rows, err := d.queryContext(ctx, sql, args...)
	if err != nil {
		return et.Items{}, err
	}
	defer rows.Close()

	return rowsItems(rows), nil
}

/**
* Query
* @param sql string, args ...any
* @return et.Items, error
**/
func (d *DB) Query(sql string, args ...any) (et.Items, error) {
	return d.QueryContext(context.Background(), sql, args...)
}

/**
* QueryOneContext
* @param ctx context.Context, sql string, args ...any
* @return et.Item, error
**/
func (d *DB) QueryOneContext(ctx context.Context, sql string, args ...any) (et.Item, error) {
	result, err := d.QueryContext(ctx, sql, args...)
	if err != nil {
		return et.Item{}, err
	}

	return result.First(), nil
}

/**
* QueryOne
* @param sql string, args ...any
* @return et.Item, error
**/
func (d *DB) QueryOne(sql string, args ...any) (et.Item, error) {
	return d.QueryOneContext(context.Background(), sql, args...)
}

/**
* SourceContext
* @param ctx context.Context, sourceField string, sql string, args ...any
* @return et.Items, error
**/
func (d *DB) SourceContext(ctx context.Context, sourceField string, sql string, args ...any) (et.Items, error) {
	rows, err := d.queryContext(ctx, sql, args...)
	if err != nil {
		return et.Items{}, err
	}
	defer rows.Close()

	return sourceItems(rows, sourceField), nil
}

/**
* Source
* @param sourceField string, sql string, args ...any
* @return et.Items, error
**/
func (d *DB) Source(sourceField string, sql string, args ...any) (et.Items, error) {
	return d.SourceContext(context.Background(), sourceField, sql, args...)
}

/**
* CommandContext
* @param ctx context.Context, sql string, args ...any
* @return et.Items, error
**/
func (d *DB) CommandContext(ctx context.Context, sql string, args ...any) (et.Items, error) {
	rows, err := d.queryContext(ctx, sql, args...)
	if err != nil {
		return et.Items{}, err
	}
	defer rows.Close()

	return rowsItems(rows), nil
}

/**
* Command
* @param sql string, args ...any
* @return et.Items, error
**/
func (d *DB) Command(sql string, args ...any) (et.Items, error) {
	return d.CommandContext(context.Background(), sql, args...)
}

/**
* CommandSourceContext
* @param ctx context.Context, sourceField string, sql string, args ...any
* @return et.Items, error
**/
func (d *DB) CommandSourceContext(ctx context.Context, sourceField string, sql string, args ...any) (et.Items, error) {
	rows, err := d.queryContext(ctx, sql, args...)
	if err != nil {
		return et.Items{}, err
	}
	defer rows.Close()

	return sourceItems(rows, sourceField), nil
}

/**
* CommandSource
* @param sourceField string, sql string, args ...any
* @return et.Items, error
**/
func (d *DB) CommandSource(sourceField string, sql string, args ...any) (et.Items, error) {
	return d.CommandSourceContext(context.Background(), sourceField, sql, args...)
}

/**
* BulckContext
* @param ctx context.Context, sql string, args ...any
* @return error
**/
func (d *DB) BulckContext(ctx context.Context, sql string, args ...any) error {
	rows, err := d.queryContext(ctx, sql, args...)
	if err != nil {
		return err
	}

	// Sin Close la conexion nunca vuelve al pool (DB_MAX_OPEN_CONNS, 3 por defecto)
	return rows.Close()
}

/**
* Bulck
* @param sql string, args ...any
* @return error
**/
func (d *DB) Bulck(sql string, args ...any) error {
	return d.BulckContext(context.Background(), sql, args...)
}

/**
* QueryWithTotalContext: Ejecuta una consulta con COUNT(*) OVER() y devuelve los items y el total.
* @param ctx context.Context, totalField string, sql string, args ...any
* @return et.Items, int, error
**/
func (d *DB) QueryWithTotalContext(ctx context.Context, totalField, sql string, args ...any) (et.Items, int, error) {
	rows, err := d.queryContext(ctx, sql, args...)
	if err != nil {
		return et.Items{}, 0, err
	}
	defer rows.Close()

	items, total := rowsItemsWithTotal(rows, totalField)
	return items, total, nil
}

/**
* QueryWithTotal
* @param totalField string, sql string, args ...any
* @return et.Items, int, error
**/
func (d *DB) QueryWithTotal(totalField, sql string, args ...any) (et.Items, int, error) {
	return d.QueryWithTotalContext(context.Background(), totalField, sql, args...)
}

/**
* SourceWithTotalContext: Como QueryWithTotalContext, pero extrae el campo JSONB source de cada fila.
* @param ctx context.Context, totalField string, sourceField string, sql string, args ...any
* @return et.Items, int, error
**/
func (d *DB) SourceWithTotalContext(ctx context.Context, totalField, sourceField, sql string, args ...any) (et.Items, int, error) {
	rows, err := d.queryContext(ctx, sql, args...)
	if err != nil {
		return et.Items{}, 0, err
	}
	defer rows.Close()

	items, total := sourceItemsWithTotal(rows, totalField, sourceField)
	return items, total, nil
}

/**
* SourceWithTotal
* @param totalField string, sourceField string, sql string, args ...any
* @return et.Items, int, error
**/
func (d *DB) SourceWithTotal(totalField, sourceField, sql string, args ...any) (et.Items, int, error) {
	return d.SourceWithTotalContext(context.Background(), totalField, sourceField, sql, args...)
}

/**
* JQuery
* @param query et.Json
* @return et.Items, error
**/
func (d *DB) JQuery(query et.Json) (et.Items, error) {
	result := et.Items{}
	return result, nil
}
