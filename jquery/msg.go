package jquery

const (
	ERR_FROM_REQUIRED     = "atributo 'from' es requerido"
	ERR_ROOT_KEY_INVALID  = "llave raiz no valida en la consulta (%s)"
	ERR_OPERATOR_INVALID  = "operador invalido (%s)"
	ERR_WHERE_INVALID     = "condicion invalida para la columna (%s)"
	ERR_IN_VALUES         = "el operador '%s' requiere un arreglo de valores para la columna (%s)"
	ERR_BETWEEN_VALUES    = "el operador '%s' requiere un arreglo de 2 valores para la columna (%s)"
	ERR_AND_OR_INVALID    = "'%s' debe ser un arreglo de objetos condicion"
	ERR_JOIN_INVALID      = "'join' debe ser un objeto o un arreglo de objetos de join"
	ERR_JOIN_TO_REQUIRED  = "atributo 'to' es requerido en join"
	ERR_JOIN_ON_REQUIRED  = "atributo 'on' es requerido en el join hacia (%s)"
	ERR_JOIN_TYPE_INVALID = "tipo de join invalido (%s)"
)
