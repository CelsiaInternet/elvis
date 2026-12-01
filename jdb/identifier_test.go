package jdb

import "testing"

// F-99: ValidIdentifier debe aceptar los identificadores reales de los modelos
// (esquema.tabla calificado, nombres en MAYUSCULAS, con guion bajo) y rechazar
// cualquier intento de inyeccion por el nombre de un objeto DDL.
func TestValidIdentifier(t *testing.T) {
	valid := []string{
		"core.USERS",
		"PROJECT_ID",
		"_IDT",
		"_STATE",
		"core",
		"USERS",
		"public.MY_TABLE_01",
	}
	for _, name := range valid {
		got, err := ValidIdentifier(name)
		if err != nil {
			t.Errorf("ValidIdentifier(%q) devolvio error inesperado: %v", name, err)
			continue
		}
		if got != name {
			t.Errorf("ValidIdentifier(%q) = %q; se esperaba %q", name, got, name)
		}
	}

	invalid := []string{
		`x"; drop table y; --`,
		`a' or '1'='1`,
		`core.USERS; DROP TABLE core.USERS`,
		`users--`,
		`tab le`,
		`1BADSTART`,
		`a-b`,
		`core..USERS`,
		"",
		`   `,
		`f()`,
		`a,b`,
	}
	for _, name := range invalid {
		if _, err := ValidIdentifier(name); err == nil {
			t.Errorf("ValidIdentifier(%q) deberia haber fallado y no fallo", name)
		}
	}
}

func TestValidIdentifiers(t *testing.T) {
	if err := validIdentifiers("core", "USERS", "PROJECT_ID"); err != nil {
		t.Errorf("validIdentifiers con nombres validos devolvio error: %v", err)
	}
	if err := validIdentifiers("core", "a' or '1'='1"); err == nil {
		t.Error("validIdentifiers deberia fallar cuando un nombre es invalido")
	}
}
