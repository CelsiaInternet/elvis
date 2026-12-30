package bff

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

const testIndex = `<!doctype html><html><head><script type="module" crossorigin src="/p/assets/index-ABCDEFGH.js"></script><link rel="modulepreload" crossorigin href="/p/remoteEntry.js"></head><body></body></html>`

/**
* testFiles: Un dist mínimo de Vite.
* @return fstest.MapFS
**/
func testFiles() fstest.MapFS {
	return fstest.MapFS{
		"index.html":                {Data: []byte(testIndex)},
		"assets/index-ABCDEFGH.js":  {Data: []byte("console.log(1)")},
		"remoteEntry.js":            {Data: []byte("remote")},
		"favicon.png":               {Data: []byte("png")},
		"assets/_virtual_mf-x12.js": {Data: []byte("mf")},
	}
}

type apiCall struct {
	method string
	path   string
	header http.Header
	body   string
}

/**
* newTestBFF: Un BFF con store en memoria contra un API de prueba que guarda lo que recibe.
* @param t *testing.T, mutate func(*Config)
* @return *BFF, *[]apiCall
**/
func newTestBFF(t *testing.T, mutate func(*Config)) (*BFF, *[]apiCall) {
	t.Helper()
	calls := &[]apiCall{}
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		*calls = append(*calls, apiCall{r.Method, r.URL.RequestURI(), r.Header.Clone(), string(body)})
		w.Header().Set("Set-Cookie", "api=1")
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"ok":true}`))
	}))
	t.Cleanup(api.Close)

	cfg := Config{
		Name:           "test",
		Prefix:         "/p",
		Origin:         "http://bff:3600",
		Files:          testFiles(),
		ApiURL:         api.URL + "/services",
		ApiKey:         "service-token",
		Store:          NewMemoryStore(),
		Routes:         []Route{{Method: "GET", Prefix: "/payments/", Group: "read"}, {Method: "POST", Prefix: "/payments/", Group: "payment"}, {Method: "POST", Prefix: "/invoices/ackParsed", Group: "search"}},
		SessionLimits:  map[string]Limit{"payment": {Max: 2, Window: time.Minute}},
		IPLimits:       map[string]Limit{"session": {Max: 100, Window: time.Minute}},
		Inject:         []Inject{{Method: "POST", Prefix: "/invoices/ackParsed", Body: map[string]string{"user": "ack-user", "password": "ack-pass"}}},
		PublicConfig:   map[string]any{"wompiKey": "pub_test"},
		ForwardHeaders: []string{"AppName"},
	}
	if mutate != nil {
		mutate(&cfg)
	}

	b, err := New(cfg)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	return b, calls
}

/**
* do: Hace un request al handler del BFF desde el mismo origen.
* @param b *BFF, method, target, body string, cookie *http.Cookie, header map[string]string
* @return *httptest.ResponseRecorder
**/
func do(b *BFF, method, target, body string, cookie *http.Cookie, header map[string]string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, target, strings.NewReader(body))
	r.Host = "mi.example.com"
	r.Header.Set("Sec-Fetch-Site", "same-origin")
	r.Header.Set("Origin", "https://mi.example.com")
	if cookie != nil {
		r.AddCookie(cookie)
	}
	for key, value := range header {
		if value == "" {
			r.Header.Del(key)
			continue
		}
		r.Header.Set(key, value)
	}
	w := httptest.NewRecorder()
	b.Handler().ServeHTTP(w, r)
	return w
}

/**
* startSession: Pide la sesión y devuelve la cookie y el token CSRF.
* @param t *testing.T, b *BFF
* @return *http.Cookie, string
**/
func startSession(t *testing.T, b *BFF) (*http.Cookie, string) {
	t.Helper()
	w := do(b, "GET", "/api/session", "", nil, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("session status %d %s", w.Code, w.Body.String())
	}

	var cookie *http.Cookie
	for _, c := range w.Result().Cookies() {
		if c.Name == DefaultCookieName {
			cookie = c
		}
	}
	if cookie == nil {
		t.Fatal("sin cookie de sesión")
	}

	var body map[string]any
	json.Unmarshal(w.Body.Bytes(), &body)
	csrf, _ := body["csrf"].(string)
	if csrf == "" {
		t.Fatal("sin token CSRF")
	}

	return cookie, csrf
}

/**
* TestSessionCookie: La cookie es __Host-sid HttpOnly, Secure, SameSite=Strict, Path=/ y sin Domain.
* @param t *testing.T
**/
func TestSessionCookie(t *testing.T) {
	b, _ := newTestBFF(t, nil)
	cookie, _ := startSession(t, b)
	if !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteStrictMode || cookie.Path != "/" || cookie.Domain != "" {
		t.Errorf("cookie %+v", cookie)
	}

	again, _ := startSession(t, b)
	_ = again
	w := do(b, "GET", "/api/session", "", cookie, nil)
	if !strings.Contains(w.Header().Get("Set-Cookie"), cookie.Value) {
		t.Error("una sesión vigente debe conservar su id")
	}
}

/**
* TestProxyAddsTokenAndHidesCookies: El API recibe el token de servicio y no las cookies del navegador; el navegador no recibe las del API.
* @param t *testing.T
**/
func TestProxyAddsTokenAndHidesCookies(t *testing.T) {
	b, calls := newTestBFF(t, nil)
	cookie, _ := startSession(t, b)
	w := do(b, "GET", "/p/api/payments/1?x=2", "", cookie, map[string]string{"AppName": "portal", "Authorization": "Bearer robado"})
	if w.Code != http.StatusOK {
		t.Fatalf("status %d %s", w.Code, w.Body.String())
	}
	if len(*calls) != 1 {
		t.Fatalf("llamadas al API %d", len(*calls))
	}

	call := (*calls)[0]
	if call.path != "/services/payments/1?x=2" {
		t.Errorf("path %q", call.path)
	}
	if call.header.Get("Authorization") != "Bearer service-token" {
		t.Errorf("Authorization %q", call.header.Get("Authorization"))
	}
	if call.header.Get("Cookie") != "" {
		t.Error("la cookie del navegador llegó al API")
	}
	if call.header.Get("AppName") != "portal" {
		t.Error("AppName no se reenvió")
	}
	for _, c := range w.Header().Values("Set-Cookie") {
		if strings.HasPrefix(c, "api=") {
			t.Error("la cookie del API llegó al navegador")
		}
	}
}

/**
* TestApiRequiresSession: Sin sesión el API responde 401 y una ruta no permitida 404.
* @param t *testing.T
**/
func TestApiRequiresSession(t *testing.T) {
	b, calls := newTestBFF(t, nil)
	if w := do(b, "GET", "/api/payments/1", "", nil, nil); w.Code != http.StatusUnauthorized {
		t.Errorf("sin sesión status %d", w.Code)
	}

	cookie, _ := startSession(t, b)
	if w := do(b, "GET", "/api/admin/users", "", cookie, nil); w.Code != http.StatusNotFound {
		t.Errorf("ruta no permitida status %d", w.Code)
	}
	if len(*calls) != 0 {
		t.Error("llegó al API sin permiso")
	}
}

/**
* TestCSRF: Las escrituras sin el token CSRF de la sesión responden 403.
* @param t *testing.T
**/
func TestCSRF(t *testing.T) {
	b, calls := newTestBFF(t, nil)
	cookie, csrf := startSession(t, b)
	if w := do(b, "POST", "/api/payments/x", `{}`, cookie, nil); w.Code != http.StatusForbidden {
		t.Errorf("sin token status %d", w.Code)
	}
	if w := do(b, "POST", "/api/payments/x", `{}`, cookie, map[string]string{DefaultCSRFHeader: "otro"}); w.Code != http.StatusForbidden {
		t.Errorf("token ajeno status %d", w.Code)
	}
	if w := do(b, "POST", "/api/payments/x", `{}`, cookie, map[string]string{DefaultCSRFHeader: csrf}); w.Code != http.StatusOK {
		t.Errorf("con token status %d %s", w.Code, w.Body.String())
	}
	if len(*calls) != 1 {
		t.Errorf("llamadas %d", len(*calls))
	}
}

/**
* TestOrigin: Un sitio ajeno (Sec-Fetch-Site cross-site u Origin de otro host) no llega al API.
* @param t *testing.T
**/
func TestOrigin(t *testing.T) {
	b, _ := newTestBFF(t, nil)
	cookie, csrf := startSession(t, b)
	cases := []map[string]string{
		{"Sec-Fetch-Site": "cross-site", "Origin": "https://evil.example"},
		{"Sec-Fetch-Site": "", "Origin": "https://evil.example"},
		{"Sec-Fetch-Site": "", "Origin": ""},
	}
	for _, header := range cases {
		header[DefaultCSRFHeader] = csrf
		if w := do(b, "POST", "/api/payments/x", `{}`, cookie, header); w.Code != http.StatusForbidden {
			t.Errorf("%v status %d", header, w.Code)
		}
	}

	b2, _ := newTestBFF(t, func(c *Config) { c.AllowedOrigins = []string{"https://mi-dev.example.com"} })
	cookie, csrf = startSession(t, b2)
	w := do(b2, "POST", "/api/payments/x", `{}`, cookie, map[string]string{"Sec-Fetch-Site": "same-site", "Origin": "https://mi-dev.example.com", DefaultCSRFHeader: csrf})
	if w.Code != http.StatusOK {
		t.Errorf("origen de la lista status %d", w.Code)
	}
}

/**
* TestSessionLimit: El grupo payment admite 2 requests por sesión en la ventana.
* @param t *testing.T
**/
func TestSessionLimit(t *testing.T) {
	b, _ := newTestBFF(t, nil)
	cookie, csrf := startSession(t, b)
	header := map[string]string{DefaultCSRFHeader: csrf}
	codes := []int{}
	for i := 0; i < 3; i++ {
		codes = append(codes, do(b, "POST", "/api/payments/x", `{}`, cookie, header).Code)
	}
	if codes[0] != 200 || codes[1] != 200 || codes[2] != http.StatusTooManyRequests {
		t.Errorf("codes %v", codes)
	}

	other, otherCsrf := startSession(t, b)
	if w := do(b, "POST", "/api/payments/x", `{}`, other, map[string]string{DefaultCSRFHeader: otherCsrf}); w.Code != http.StatusOK {
		t.Errorf("otra sesión no comparte el límite: %d", w.Code)
	}
}

/**
* TestInjectBody: Las credenciales de ackParsed las agrega el BFF y pisan las que mande el navegador.
* @param t *testing.T
**/
func TestInjectBody(t *testing.T) {
	b, calls := newTestBFF(t, nil)
	cookie, csrf := startSession(t, b)
	w := do(b, "POST", "/api/invoices/ackParsed", `{"document":"1","password":"x"}`, cookie, map[string]string{DefaultCSRFHeader: csrf})
	if w.Code != http.StatusOK {
		t.Fatalf("status %d", w.Code)
	}

	var body map[string]any
	json.Unmarshal([]byte((*calls)[0].body), &body)
	if body["user"] != "ack-user" || body["password"] != "ack-pass" || body["document"] != "1" {
		t.Errorf("body %v", body)
	}
}

/**
* TestIndexNonceAndConfig: El index lleva nonce en scripts y modulepreload, la CSP con ese nonce y la config pública.
* @param t *testing.T
**/
func TestIndexNonceAndConfig(t *testing.T) {
	b, _ := newTestBFF(t, nil)
	for _, target := range []string{"/", "/p", "/p/", "/p/pagar/123"} {
		r := httptest.NewRequest("GET", target, nil)
		r.Header.Set("Accept", "text/html")
		w := httptest.NewRecorder()
		b.Handler().ServeHTTP(w, r)
		if w.Code != http.StatusOK {
			t.Fatalf("%s status %d", target, w.Code)
		}

		csp := w.Header().Get("Content-Security-Policy")
		i := strings.Index(csp, "'nonce-")
		if i < 0 {
			t.Fatalf("CSP sin nonce: %s", csp)
		}
		nonce := strings.SplitN(csp[i+len("'nonce-"):], "'", 2)[0]
		html := w.Body.String()
		if strings.Count(html, `nonce="`+nonce+`"`) != 3 {
			t.Errorf("%s: nonce en %d etiquetas: %s", target, strings.Count(html, `nonce="`+nonce+`"`), html)
		}
		if !strings.Contains(html, `window.__APP_CONFIG__={`) || !strings.Contains(html, `"wompiKey":"pub_test"`) || !strings.Contains(html, `"apiPath":"/p/api"`) {
			t.Errorf("config: %s", html)
		}
		if w.Header().Get("Cache-Control") != CacheNoCache {
			t.Errorf("index Cache-Control %q", w.Header().Get("Cache-Control"))
		}
		if !strings.Contains(csp, "frame-ancestors 'self'") || !strings.Contains(csp, "object-src 'none'") {
			t.Errorf("CSP %s", csp)
		}
		if w.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Error("sin nosniff")
		}
	}
}

/**
* TestStaticCache: Los archivos con hash son immutable, remoteEntry.js no-cache, lo demás corto, y un archivo que no existe 404.
* @param t *testing.T
**/
func TestStaticCache(t *testing.T) {
	b, _ := newTestBFF(t, nil)
	cases := map[string]string{
		"/assets/index-ABCDEFGH.js":   CacheImmutable,
		"/p/assets/index-ABCDEFGH.js": CacheImmutable,
		"/remoteEntry.js":             CacheNoCache,
		"/favicon.png":                CacheShort,
	}
	for target, want := range cases {
		w := do(b, "GET", target, "", nil, nil)
		if w.Code != http.StatusOK || w.Header().Get("Cache-Control") != want {
			t.Errorf("%s: %d %q, se esperaba %q", target, w.Code, w.Header().Get("Cache-Control"), want)
		}
	}

	if w := do(b, "GET", "/assets/no-existe.js", "", nil, nil); w.Code != http.StatusNotFound {
		t.Errorf("archivo inexistente %d", w.Code)
	}
	if w := do(b, "GET", "/config.json", "", nil, nil); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "pub_test") {
		t.Errorf("config.json %d %s", w.Code, w.Body.String())
	}
}

/**
* TestNoOpenCors: Sin lista no hay CORS; con lista, solo en los estáticos y para esos orígenes.
* @param t *testing.T
**/
func TestNoOpenCors(t *testing.T) {
	b, _ := newTestBFF(t, nil)
	w := do(b, "GET", "/remoteEntry.js", "", nil, map[string]string{"Origin": "https://otro.example"})
	if w.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Error("CORS abierto")
	}

	b2, _ := newTestBFF(t, func(c *Config) { c.CorsOrigins = []string{"https://host.example"} })
	w = do(b2, "GET", "/remoteEntry.js", "", nil, map[string]string{"Origin": "https://host.example"})
	if w.Header().Get("Access-Control-Allow-Origin") != "https://host.example" {
		t.Error("el host del remoto no recibió CORS")
	}
	w = do(b2, "GET", "/api/session", "", nil, map[string]string{"Origin": "https://host.example", "Sec-Fetch-Site": "cross-site"})
	if w.Header().Get("Access-Control-Allow-Origin") != "" || w.Code != http.StatusForbidden {
		t.Errorf("el API no lleva CORS: %d", w.Code)
	}
}

/**
* TestClientIP: X-Forwarded-For se cuenta desde la derecha y solo si la conexión viene de un proxy propio.
* @param t *testing.T
**/
func TestClientIP(t *testing.T) {
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "10.0.0.5:1234"
	r.Header.Set("X-Forwarded-For", "1.1.1.1, 200.1.1.1, 10.0.0.9")
	if ip := clientIP(r, 2); ip != "200.1.1.1" {
		t.Errorf("hops 2: %s", ip)
	}
	r.RemoteAddr = "8.8.8.8:1"
	if ip := clientIP(r, 2); ip != "8.8.8.8" {
		t.Errorf("peer público: %s", ip)
	}
}

/**
* TestRoutes: El registro publica GET <prefijo>/* (PushStatic) y las rutas del API por método hacia el origen.
* @param t *testing.T
**/
func TestRoutes(t *testing.T) {
	b, _ := newTestBFF(t, nil)
	routes, err := b.Routes()
	if err != nil {
		t.Fatal(err)
	}
	if len(routes) != len(apiMethods) {
		t.Fatalf("rutas %d", len(routes))
	}
	if routes[1].Str("path") != "/p/api/*" || routes[1].Str("resolve") != "http://bff:3600/api/*" || routes[1].Str("method") != "POST" {
		t.Errorf("ruta %v", routes[1])
	}

	reg, err := b.Register()
	if err != nil {
		t.Fatal(err)
	}
	if reg.Static != "GET:/p/*" || len(reg.Api) != len(apiMethods) {
		t.Errorf("registro %+v", reg)
	}
}
