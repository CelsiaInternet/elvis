package middleware

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/celsiainternet/elvis/claim"
	"github.com/celsiainternet/elvis/envar"
)

/**
* Vectores fijos de la huella del token. La ingesta de catalog (catalog/api/internal/models/telemetry,
* TestTokenHashVector) prueba los mismos valores con su copia de la función: si cambian aquí, cambian allá.
**/
var tokenHashVectors = map[string]string{
	"Bearer abc.def.ghi": "6559e90b5dd57405",
	"abc.def.ghi":        "6559e90b5dd57405",
	"bearer   xyz ":      "3608bca1e44ea6c4",
	"":                   "",
	"Bearer ":            "",
	"  bearer  ":         "",
}

/**
* TestTokenHash
* @param t *testing.T
**/
func TestTokenHash(t *testing.T) {
	for token, want := range tokenHashVectors {
		if got := TokenHash(token); got != want {
			t.Errorf("TokenHash(%q) = %q, quiero %q", token, got, want)
		}
	}
	if len(TokenHash("x")) != TOKEN_HASH_LEN {
		t.Errorf("largo de la huella distinto de TOKEN_HASH_LEN")
	}
}

/**
* TestMetricsToJsonSinToken: El evento telemetry lleva token_hash y nunca el token.
* @param t *testing.T
**/
func TestMetricsToJsonSinToken(t *testing.T) {
	r, err := http.NewRequest(http.MethodGet, "/x", nil)
	if err != nil {
		t.Fatal(err)
	}
	r.Header.Set("Authorization", "Bearer abc.def.ghi")
	m := &Metrics{TokenHash: TokenHash(r.Header.Get("Authorization"))}
	data := m.ToJson()
	if _, ok := data["token"]; ok {
		t.Errorf("el evento no debe llevar token: %v", data)
	}
	if data.Str("token_hash") != "6559e90b5dd57405" {
		t.Errorf("token_hash = %q", data.Str("token_hash"))
	}
	if strings.Contains(data.ToString(), "abc.def.ghi") {
		t.Errorf("el token aparece en el evento")
	}
}

/**
* TestResponseWriterWrapperStatus: El wrapper guarda el status real (F-117: antes llegaba 0 al evento del apigateway).
* @param t *testing.T
**/
func TestResponseWriterWrapperStatus(t *testing.T) {
	rec := httptest.NewRecorder()
	rw := &ResponseWriterWrapper{ResponseWriter: rec}
	rw.WriteHeader(http.StatusNotFound)
	rw.WriteHeader(http.StatusOK)
	rw.Write([]byte("abc"))
	if rw.StatusCode != http.StatusNotFound || rec.Code != http.StatusNotFound {
		t.Errorf("status = %d (recorder %d), quiero 404", rw.StatusCode, rec.Code)
	}
	if rw.Size != 3 {
		t.Errorf("size = %d", rw.Size)
	}

	// Sin WriteHeader el status implícito es 200.
	rw = &ResponseWriterWrapper{ResponseWriter: httptest.NewRecorder()}
	rw.Write([]byte("x"))
	if rw.StatusCode != http.StatusOK {
		t.Errorf("status implícito = %d", rw.StatusCode)
	}

	// Un status inicial (Logger) lo reemplaza el que escribe el handler.
	rw = &ResponseWriterWrapper{ResponseWriter: httptest.NewRecorder(), StatusCode: http.StatusOK}
	rw.WriteHeader(http.StatusBadGateway)
	if rw.StatusCode != http.StatusBadGateway {
		t.Errorf("status = %d, quiero 502", rw.StatusCode)
	}
	if rw.Unwrap() == nil {
		t.Errorf("Unwrap nil")
	}
}

/**
* TestSetIdentityContext: client_id, app y device salen de los claims del contexto.
* @param t *testing.T
**/
func TestSetIdentityContext(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/x", nil)
	r.Header.Set("Authorization", "Bearer abc.def.ghi")
	ctx := context.WithValue(r.Context(), claim.ClientIdKey, "u1")
	ctx = context.WithValue(ctx, claim.AppKey, "app1")
	ctx = context.WithValue(ctx, claim.DeviceKey, "dev1")
	m := &Metrics{}
	m.SetIdentity(r.WithContext(ctx))
	if m.ClientId != "u1" || m.App != "app1" || m.Device != "dev1" {
		t.Errorf("identidad = %q %q %q", m.ClientId, m.App, m.Device)
	}
	data := m.ToJson()
	if data.Str("client_id") != "u1" || data.Str("app") != "app1" || data.Str("device") != "dev1" {
		t.Errorf("evento = %v", data)
	}
	if strings.Contains(data.ToString(), "abc.def.ghi") {
		t.Errorf("el token aparece en el evento")
	}
}

/**
* TestSetIdentityToken: Sin claims en el contexto, la identidad sale del JWT firmado; uno inválido no da identidad.
* @param t *testing.T
**/
func TestSetIdentityToken(t *testing.T) {
	secret := envar.GetStr("1977", "SECRET")
	token, err := claim.GenToken(claim.NewClaim("u2", "app2", "Ana", "ana", "web", "", "", "", time.Hour), secret)
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest(http.MethodGet, "/x", nil)
	r.Header.Set("Authorization", "Bearer "+token)
	m := &Metrics{}
	m.SetIdentity(r)
	if m.ClientId != "u2" || m.App != "app2" || m.Device != "web" {
		t.Errorf("identidad = %q %q %q", m.ClientId, m.App, m.Device)
	}
	if strings.Contains(m.ToJson().ToString(), token) {
		t.Errorf("el token aparece en el evento")
	}

	// Firma con otra llave: sin identidad.
	bad, err := claim.GenToken(claim.NewClaim("u3", "app3", "X", "x", "web", "", "", "", time.Hour), secret+"-otra")
	if err != nil {
		t.Fatal(err)
	}
	r.Header.Set("Authorization", "Bearer "+bad)
	m = &Metrics{}
	m.SetIdentity(r)
	if m.ClientId != "" || m.App != "" || m.Device != "" {
		t.Errorf("token inválido dio identidad: %q %q %q", m.ClientId, m.App, m.Device)
	}
	data := m.ToJson()
	for _, k := range []string{"client_id", "app", "device"} {
		if _, ok := data[k]; ok {
			t.Errorf("sin identidad el evento no debe llevar %s", k)
		}
	}
}

/**
* TestDoneRpcStatus: DoneRpc da 200 y DoneRpcError el status del error (F-117: antes siempre 200).
* @param t *testing.T
**/
func TestDoneRpcStatus(t *testing.T) {
	m := &Metrics{Method: "RPC", Path: "pkg.Svc.Method", TimeStamp: time.Now()}
	if data := m.DoneRpc("ok"); data.Int("status_code") != http.StatusOK {
		t.Errorf("DoneRpc status = %v", data["status_code"])
	}
	m = &Metrics{Method: "RPC", Path: "pkg.Svc.Method", TimeStamp: time.Now()}
	if data := m.DoneRpcError(errors.New("rpc timeout"), http.StatusGatewayTimeout); data.Int("status_code") != http.StatusGatewayTimeout {
		t.Errorf("DoneRpcError status = %v", data["status_code"])
	}
	m = &Metrics{Method: "RPC", Path: "pkg.Svc.Method", TimeStamp: time.Now()}
	if data := m.DoneRpc(errors.New("x")); data.Int("status_code") != http.StatusInternalServerError {
		t.Errorf("DoneRpc(error) status = %v", data["status_code"])
	}
	m = &Metrics{Method: "RPC", Path: "pkg.Svc.Method", TimeStamp: time.Now()}
	if data := m.DoneRpcError(errors.New("x"), 0); data.Int("status_code") != http.StatusInternalServerError {
		t.Errorf("DoneRpcError(0) status = %v", data["status_code"])
	}
}

/**
* TestToJsonSinConexion: Un request HTTP normal no publica duration ni request_size (F-144).
* @param t *testing.T
**/
func TestToJsonSinConexion(t *testing.T) {
	m := &Metrics{Method: http.MethodGet, Path: "/x", TimeStamp: time.Now(), ResponseSize: 10}
	data := m.DoneTelemetry(&ResponseWriterWrapper{StatusCode: http.StatusOK, Size: 10})
	for _, key := range []string{"duration", "request_size"} {
		if _, ok := data[key]; ok {
			t.Errorf("un request HTTP no debe llevar %s: %v", key, data)
		}
	}
	if m.Upgraded() {
		t.Errorf("sin CallUpgrade no debe quedar como conexión")
	}
}

/**
* TestDoneConnection: Con upgrade el evento lleva status 101, duration (conexión completa), request_size
* (cliente->servicio), response_size (servicio->cliente) y latency del handshake (F-144).
* @param t *testing.T
**/
func TestDoneConnection(t *testing.T) {
	m := &Metrics{Method: http.MethodGet, Path: "/ws", TimeStamp: time.Now(), mark: time.Now()}
	time.Sleep(5 * time.Millisecond)
	m.CallUpgrade()
	handshake := m.Latency
	time.Sleep(30 * time.Millisecond)
	data := m.DoneConnection(&ResponseWriterWrapper{StatusCode: http.StatusSwitchingProtocols, Size: 120}, 45)

	if data.Int("status_code") != http.StatusSwitchingProtocols {
		t.Errorf("status_code = %v", data["status_code"])
	}
	if data.Int("response_size") != 120 || data.Int("request_size") != 45 {
		t.Errorf("response_size = %v request_size = %v", data["response_size"], data["request_size"])
	}
	duration, ok := data["duration"].(time.Duration)
	if !ok || duration < 35*time.Millisecond {
		t.Errorf("duration = %v", data["duration"])
	}
	if m.Latency != handshake || m.Latency >= duration {
		t.Errorf("latency debe ser el handshake (%s), llegó %s con duration %s", handshake, m.Latency, duration)
	}
}

/**
* TestDoneConnectionSinUpgrade: Sin upgrade (rechazo o destino caído) DoneConnection es DoneTelemetry.
* @param t *testing.T
**/
func TestDoneConnectionSinUpgrade(t *testing.T) {
	m := &Metrics{Method: http.MethodGet, Path: "/ws", TimeStamp: time.Now()}
	data := m.DoneConnection(&ResponseWriterWrapper{StatusCode: http.StatusBadGateway, Size: 30}, 99)
	if data.Int("status_code") != http.StatusBadGateway || data.Int("response_size") != 30 {
		t.Errorf("status_code = %v response_size = %v", data["status_code"], data["response_size"])
	}
	if _, ok := data["duration"]; ok {
		t.Errorf("sin upgrade no debe llevar duration: %v", data)
	}
	if _, ok := data["request_size"]; ok {
		t.Errorf("sin upgrade no debe llevar request_size: %v", data)
	}
}
