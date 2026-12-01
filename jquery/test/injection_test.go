package test

import (
	"strings"
	"testing"

	"github.com/celsiainternet/elvis/et"
	"github.com/celsiainternet/elvis/jquery"
)

// injectionPayload cierra la comilla y agrega una condicion siempre verdadera.
const injectionPayload = `x' or '1'='1`

// injectionEscaped es como debe quedar el payload: un solo literal SQL.
const injectionEscaped = `'x'' or ''1''=''1'`

// injectionBroken aparece cuando el payload se sale de la comilla.
const injectionBroken = `'x' or '1'='1'`

func TestJQuery_InjectionValueIsEscaped(t *testing.T) {
	query := et.Json{
		"from": "users",
		"wheres": et.Json{
			"name": et.Json{"eq": injectionPayload},
		},
	}

	sql, err := jquery.JQuery(query)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if strings.Contains(sql, injectionBroken) {
		t.Fatalf("el valor se sale de la comilla (inyeccion posible):\n%s", sql)
	}
	if !strings.Contains(sql, injectionEscaped) {
		t.Fatalf("se esperaba el valor escapado %s en:\n%s", injectionEscaped, sql)
	}
}

func TestJQuery_UnknownRootKeyRejected(t *testing.T) {
	query := et.Json{
		"from":  "users",
		"drop":  "table",
		"bogus": 1,
	}

	if _, err := jquery.JQuery(query); err == nil {
		t.Fatal("se esperaba error por una llave raiz desconocida")
	}
}

func TestJQuery_IdentifierQuoteIsEscaped(t *testing.T) {
	// Un identificador con comilla embebida debe quedar con la comilla duplicada
	// dentro del identificado, sin salirse de las comillas.
	query := et.Json{
		"from":   "users",
		"select": []string{`a"; drop table x; --`},
	}

	sql, err := jquery.JQuery(query)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !strings.Contains(sql, `"a""; drop table x; --"`) {
		t.Fatalf("se esperaba la comilla del identificador duplicada en:\n%s", sql)
	}
}
