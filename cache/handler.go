package cache

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/celsiainternet/elvis/et"
	"github.com/celsiainternet/elvis/logs"
	"github.com/celsiainternet/elvis/msg"
	"github.com/celsiainternet/elvis/response"
	"github.com/celsiainternet/elvis/strs"
	"github.com/celsiainternet/elvis/utility"
	"github.com/redis/go-redis/v9"
)

const IsNil = redis.Nil

/**
* GenId
* @param args ...interface{}
* @return string
**/
func GenId(args ...interface{}) string {
	var keys []string
	for _, arg := range args {
		keys = append(keys, strs.Format(`%v`, arg))
	}

	return strings.Join(keys, ":")
}

/**
* GenKey
* @param args ...interface{}
* @return string
**/
func GenKey(args ...interface{}) string {
	result := GenId(args...)
	return utility.ToBase64(result)
}

/**
* Set
* @param key string, val interface{}, second time.Duration
* @return error
**/
func Set(key string, val interface{}, second time.Duration) error {
	if conn == nil {
		return fmt.Errorf(msg.ERR_NOT_CACHE_SERVICE)
	}

	switch v := val.(type) {
	case et.Json:
		value := v.ToString()
		return SetCtx(conn.ctx, key, value, second)
	case et.Items:
		value := v.ToString()
		return SetCtx(conn.ctx, key, value, second)
	case et.Item:
		value := v.ToString()
		return SetCtx(conn.ctx, key, value, second)
	case int:
		value := fmt.Sprintf(`%d`, v)
		return SetCtx(conn.ctx, key, value, second)
	case int64:
		value := fmt.Sprintf(`%d`, v)
		return SetCtx(conn.ctx, key, value, second)
	case float64:
		value := fmt.Sprintf(`%f`, v)
		return SetCtx(conn.ctx, key, value, second)
	case bool:
		value := fmt.Sprintf(`%t`, v)
		return SetCtx(conn.ctx, key, value, second)
	case []byte:
		value := string(v)
		return SetCtx(conn.ctx, key, value, second)
	case time.Time:
		value := v.Format(time.RFC3339)
		return SetCtx(conn.ctx, key, value, second)
	case time.Duration:
		value := v.String()
		return SetCtx(conn.ctx, key, value, second)
	case string:
		return SetCtx(conn.ctx, key, v, second)
	default:
		s, ok := v.(string)
		if ok {
			return SetCtx(conn.ctx, key, s, second)
		}
	}

	return nil
}

/**
* Get
* @param key string, def string
* @return string, error
**/
func Get(key, def string) (string, error) {
	if conn == nil {
		return def, fmt.Errorf(msg.ERR_NOT_CACHE_SERVICE)
	}

	return GetCtx(conn.ctx, key, def)
}

/**
* Exists
* @param key string
* @return bool
**/
func Exists(key string) bool {
	if conn == nil {
		return false
	}

	return ExistsCtx(conn.ctx, key)
}

/**
* Delete
* @param key string
* @return int64, error
**/
func Delete(key string) (int64, error) {
	if conn == nil {
		return 0, fmt.Errorf(msg.ERR_NOT_CACHE_SERVICE)
	}

	return DeleteCtx(conn.ctx, key)
}

/**
* DeleteByPrefix
* @param prefix string
* @return error
**/
func DeleteByPrefix(prefix string) error {
	return DeleteByPrefixCtx(conn.ctx, prefix)
}

/**
* Expire
* @param key string, second time.Duration
* @return error
**/
func Expire(key string, second time.Duration) error {
	return ExpireCtx(conn.ctx, key, second)
}

/**
* Incr
* @param key string, second time.Duration (second)
* @return int64
**/
func Incr(key string, second time.Duration) int64 {
	return IncrCtx(conn.ctx, key, second)
}

/**
* Decr
* @param key string
* @return int64
**/
func Decr(key string) int64 {
	return DecrCtx(conn.ctx, key)
}

/**
* All
* @return int64, error
**/
func All() (int64, error) {
	total, err := conn.DBSize(conn.ctx).Result()
	if err != nil {
		return 0, err
	}
	return total, nil
}

/**
* LPush
* @param key string, val string
* @return error
**/
func LPush(key, val string) error {
	if conn == nil {
		return fmt.Errorf(msg.ERR_NOT_CACHE_SERVICE)
	}

	return LPushCtx(conn.ctx, key, val)
}

/**
* LRem
* @param key string, val string
* @return error
**/
func LRem(key, val string) error {
	if conn == nil {
		return fmt.Errorf(msg.ERR_NOT_CACHE_SERVICE)
	}

	return LRemCtx(conn.ctx, key, val)
}

/**
* LRange
* @param key string, start int64, stop int64
* @return []string, error
**/
func LRange(key string, start, stop int64) ([]string, error) {
	if conn == nil {
		return []string{}, fmt.Errorf(msg.ERR_NOT_CACHE_SERVICE)
	}

	return LRangeCtx(conn.ctx, key, start, stop)
}

/**
* LTrim
* @param key string, start int64, stop int64
* @return error
**/
func LTrim(key string, start, stop int64) error {
	if conn == nil {
		return fmt.Errorf(msg.ERR_NOT_CACHE_SERVICE)
	}

	return LTrimCtx(conn.ctx, key, start, stop)
}

/**
* SetH
* @param key string, val interface{}
* @return error
**/
func SetH(key string, val interface{}) error {
	return Set(key, val, time.Hour*1)
}

/**
* SetD
* @param key string, val interface{}
* @return error
**/
func SetD(key string, val interface{}) error {
	return Set(key, val, time.Hour*24)
}

/**
* SetW
* @param key string, val interface{}
* @return error
**/
func SetW(key string, val interface{}) error {
	return Set(key, val, time.Hour*24*7)
}

/**
* SetM
* @param key string, val interface{}
* @return error
**/
func SetM(key string, val interface{}) error {
	return Set(key, val, time.Hour*24*30)
}

/**
* SetY
* @param key string, interface{}
* @return error
**/
func SetY(key string, val interface{}) error {
	return Set(key, val, time.Hour*24*365)
}

/**
* Empty
* @return error
**/
func Empty(match string) error {
	if conn == nil {
		return fmt.Errorf(msg.ERR_NOT_CACHE_SERVICE)
	}

	iter := conn.Scan(conn.ctx, 0, match, 0).Iterator()
	for iter.Next(conn.ctx) {
		key := iter.Val()
		DeleteCtx(conn.ctx, key)
	}

	return nil
}

/**
* More
* @param key string, time.Duration
* @return int
**/
func More(key string, second time.Duration) int {
	n, err := Get(key, "")
	if err != nil {
		n = "0"
	}

	if n == "" {
		n = "0"
	}

	val, err := strconv.Atoi(n)
	if err != nil {
		return 0
	}

	val++
	Set(key, strs.Format(`%d`, val), second)

	return val
}

/**
* HSet
* @param key string, map[string]string
* @return error
**/
func HSet(key string, val map[string]string) error {
	if conn == nil {
		return fmt.Errorf(msg.ERR_NOT_CACHE_SERVICE)
	}

	return HSetCtx(conn.ctx, key, val)
}

/**
* HGet
* @param key string
* @return map[string]string, error
**/
func HGet(key string) (map[string]string, error) {
	if conn == nil {
		return map[string]string{}, fmt.Errorf(msg.ERR_NOT_CACHE_SERVICE)
	}

	return HGetCtx(conn.ctx, key)
}

/**
* HSetAtrib
* @param key string, atr string, val string
* @return error
**/
func HSetAtrib(key, atr, val string) error {
	if conn == nil {
		return fmt.Errorf(msg.ERR_NOT_CACHE_SERVICE)
	}

	return HSetCtx(conn.ctx, key, map[string]string{atr: val})
}

/**
* HGetAtrib
* @param key string, atr string
* @return string, error
**/
func HGetAtrib(key, atr string) (string, error) {
	if conn == nil {
		return "", fmt.Errorf(msg.ERR_NOT_CACHE_SERVICE)
	}

	atribs, err := HGetCtx(conn.ctx, key)
	if err != nil {
		return "", err
	}

	for k, v := range atribs {
		if k == atr {
			return v, nil
		}
	}

	return "", nil
}

/**
* HDelete
* @param key string, atr string
* @return error
**/
func HDelete(key, atr string) error {
	if conn == nil {
		return fmt.Errorf(msg.ERR_NOT_CACHE_SERVICE)
	}

	return HDeleteCtx(conn.ctx, key, atr)
}

/**
* SetVerify
* @param device string, key string, val string, duration time.Duration
* @return error
**/
func SetVerify(device, key, val string, duration time.Duration) error {
	key = GenKey("verify", device, key)
	return Set(key, val, duration)
}

/**
* GetVerify
* @param device string, key string
* @return string, error
**/
func GetVerify(device string, key string) (string, error) {
	key = GenKey("verify", device, key)
	result, err := Get(key, "")
	if err != nil {
		return "", err
	}

	return result, nil
}

/**
* DeleteVerify
* @param device string, key string
* @return int64, error
**/
func DeleteVerify(device string, key string) (int64, error) {
	key = GenKey("verify", device, key)
	return Delete(key)
}

/**
* AllCache
* @param device string, key string, val string
* @return error
**/
func AllCache(search string, page, rows int) (et.List, error) {
	if conn == nil {
		return et.List{}, fmt.Errorf(msg.ERR_NOT_CACHE_SERVICE)
	}

	var cursor uint64
	var count int64
	var items et.Items = et.Items{}
	offset := (page - 1) * rows
	cursor = uint64(offset)
	count = int64(rows)

	iter := conn.Scan(conn.ctx, cursor, search, count).Iterator()
	for iter.Next(conn.ctx) {
		key := iter.Val()
		items.Result = append(items.Result, et.Json{"key": key})
		items.Count++
	}

	return items.ToList(items.Count, page, rows), nil
}

/**
* GetInt
* @param key string
* @return int64, error
**/
func GetInt(key string) (int, error) {
	if conn == nil {
		return 0, fmt.Errorf(msg.ERR_NOT_CACHE_SERVICE)
	}

	val, err := Get(key, "0")
	if err != nil {
		return 0, err
	}

	result, err := strconv.Atoi(val)
	if err != nil {
		return 0, err
	}

	return result, nil
}

/**
* GetInt64
* @param key string
* @return int64, error
**/
func GetInt64(key string) (int64, error) {
	if conn == nil {
		return 0, fmt.Errorf(msg.ERR_NOT_CACHE_SERVICE)
	}

	val, err := Get(key, "0")
	if err != nil {
		return 0, err
	}

	result, err := strconv.ParseInt(val, 10, 64)
	if err != nil {
		return 0, err
	}

	return result, nil
}

/**
* GetFloat
* @param key string
* @return float64, error
**/
func GetFloat(key string) (float64, error) {
	if conn == nil {
		return 0, fmt.Errorf(msg.ERR_NOT_CACHE_SERVICE)
	}

	val, err := Get(key, "0")
	if err != nil {
		return 0, err
	}

	result, err := strconv.ParseFloat(val, 64)
	if err != nil {
		return 0, err
	}

	return result, nil
}

/**
* @param key string
* @return bool, error
**/
func GetBool(key string) (bool, error) {
	if conn == nil {
		return false, fmt.Errorf(msg.ERR_NOT_CACHE_SERVICE)
	}

	val, err := Get(key, "0")
	if err != nil {
		return false, err
	}

	result, err := strconv.ParseBool(val)
	if err != nil {
		return false, err
	}

	return result, nil
}

/**
* GetJson
* @param key string
* @return Json, error
**/
func GetJson(key string) (et.Json, error) {
	if conn == nil {
		return et.Json{}, fmt.Errorf(msg.ERR_NOT_CACHE_SERVICE)
	}

	_default := ""
	val, err := Get(key, _default)
	if err != nil {
		return et.Json{}, err
	}

	if val == _default {
		return et.Json{}, nil
	}

	var result et.Json
	err = result.Scan(val)
	if err != nil {
		return et.Json{}, err
	}

	return result, nil
}

/**
* GetItem
* @param key string
* @return Item, error
**/
func GetItem(key string) (et.Item, error) {
	if conn == nil {
		return et.Item{}, fmt.Errorf(msg.ERR_NOT_CACHE_SERVICE)
	}

	_default := ""
	val, err := Get(key, _default)
	if err != nil {
		return et.Item{}, err
	}

	if val == _default {
		return et.Item{}, nil
	}

	var result et.Item
	err = json.Unmarshal([]byte(val), &result)
	if err != nil {
		return et.Item{}, err
	}

	return result, nil
}

/**
* GetItems
* @param key string
* @return Items, error
**/
func GetItems(key string) (et.Items, error) {
	if conn == nil {
		return et.Items{}, fmt.Errorf(msg.ERR_NOT_CACHE_SERVICE)
	}

	_default := ""
	val, err := Get(key, _default)
	if err != nil {
		return et.Items{}, err
	}

	if val == _default {
		return et.Items{}, nil
	}

	var result et.Items
	err = json.Unmarshal([]byte(val), &result)
	if err != nil {
		return et.Items{}, err
	}

	return result, nil
}

/**
* HandlerAll
* @param w http.ResponseWriter, r *http.Request
**/
func HandlerAll(w http.ResponseWriter, r *http.Request) {
	query := response.GetQuery(r)
	search := query.Str("search")
	page := query.ValInt(1, "page")
	rows := query.ValInt(30, "rows")

	result, err := AllCache(search, page, rows)
	if logs.Alert(err) != nil {
		response.HTTPError(w, r, http.StatusInternalServerError, err.Error())
		return
	}

	response.JSON(w, r, http.StatusOK, result)
}

/**
* HandlerGet
* @param w http.ResponseWriter, r *http.Request
**/
func HandlerGet(w http.ResponseWriter, r *http.Request) {
	query := response.GetQuery(r)
	key := query.Str("key")

	result, err := Get(key, "")
	if logs.Alert(err) != nil {
		response.HTTPError(w, r, http.StatusInternalServerError, err.Error())
		return
	}

	response.JSON(w, r, http.StatusOK, result)
}

/**
* HandlerDelete
* @param w http.ResponseWriter, r *http.Request
**/
func HandlerDelete(w http.ResponseWriter, r *http.Request) {
	query := response.GetQuery(r)
	key := query.Str("key")

	result, err := Delete(key)
	if logs.Alert(err) != nil {
		response.HTTPError(w, r, http.StatusInternalServerError, err.Error())
		return
	}

	response.JSON(w, r, http.StatusOK, result)
}
