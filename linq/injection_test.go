package linq

import (
	"strings"
	"testing"

	"github.com/celsiainternet/elvis/et"
)

/**
* injectionPayload: Valor del log de invoices (29/11): cierra la comilla y agrega una condición siempre verdadera.
**/
const injectionPayload = `1' or '1'='1`

/**
* injectionEscaped: Cómo debe quedar injectionPayload en el SQL para seguir siendo un solo texto.
**/
const injectionEscaped = `'1'' or ''1''=''1'`

/**
* injectionBroken: Fragmento que aparece en el SQL cuando el payload sale de la comilla.
**/
const injectionBroken = `'1' or '1'='1'`

/**
* whereSql: SQL de un SELECT sobre el modelo de prueba con la condición where, sin ejecutarlo.
* @param where *Where
* @return string
**/
func whereSql(where *Where) string {
	return queryTestModel().Select().Where(where).Sql()
}

/**
* assertNotInjected: Falla si el payload sale de la comilla en sql y muestra el SQL armado.
* @param t *testing.T, name, sql string
**/
func assertNotInjected(t *testing.T, name, sql string) {
	t.Helper()
	if strings.Contains(sql, injectionBroken) {
		t.Errorf("%s: el valor sale de la comilla (inyección SQL posible):\n%s", name, sql)
		return
	}
	if !strings.Contains(sql, injectionEscaped) {
		t.Errorf("%s: se esperaba el valor escapado %s en:\n%s", name, injectionEscaped, sql)
	}
}

func TestInjectionUnquote(t *testing.T) {
	got := et.Unquote(injectionPayload)
	if got != injectionEscaped {
		t.Errorf("et.Unquote(%q) = %v; se esperaba %s", injectionPayload, got, injectionEscaped)
	}
}

func TestInjectionColumnIn(t *testing.T) {
	model := queryTestModel()
	sql := whereSql(model.Column("project_id").In("-1", injectionPayload))
	assertNotInjected(t, "Column.In", sql)
}

func TestInjectionColumnEq(t *testing.T) {
	model := queryTestModel()
	sql := whereSql(model.Column("project_id").Eq(injectionPayload))
	assertNotInjected(t, "Column.Eq", sql)
}

func TestInjectionColumnLike(t *testing.T) {
	model := queryTestModel()
	sql := whereSql(model.Column("name").Like(injectionPayload))
	assertNotInjected(t, "Column.Like", sql)
}

func TestInjectionRunQuery(t *testing.T) {
	query := et.Json{
		"wheres": []et.Json{
			{"project_id": et.Json{"in": []string{"-1", injectionPayload}}},
		},
	}
	sql := querySql(t, query)
	assertNotInjected(t, "RunQuery", sql)
}
