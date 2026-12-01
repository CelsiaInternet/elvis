package et

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"time"

	"github.com/celsiainternet/elvis/logs"
	"github.com/celsiainternet/elvis/strs"
	"github.com/celsiainternet/elvis/utility"
)

/**
**/
func unquote(str string) string {
	result, err := strconv.Unquote(str)
	if err != nil {
		result = str
	}

	return result
}

// quote (usado por Quote, p.ej. para el valor del jsonb_set en linq.SqlUpdate)
// elimina por completo la comilla simple del valor, así que el resultado nunca
// puede salirse de un literal SQL entre comillas simples: no necesita el mismo
// escape por duplicado que Unquote (que sí conserva el texto y por eso lo duplica).
func quote(str string) string {
	result := strconv.Quote(str)
	result = strs.Replace(result, `'`, ``)

	return result
}

func Unquote(val interface{}) any {
	switch v := val.(type) {
	case string:
		s := strings.ReplaceAll(unquote(v), `'`, `''`)
		return strs.Format(`'%s'`, s)
	case int:
		return v
	case float64:
		return v
	case float32:
		return v
	case int16:
		return v
	case int32:
		return v
	case int64:
		return v
	case bool:
		return v
	case time.Time:
		value := v.Format("2006-01-02 15:04:05")
		return strs.Format(`'%s'`, value)
	case Json:
		value := v.ToUnquote()
		return strs.Format(`%s`, value)
	case []Json:
		parts := make([]string, len(v))
		for i, _v := range v {
			parts[i] = Json(_v).ToUnquote()
		}
		return `'[` + strings.Join(parts, ", ") + `]'`
	case []interface{}:
		parts := make([]string, len(v))
		for i, _v := range v {
			parts[i] = fmt.Sprintf(`%v`, Unquote(_v))
		}
		return `'[` + strings.Join(parts, ", ") + `]'`
	case map[string]interface{}:
		j := Json(v)
		value := j.ToUnquote()
		return strs.Format(`%s`, value)
	case []map[string]interface{}:
		parts := make([]string, len(v))
		for i, _v := range v {
			parts[i] = Json(_v).ToUnquote()
		}
		return `'[` + strings.Join(parts, ", ") + `]'`
	case []uint8:
		b := []byte(val.([]uint8))
		return fmt.Sprintf("'\\x%s'", hex.EncodeToString(b))
	case nil:
		return strs.Format(`%s`, "NULL")
	default:
		logs.Errorf("Quote", "Not quoted type:%v value:%v", reflect.TypeOf(v), v)
		return val
	}
}

func Quote(val interface{}) any {
	switch v := val.(type) {
	case string:
		return strs.Format(`%s`, quote(v))
	case int:
		return v
	case float64:
		return v
	case float32:
		return v
	case int16:
		return v
	case int32:
		return v
	case int64:
		return v
	case bool:
		return strs.Format(`"%v"`, v)
	case time.Time:
		return strs.Format(`"%s"`, v.Format("2006-01-02 15:04:05"))
	case Json:
		j := Json(v)
		return strs.Format(`%s`, j.ToQuote())
	case []Json:
		var r string
		for i, _v := range v {
			j := Json(_v)
			if i == 0 {
				r = strs.Format(`%s`, j.ToQuote())
			} else {
				r = strs.Format(`%s, %s`, r, j.ToQuote())
			}
		}
		return strs.Format(`[%s]`, r)
	case []interface{}:
		var r string
		for i, _v := range v {
			q := Quote(_v)
			if i == 0 {
				r = strs.Format(`%v`, q)
			} else {
				r = strs.Format(`%s, %v`, r, q)
			}
		}
		return strs.Format(`[%s]`, r)
	case map[string]interface{}:
		j := Json(v)
		return strs.Format(`%s`, j.ToQuote())
	case []map[string]interface{}:
		var r string
		for i, _v := range v {
			j := Json(_v)
			if i == 0 {
				r = strs.Format(`%s`, j.ToQuote())
			} else {
				r = strs.Format(`%s, %s`, r, j.ToQuote())
			}
		}
		return strs.Format(`[%s]`, r)
	case []uint8:
		b := []byte(val.([]uint8))
		return fmt.Sprintf("'\\x%s'", hex.EncodeToString(b))
	case nil:
		return strs.Format(`%s`, "NULL")
	default:
		logs.Errorf("Quote", "Not double quoted type:%v value:%v", reflect.TypeOf(v), v)
		return val
	}
}

func ToUnit8Json(src interface{}) Json {
	result, err := ToJson(src)
	if err != nil {
		return nil
	}

	return result
}

func ToJson(src interface{}) (Json, error) {
	var ba []byte
	switch v := src.(type) {
	case []byte:
		ba = v
	case string:
		ba = []byte(v)
	case Json:
		return v, nil
	case map[string]interface{}:
		r := Json{}
		for k, v := range v {
			r[k] = v
		}
		return r, nil
	default:
		return nil, logs.Errorf("ToJson", "Failed ToJson value: %v type: %v", src, reflect.TypeOf(v))
	}

	t := map[string]interface{}{}
	err := json.Unmarshal(ba, &t)
	if err != nil {
		return nil, err
	}

	return Json(t), nil
}

func ToJsonArray(vals []interface{}) ([]Json, error) {
	result := make([]Json, 0, len(vals))
	for _, val := range vals {
		v, err := ToJson(val)
		if err != nil {
			return nil, err
		}

		result = append(result, v)
	}

	return result, nil
}

func ToString(val interface{}) string {
	s, err := json.Marshal(val)
	if err != nil {
		return ""
	}

	return string(s)
}

func ByteToJson(scr interface{}) Json {
	var result Json
	result.Scan(scr)

	return result
}

func ArrayToString(vals []Json) string {
	jsonData, err := json.Marshal(vals)
	if err != nil {
		return "[]"
	}

	return string(jsonData)
}

/**
**/
func Val(data Json, _default any, atribs ...string) any {
	var result any
	var ok bool

	for i, atrib := range atribs {
		if i == 0 {
			result, ok = data[atrib]
			if !ok {
				return _default
			}
		} else {
			switch v := result.(type) {
			case Json:
				data, err := ToJson(v)
				if err != nil {
					return _default
				}

				result, ok = data[atrib]
				if !ok {
					return _default
				}
			case []interface{}:
				data, err := ToJson(v)
				if err != nil {
					return _default
				}

				result, ok = data[atrib]
				if !ok {
					return _default
				}
			case map[string]interface{}:
				data, err := ToJson(v)
				if err != nil {
					return _default
				}

				result, ok = data[atrib]
				if !ok {
					return _default
				}
			default:
				logs.Errorf("Val", "Type (%v) value:%v", reflect.TypeOf(v), v)
				return _default
			}
		}
		if result == nil {
			return _default
		}
	}

	return result
}

func ApendJson(m Json, n Json) Json {
	result := m
	for k, v := range n {
		result[k] = v
	}

	return result
}

const maxJsonDepth = 32

/**
* IsDiferent: Indica si algún valor de b no está en a o es distinto.
**/
func IsDiferent(a, b Json) bool {
	return isDiferent(a, b, 0)
}

func isDiferent(a, b Json, depth int) bool {
	if depth > maxJsonDepth {
		return false
	}

	for k, new := range b {
		old := a[k]

		if old == nil {
			return true
		} else {
			switch v := old.(type) {
			case Json:
				_new, err := ToJson(new)
				if err != nil {
					logs.Errorf("IsDiferent", "err:%v", err)
					return false
				}
				return isDiferent(v, _new, depth+1)
			case map[string]interface{}:
				_old, err := ToJson(old)
				if err != nil {
					logs.Errorf("IsDiferent", "err:%v", err)
					return false
				}
				_new, err := ToJson(new)
				if err != nil {
					logs.Errorf("IsDiferent", "err:%v", err)
					return false
				}
				return isDiferent(_old, _new, depth+1)
			default:
				if strs.Format(`%v`, old) != strs.Format(`%v`, new) {
					return true
				}
			}
		}
	}

	return false
}

/**
* IsChange: Indica si algún valor de b que está en a cambió.
**/
func IsChange(a, b Json) bool {
	return isChange(a, b, 0)
}

func isChange(a, b Json, depth int) bool {
	if depth > maxJsonDepth {
		return false
	}

	for k, new := range b {
		old := a[k]

		if old != nil {
			switch v := old.(type) {
			case Json:
				_new, err := ToJson(new)
				if err != nil {
					logs.Errorf("IsChange", "err:%v", err)
					return false
				}
				return isChange(v, _new, depth+1)
			case map[string]interface{}:
				_old, err := ToJson(old)
				if err != nil {
					logs.Errorf("IsChange", "err:%v", err)
					return false
				}
				_new, err := ToJson(new)
				if err != nil {
					logs.Errorf("IsChange", "err:%v", err)
					return false
				}
				return isChange(_old, _new, depth+1)
			default:
				if strs.Format(`%v`, old) != strs.Format(`%v`, new) {
					return true
				}
			}
		}
	}

	return false
}

func Update(a, b Json) (Json, bool) {
	var change bool
	var result Json = Json{}

	for k, val := range a {
		result[k] = val
	}

	for k, new := range b {
		old := result[k]

		if old != nil {
			switch v := new.(type) {
			case Json:
				_old, err := ToJson(old)
				if err != nil {
					logs.Errorf("Update", "err:%v", err)
				}
				_new, ch := Update(_old, v)
				if !change {
					change = ch
				}
				result[k] = _new
			case map[string]interface{}:
				_old, err := ToJson(old)
				if err != nil {
					logs.Errorf("Update", "err:%v", err)
				}
				_new, ch := Update(_old, v)
				if !change {
					change = ch
				}
				result[k] = _new
			case []map[string]interface{}:
				result[k] = v
			default:
				if !change {
					change = old != v
				}
				result[k] = v
			}
		}
	}

	return result, change
}

func Merge(a, b Json) (Json, bool) {
	var change bool
	var result Json = Json{}

	for k, val := range a {
		result[k] = val
	}

	for k, new := range b {
		old := a[k]

		if old == nil {
			result[k] = new
		} else if new != nil {
			switch v := new.(type) {
			case Json:
				_old, err := ToJson(old)
				if err != nil {
					logs.Errorf("Merge", "err:%v", err)
				}
				_new, ch := Merge(_old, v)
				if !change {
					change = ch
				}
				result[k] = _new
			case map[string]interface{}:
				_old, err := ToJson(old)
				if err != nil {
					logs.Errorf("Merge", "err:%v", err)
				}
				_new, ch := Merge(_old, v)
				if !change {
					change = ch
				}
				result[k] = _new
			case []map[string]interface{}:
				result[k] = v
			default:
				if !change {
					change = old != v
				}
				result[k] = v
			}
		}
	}

	return result, change
}

func OkOrNotJson(condition bool, ok Json, not Json) Json {
	if condition {
		return ok
	} else {
		return not
	}
}

/**
* PayloadEncoded
* @param data Json
* @return string
**/
func PayloadEncoded(data Json) string {
	result := utility.ToBase64(data.ToString())

	return result
}

/**
* PayloadDecoded
* @param token string
* @return Json, error
**/
func PayloadDecoded(token string) (Json, error) {
	data := utility.FromBase64(token)
	result, err := Object(data)
	if err != nil {
		return Json{}, err
	}

	return result, nil
}

func GetChanges(a, b Json) Json {
	result := Json{}
	for k, v := range b {
		if a[k] != v {
			result[k] = Json{
				"old": a[k],
				"new": v,
			}
		}
	}

	return result
}
