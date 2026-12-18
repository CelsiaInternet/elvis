package middleware

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/celsiainternet/elvis/cache"
	"github.com/celsiainternet/elvis/claim"
	"github.com/celsiainternet/elvis/envar"
	"github.com/celsiainternet/elvis/et"
	"github.com/celsiainternet/elvis/event"
	lg "github.com/celsiainternet/elvis/stdrout"
	"github.com/celsiainternet/elvis/strs"
	"github.com/celsiainternet/elvis/timezone"
	"github.com/celsiainternet/elvis/utility"
)

var (
	hostName, _ = os.Hostname()
	serviceName = "telemetry"
)

const (
	TELEMETRY                = "telemetry"
	TELEMETRY_LOG            = "telemetry:log"
	TELEMETRY_OVERFLOW       = "telemetry:overflow"
	TELEMETRY_TOKEN_LAST_USE = "telemetry:token:last_use"
	STATUS_PENDING           = "pending"
	STATUS_OPERATIVE         = "operative"
	STATUS_FAILED            = "failed"
	// Largo de la huella del token (caracteres hex del sha256). Debe coincidir con la ingesta de catalog.
	TOKEN_HASH_LEN = 16
)

type Result struct {
	Ok     bool        `json:"ok"`
	Result interface{} `json:"result"`
}

type ResponseWriterWrapper struct {
	http.ResponseWriter
	Size        int
	StatusCode  int
	wroteHeader bool
}

/**
* WriteHeader: Guarda el primer status escrito (como net/http, ignora los siguientes) y lo pasa al writer.
* @param statusCode int
**/
func (rw *ResponseWriterWrapper) WriteHeader(statusCode int) {
	if !rw.wroteHeader {
		rw.StatusCode = statusCode
		rw.wroteHeader = true
	}
	rw.ResponseWriter.WriteHeader(statusCode)
}

/**
* Write: Escribe el cuerpo; sin WriteHeader previo el status es 200, como en net/http.
* @param b []byte
* @return int, error
**/
func (rw *ResponseWriterWrapper) Write(b []byte) (int, error) {
	if !rw.wroteHeader {
		rw.StatusCode = http.StatusOK
		rw.wroteHeader = true
	}
	size, err := rw.ResponseWriter.Write(b)
	rw.Size += size
	return size, err
}

/**
* Unwrap: Writer original, para http.ResponseController (Flush, Hijack).
* @return http.ResponseWriter
**/
func (rw *ResponseWriterWrapper) Unwrap() http.ResponseWriter {
	return rw.ResponseWriter
}

/**
* SetServiceName
* @param name string
**/
func SetServiceName(name string) {
	serviceName = name
}

type Metrics struct {
	TimeStamp    time.Time     `json:"timestamp"`
	ServiceName  string        `json:"service_name"`
	ServiceId    string        `json:"service_id"`
	RemoteAddr   string        `json:"remote_addr"`
	TokenHash    string        `json:"token_hash"`
	ClientId     string        `json:"client_id"`
	App          string        `json:"app"`
	Device       string        `json:"device"`
	Scheme       string        `json:"scheme"`
	Host         string        `json:"host"`
	Method       string        `json:"method"`
	Path         string        `json:"path"`
	StatusCode   int           `json:"status_code"`
	ResponseSize int           `json:"response_size"`
	SearchTime   time.Duration `json:"search_time"`
	ResponseTime time.Duration `json:"response_time"`
	Latency      time.Duration `json:"latency"`
	AppName      string        `json:"app_name"`
	OverLimit    bool          `json:"over_limit"`
	// Conexión de larga duración (WebSocket, F-144): solo se publican si hubo upgrade (CallUpgrade).
	// Duration es el tiempo total de la conexión, desde TimeStamp hasta el cierre; RequestSize son los
	// bytes cliente->servicio. En una conexión ResponseSize son los bytes servicio->cliente y Latency
	// y ResponseTime miden solo el handshake (hasta el 101).
	Duration    time.Duration `json:"duration,omitempty"`
	RequestSize int           `json:"request_size,omitempty"`
	key         string
	mark        time.Time
	metrics     Telemetry
	upgraded    bool
}

/**
* ToJson
* @return et.Json
**/
func (m *Metrics) ToJson() et.Json {
	result := et.Json{
		"timestamp":     strs.FormatDateTime("02/01/2006 03:04:05 PM", m.TimeStamp),
		"service_id":    m.ServiceId,
		"remote_addr":   m.RemoteAddr,
		"token_hash":    m.TokenHash,
		"scheme":        m.Scheme,
		"host":          m.Host,
		"method":        m.Method,
		"path":          m.Path,
		"status_code":   m.StatusCode,
		"search_time":   m.SearchTime,
		"response_time": m.ResponseTime,
		"latency":       m.Latency,
		"response_size": m.ResponseSize,
		"metric":        m.metrics.ToJson(),
		"app_name":      m.AppName,
	}
	// Identidad del token (F-117): opcional, solo si el request venía autenticado.
	if m.ClientId != "" {
		result["client_id"] = m.ClientId
	}
	if m.App != "" {
		result["app"] = m.App
	}
	if m.Device != "" {
		result["device"] = m.Device
	}
	// Conexión de larga duración (F-144): opcional, solo si hubo upgrade; un request HTTP no los lleva.
	if m.upgraded {
		result["duration"] = m.Duration
		result["request_size"] = m.RequestSize
	}

	return result
}

type Telemetry struct {
	TimeStamp         string
	ServiceName       string
	Method            string
	Path              string
	RequestsPerSecond int64
	RequestsPerMinute int64
	RequestsPerHour   int64
	RequestsPerDay    int64
	RequestsLimit     int64
}

/**
* ToJson
* @return et.Json
**/
func (m *Telemetry) ToJson() et.Json {
	return et.Json{
		"timestamp":           m.TimeStamp,
		"method":              m.Method,
		"path":                m.Path,
		"service_name":        m.ServiceName,
		"requests_per_second": m.RequestsPerSecond,
		"requests_per_minute": m.RequestsPerMinute,
		"requests_per_hour":   m.RequestsPerHour,
		"requests_per_day":    m.RequestsPerDay,
		"requests_limit":      m.RequestsLimit,
	}
}

/**
* TokenHash: Huella del token para telemetría: sha256 del valor sin el prefijo Bearer, en hex y
* recortado a TOKEN_HASH_LEN. Vacío si no hay token. Es la misma huella que calcula la ingesta de
* catalog (internal/models/telemetry, tokenHash); el evento telemetry nunca lleva el token completo.
* @param token string
* @return string
**/
func TokenHash(token string) string {
	token = strings.TrimSpace(token)
	if strings.EqualFold(token, "bearer") {
		token = ""
	} else if len(token) > 7 && strings.EqualFold(token[:7], "bearer ") {
		token = strings.TrimSpace(token[7:])
	}
	if token == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(token))

	return hex.EncodeToString(sum[:])[:TOKEN_HASH_LEN]
}

/**
* SetIdentity: client_id, app y device de los claims del contexto (Autentication) o, si no hay, del JWT del header con firma verificada.
* @param r *http.Request
**/
func (m *Metrics) SetIdentity(r *http.Request) {
	ctx := r.Context()
	clientId := claim.ClientIdKey.String(ctx, "")
	if clientId != "" {
		m.ClientId = clientId
		m.App = claim.AppKey.String(ctx, "")
		m.Device = claim.DeviceKey.String(ctx, "")
		return
	}

	// Sin claims en el contexto (el apigateway mide antes de autenticar): se verifica la firma del JWT sin ir a Redis.
	token := strings.TrimSpace(r.Header.Get("Authorization"))
	if len(token) > 7 && strings.EqualFold(token[:7], "bearer ") {
		token = strings.TrimSpace(token[7:])
	} else {
		return
	}
	clm, err := claim.ParceToken(token)
	if err != nil || clm == nil {
		return
	}

	m.ClientId = clm.ID
	m.App = clm.App
	m.Device = clm.Device
}

/**
* PushTelemetry
* @param data et.Json
**/
func PushTelemetry(data et.Json) {
	go event.Publish(TELEMETRY, data)
}

/**
* PushTelemetryLog
* @param data string
**/
func PushTelemetryLog(data string) {
	go event.Publish(TELEMETRY_LOG, et.Json{
		"log": data,
	})
}

/**
* PushTelemetryOverflow
* @param data et.Json
**/
func PushTelemetryOverflow(data et.Json) {
	go event.Publish(TELEMETRY_OVERFLOW, data)
}

/**
* TokenLastUse
* @param data et.Json
**/
func PushTokenLastUse(data et.Json) {
	go event.Publish(TELEMETRY_TOKEN_LAST_USE, data)
}

/**
* NewMetric
* @param r *http.Request
* @return *Metrics
**/
func NewMetric(r *http.Request) *Metrics {
	remoteAddr := r.RemoteAddr
	if remoteAddr == "" {
		remoteAddr = r.Header.Get("Origin")
	}
	if remoteAddr == "" {
		remoteAddr = r.Header.Get("X-Forwarded-For")
	}
	if remoteAddr == "" {
		remoteAddr = r.Header.Get("X-Real-IP")
	}
	if remoteAddr != "" {
		remoteAddr = strs.Split(remoteAddr, ",")[0]
	}
	appName := "Not Found"
	if r.Header.Get("AppName") != "" {
		appName = r.Header.Get("AppName")
	}
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	serviceId := r.Header.Get("ServiceId")
	if serviceId == "" {
		serviceId = utility.UUID()
		r.Header.Set("ServiceId", serviceId)
	}

	tokenHash := TokenHash(r.Header.Get("Authorization"))
	result := &Metrics{
		TimeStamp:   timezone.NowTime(),
		ServiceName: serviceName,
		ServiceId:   serviceId,
		RemoteAddr:  remoteAddr,
		TokenHash:   tokenHash,
		Host:        hostName,
		Method:      r.Method,
		Path:        r.URL.Path,
		Scheme:      scheme,
		AppName:     appName,
		mark:        timezone.NowTime(),
		key:         strs.Format(`%s:%s`, r.Method, r.URL.Path),
	}
	result.SetIdentity(r)
	result.metrics = result.CallMetrics()

	return result
}

/**
* NewRpcMetric
* @param method string
* @return *Metrics
**/
func NewRpcMetric(method string) *Metrics {
	scheme := "rpc"
	result := &Metrics{
		TimeStamp:   timezone.NowTime(),
		ServiceName: serviceName,
		ServiceId:   utility.UUID(),
		Path:        method,
		Method:      strs.Uppcase(scheme),
		Scheme:      scheme,
		mark:        timezone.NowTime(),
		key:         strs.Format(`%s:%s`, strs.Uppcase(scheme), method),
	}
	result.metrics = result.CallMetrics()

	return result
}

/**
* setRequest
* @param remove bool
**/
func (m *Metrics) setRequest(remove bool) {
	m.key = fmt.Sprintf(`%s:%s`, m.Method, m.Path)
	if remove {
		cache.LRem("telemetry:requests", m.key)
	} else {
		cache.LPush("telemetry:requests", m.key)
	}
}

/**
* SetPath
* @param val string
**/
func (m *Metrics) SetPath(val string) {
	if val == "" {
		return
	}

	m.Path = val
	m.setRequest(false)
}

/**
* CallSearchTime
**/
func (m *Metrics) CallSearchTime() {
	m.SearchTime = time.Since(m.mark)
	m.mark = timezone.NowTime()
}

/**
* CallResponseTime
**/
func (m *Metrics) CallResponseTime() {
	m.ResponseTime = time.Since(m.mark)
	m.mark = timezone.NowTime()
}

/**
* CallLatency
**/
func (m *Metrics) CallLatency() {
	m.Latency = time.Since(m.TimeStamp)
}

/**
* CallUpgrade: Marca el upgrade (101) de una conexión de larga duración (WebSocket). Latency y
* ResponseTime quedan con el tiempo del handshake y el evento llevará duration y request_size.
**/
func (m *Metrics) CallUpgrade() {
	m.CallResponseTime()
	m.CallLatency()
	m.upgraded = true
}

/**
* Upgraded: Indica si la métrica es de una conexión que hizo upgrade (CallUpgrade).
* @return bool
**/
func (m *Metrics) Upgraded() bool {
	return m.upgraded
}

/**
* CallDuration: Duración total de la conexión, desde TimeStamp hasta ahora.
**/
func (m *Metrics) CallDuration() {
	m.Duration = time.Since(m.TimeStamp)
}

/**
* CallMetrics
* @return Telemetry
**/
func (m *Metrics) CallMetrics() Telemetry {
	timeNow := timezone.NowTime()
	date := timeNow.Format("2006-01-02")
	hour := timeNow.Format("2006-01-02-15")
	minute := timeNow.Format("2006-01-02-15:04")
	second := timeNow.Format("2006-01-02-15:04:05")

	result := Telemetry{
		TimeStamp:         date,
		ServiceName:       serviceName,
		Method:            m.Method,
		Path:              m.Path,
		RequestsPerSecond: cache.Incr(cache.GenKey(m.key, second), 2*time.Second),
		RequestsPerMinute: cache.Incr(cache.GenKey(m.key, minute), 1*time.Minute+1*time.Second),
		RequestsPerHour:   cache.Incr(cache.GenKey(m.key, hour), 1*time.Hour+1*time.Second),
		RequestsPerDay:    cache.Incr(cache.GenKey(m.key, date), 24*time.Hour+1*time.Second),
		RequestsLimit:     envar.GetInt64Os(400, "LIMIT_REQUESTS"),
	}
	m.OverLimit = result.RequestsPerSecond > result.RequestsLimit

	return result
}

/**
* println
* @return et.Json
**/
func (m *Metrics) println() et.Json {
	w := lg.Color(lg.NMagenta, " [%s] ", m.Method)
	lg.CW(w, lg.NCyan, "%s", m.Path)
	lg.CW(w, lg.NWhite, " from:%s", m.RemoteAddr)
	if m.StatusCode >= 500 {
		lg.CW(w, lg.NRed, " - %s", http.StatusText(m.StatusCode))
	} else if m.StatusCode >= 400 {
		lg.CW(w, lg.NYellow, " - %s", http.StatusText(m.StatusCode))
	} else if m.StatusCode >= 300 {
		lg.CW(w, lg.NCyan, " - %s", http.StatusText(m.StatusCode))
	} else {
		lg.CW(w, lg.NGreen, " - %s", http.StatusText(m.StatusCode))
	}
	size := float64(m.ResponseSize) / 1024
	lg.CW(w, lg.NCyan, ` Size:%.2f%s`, size, "KB")
	lg.CW(w, lg.NWhite, " in ")
	limitLatency := time.Duration(envar.GetInt64Os(1000, "LIMIT_LATENCY")) * time.Millisecond
	if m.Latency < limitLatency {
		lg.CW(w, lg.NGreen, " Latency:%s", m.Latency)
	} else if m.Latency < 5*time.Second {
		lg.CW(w, lg.NYellow, " Latency:%s", m.Latency)
	} else {
		lg.CW(w, lg.NRed, " Latency:%s", m.Latency)
	}
	lg.CW(w, lg.NWhite, " Response:%s", m.ResponseTime)
	if m.upgraded {
		lg.CW(w, lg.NCyan, " Duration:%s Up:%.2f%s", m.Duration, float64(m.RequestSize)/1024, "KB")
	}
	if m.metrics.RequestsPerSecond > m.metrics.RequestsLimit {
		lg.CW(w, lg.NRed, " - Request:S:%vM:%vH:%vD:%vL:%v", m.metrics.RequestsPerSecond, m.metrics.RequestsPerMinute, m.metrics.RequestsPerHour, m.metrics.RequestsPerDay, m.metrics.RequestsLimit)
	} else if m.metrics.RequestsPerSecond > int64(float64(m.metrics.RequestsLimit)*0.6) {
		lg.CW(w, lg.NYellow, " - Request:S:%vM:%vH:%vD:%vL:%v", m.metrics.RequestsPerSecond, m.metrics.RequestsPerMinute, m.metrics.RequestsPerHour, m.metrics.RequestsPerDay, m.metrics.RequestsLimit)
	} else {
		lg.CW(w, lg.NGreen, " - Request:S:%vM:%vH:%vD:%vL:%v", m.metrics.RequestsPerSecond, m.metrics.RequestsPerMinute, m.metrics.RequestsPerHour, m.metrics.RequestsPerDay, m.metrics.RequestsLimit)
	}
	lg.CW(w, lg.NMagenta, " [ServiceId]:%s", m.ServiceId)
	lg.CW(w, lg.NMagenta, " [AppName]:%s", m.AppName)
	lg.Println(w)

	m.setRequest(true)
	PushTelemetryLog(w.String())

	return m.ToJson()
}

/**
* telemetry
* @return et.Json
**/
func (m *Metrics) telemetry() et.Json {
	result := m.ToJson()
	PushTelemetry(result)
	if m.metrics.RequestsPerSecond > m.metrics.RequestsLimit {
		PushTelemetryOverflow(m.metrics.ToJson())
	}

	return result
}

/**
* DoneHTTP
* @param rw *ResponseWriterWrapper
* @return et.Json
**/
func (m *Metrics) DoneHTTP(rw *ResponseWriterWrapper) et.Json {
	m.StatusCode = rw.StatusCode
	m.ResponseSize = rw.Size
	m.CallResponseTime()
	m.CallLatency()

	return m.println()
}

/**
* Done
* @param rw *ResponseWriterWrapper
**/
func (m *Metrics) DoneTelemetry(rw *ResponseWriterWrapper) et.Json {
	m.DoneHTTP(rw)
	return m.telemetry()
}

/**
* DoneConnection: Cierra la métrica de una conexión de larga duración (WebSocket) y publica el evento
* telemetry. Status y bytes servicio->cliente (response_size) salen de rw; requestSize son los bytes
* cliente->servicio. Con upgrade (CallUpgrade) agrega duration y request_size y deja latency y
* response_time con el handshake; sin upgrade (el destino rechazó o no respondió) es igual a DoneTelemetry.
* @param rw *ResponseWriterWrapper, requestSize int
* @return et.Json
**/
func (m *Metrics) DoneConnection(rw *ResponseWriterWrapper, requestSize int) et.Json {
	if !m.upgraded {
		return m.DoneTelemetry(rw)
	}

	m.StatusCode = rw.StatusCode
	m.ResponseSize = rw.Size
	m.RequestSize = requestSize
	m.CallDuration()
	m.println()

	return m.telemetry()
}

/**
* DoneRpc: Cierra la métrica de una llamada RPC exitosa (status 200); si r es un error, status 500.
* @param r any
* @return et.Json
**/
func (m *Metrics) DoneRpc(r any) et.Json {
	if err, ok := r.(error); ok {
		return m.DoneRpcError(err, http.StatusInternalServerError)
	}

	str, ok := r.(string)
	if !ok {
		m.ResponseSize = 0
	} else {
		m.ResponseSize = len(str)
	}

	return m.doneRpc(http.StatusOK)
}

/**
* DoneRpcError: Cierra la métrica de una llamada RPC fallida con su status (500 si statusCode no es de error).
* @param err error, statusCode int
* @return et.Json
**/
func (m *Metrics) DoneRpcError(err error, statusCode int) et.Json {
	if statusCode < http.StatusBadRequest {
		statusCode = http.StatusInternalServerError
	}
	m.ResponseSize = 0
	if err != nil {
		m.ResponseSize = len(err.Error())
	}

	return m.doneRpc(statusCode)
}

/**
* doneRpc
* @param statusCode int
* @return et.Json
**/
func (m *Metrics) doneRpc(statusCode int) et.Json {
	m.StatusCode = statusCode
	m.CallResponseTime()
	m.CallLatency()
	m.println()

	return m.telemetry()
}

/**
* WriteResponse
* @param w http.ResponseWriter, r *http.Request, statusCode int, e []byte
**/
func (m *Metrics) WriteResponse(w http.ResponseWriter, r *http.Request, statusCode int, e []byte) error {
	rw := &ResponseWriterWrapper{ResponseWriter: w, StatusCode: statusCode}
	rw.Header().Set("Content-Type", "application/json; charset=utf-8")
	rw.WriteHeader(statusCode)
	rw.Write(e)

	m.DoneHTTP(rw)
	return nil
}

/**
* JSON
* @param w http.ResponseWriter, r *http.Request, statusCode int, dt interface{}
**/
func (m *Metrics) JSON(w http.ResponseWriter, r *http.Request, statusCode int, dt interface{}) error {
	if dt == nil {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(statusCode)
		return nil
	}

	result := Result{
		Ok:     http.StatusOK == statusCode,
		Result: dt,
	}

	e, err := json.Marshal(result)
	if err != nil {
		return err
	}

	return m.WriteResponse(w, r, statusCode, e)
}

/**
* ITEM
* @param w http.ResponseWriter, r *http.Request, statusCode int, dt et.Item
**/
func (m *Metrics) ITEM(w http.ResponseWriter, r *http.Request, statusCode int, dt et.Item) error {
	if &dt == (&et.Item{}) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(statusCode)
		return nil
	}

	e, err := json.Marshal(dt)
	if err != nil {
		return err
	}

	return m.WriteResponse(w, r, statusCode, e)
}

/**
* ITEMS
* @param w http.ResponseWriter, r *http.Request, statusCode int, dt et.Items
**/
func (m *Metrics) ITEMS(w http.ResponseWriter, r *http.Request, statusCode int, dt et.Items) error {
	if &dt == (&et.Items{}) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(statusCode)
		return nil
	}

	e, err := json.Marshal(dt)
	if err != nil {
		return err
	}

	return m.WriteResponse(w, r, statusCode, e)
}

/**
* HTTPError
* @param w http.ResponseWriter, r *http.Request, statusCode int, message string
**/
func (m *Metrics) HTTPError(w http.ResponseWriter, r *http.Request, statusCode int, message string) error {
	msg := et.Json{
		"message": message,
	}

	return m.JSON(w, r, statusCode, msg)
}

/**
* Unauthorized
* @param w http.ResponseWriter, r *http.Request
**/
func (m *Metrics) Unauthorized(w http.ResponseWriter, r *http.Request) {
	m.HTTPError(w, r, http.StatusUnauthorized, "401 Unauthorized")
}
