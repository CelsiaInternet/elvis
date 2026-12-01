package jdb

import (
	"fmt"
	"regexp"
	"strings"
)

// msgIdentifierInvalid es el error que devuelve ValidIdentifier. Se mantiene
// local a jdb para no ampliar el paquete compartido elvis/msg.
const msgIdentifierInvalid = `identificador SQL no valido: %s`

// reIdentifier acepta una parte de identificador SQL sin comillas: inicia con
// letra o guion bajo (los campos del nucleo usan _IDT, _STATE) y sigue con
// letras, digitos o guion bajo. Cubre los nombres de modelo en MAYUSCULAS
// (PROJECT_ID) y de esquema en minuscula (core). No admite guiones, espacios,
// comillas, punto y coma, parentesis ni ningun otro metacaracter.
var reIdentifier = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

/**
* ValidIdentifier: Valida un identificador SQL; admite calificado esquema.tabla.
* @param name string
* @return string, error
**/
func ValidIdentifier(name string) (string, error) {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return "", fmt.Errorf(msgIdentifierInvalid, name)
	}

	// Un identificador calificado (esquema.tabla) se valida parte por parte.
	for _, part := range strings.Split(trimmed, ".") {
		if !reIdentifier.MatchString(part) {
			return "", fmt.Errorf(msgIdentifierInvalid, name)
		}
	}

	return trimmed, nil
}

/**
* validIdentifiers: Valida varios identificadores y devuelve el primer error.
* @param names ...string
* @return error
**/
func validIdentifiers(names ...string) error {
	for _, name := range names {
		if _, err := ValidIdentifier(name); err != nil {
			return err
		}
	}

	return nil
}
