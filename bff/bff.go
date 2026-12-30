// Package bff arma el Backend for Frontend de un frontend (F-166): sirve la SPA embebida y su config pública en
// runtime, guarda la sesión del navegador en una cookie opaca (__Host-sid) con sus datos en Redis, protege las
// escrituras con Origin/Sec-Fetch-Site y un token CSRF, limita por sesión y por IP, y reenvía las llamadas permitidas al
// API con el token de servicio, que nunca llega al navegador. Se registra en el apigateway con router.PushStatic
// (los archivos) y router.PushApiGateway (su API, que necesita la cookie).
package bff

import (
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"strings"
	"time"
)

// Valores por defecto de Config.
const (
	DefaultCookieName  = "__Host-sid"
	DefaultCSRFHeader  = "X-CSRF-Token"
	DefaultApiPrefix   = "/api"
	DefaultFallback    = "index.html"
	DefaultSessionTTL  = 30 * time.Minute
	DefaultMaxBody     = 1 << 20
	DefaultTimeout     = 30 * time.Second
	DefaultConfigVar   = "__APP_CONFIG__"
	DefaultConfigPath  = "/config.json"
	DefaultSessionPath = "/session"
	AllGroups          = "*"
	SessionGroup       = "session"
)

/**
* Limit: Máximo de requests de un grupo en una ventana fija (Max <= 0 = sin límite).
**/
type Limit struct {
	Max    int64
	Window time.Duration
}

/**
* Route: Una ruta del API que el BFF deja pasar: método y prefijo del path (sin ApiPrefix) y el grupo de límites al que cuenta.
**/
type Route struct {
	Method string
	Prefix string
	Group  string
}

/**
* Inject: Credenciales que el BFF agrega a una ruta (headers y campos del cuerpo JSON), leídas del env o de un Secret.
**/
type Inject struct {
	Method string
	Prefix string
	Header map[string]string
	Body   map[string]string
}

/**
* CSP: Fuentes extra de la Content-Security-Policy del index.html; 'self' y el nonce ya van.
**/
type CSP struct {
	Script         []string
	Style          []string
	Img            []string
	Connect        []string
	Font           []string
	Frame          []string
	FrameAncestors []string
	NoInlineStyle  bool
}

/**
* Config: La configuración de un BFF; los campos vacíos toman los valores Default*.
**/
type Config struct {
	Name             string
	Prefix           string
	Origin           string
	Mode             string
	Version          int
	Files            fs.FS
	Fallback         string
	ApiPrefix        string
	ApiURL           string
	ApiKey           string
	ForwardHeaders   []string
	Routes           []Route
	DefaultGroup     string
	SessionLimits    map[string]Limit
	IPLimits         map[string]Limit
	Inject           []Inject
	AllowedOrigins   []string
	CorsOrigins      []string
	PublicConfig     map[string]any
	ConfigVar        string
	CSP              CSP
	CSPReportOnly    bool
	HSTS             string
	CookieName       string
	CSRFHeader       string
	SessionTTL       time.Duration
	TrustedProxyHops int
	MaxBody          int64
	Store            Store
	Client           *http.Client
}

/**
* BFF: El servidor de un frontend armado con New.
**/
type BFF struct {
	cfg     Config
	index   []byte
	handler http.Handler
}

/**
* New: Valida la config, carga el index.html del fs y arma el handler.
* @param cfg Config
* @return *BFF, error
**/
func New(cfg Config) (*BFF, error) {
	if cfg.Files == nil {
		return nil, errors.New("bff: Files es requerido")
	}
	if cfg.ApiURL != "" && cfg.ApiKey == "" {
		return nil, errors.New("bff: ApiKey es requerido cuando hay ApiURL")
	}

	cfg.Prefix = "/" + strings.Trim(cfg.Prefix, "/")
	if cfg.Prefix == "/" {
		cfg.Prefix = ""
	}
	cfg.ApiURL = strings.TrimSuffix(cfg.ApiURL, "/")
	cfg.Origin = strings.TrimSuffix(cfg.Origin, "/")
	if cfg.ApiPrefix == "" {
		cfg.ApiPrefix = DefaultApiPrefix
	}
	cfg.ApiPrefix = "/" + strings.Trim(cfg.ApiPrefix, "/")
	if cfg.Fallback == "" {
		cfg.Fallback = DefaultFallback
	}
	if cfg.CookieName == "" {
		cfg.CookieName = DefaultCookieName
	}
	if cfg.CSRFHeader == "" {
		cfg.CSRFHeader = DefaultCSRFHeader
	}
	if cfg.SessionTTL <= 0 {
		cfg.SessionTTL = DefaultSessionTTL
	}
	if cfg.MaxBody <= 0 {
		cfg.MaxBody = DefaultMaxBody
	}
	if cfg.ConfigVar == "" {
		cfg.ConfigVar = DefaultConfigVar
	}
	if cfg.HSTS == "" {
		cfg.HSTS = "max-age=31536000; includeSubDomains"
	}
	if cfg.TrustedProxyHops < 0 {
		cfg.TrustedProxyHops = 0
	}
	if cfg.Store == nil {
		cfg.Store = NewRedisStore()
	}
	if cfg.Client == nil {
		cfg.Client = &http.Client{Timeout: DefaultTimeout}
	}

	index, err := fs.ReadFile(cfg.Files, cfg.Fallback)
	if err != nil {
		return nil, fmt.Errorf("bff: no se pudo leer %s: %w", cfg.Fallback, err)
	}

	result := &BFF{cfg: cfg, index: index}
	mux := http.NewServeMux()
	mux.HandleFunc(cfg.ApiPrefix+"/", result.handlerApi)
	mux.HandleFunc("/", result.handlerStatic)
	result.handler = result.stripPrefix(mux)
	return result, nil
}

/**
* Config: La config efectiva (con los valores por defecto).
* @return Config
**/
func (b *BFF) Config() Config {
	return b.cfg
}

/**
* Handler: El handler HTTP del BFF (SPA, config pública, sesión y API).
* @return http.Handler
**/
func (b *BFF) Handler() http.Handler {
	return b.handler
}

/**
* stripPrefix: Acepta el path con o sin el prefijo: el apigateway reenvía el resto (<origen>/<resto>), un acceso directo trae el prefijo.
* @param next http.Handler
* @return http.Handler
**/
func (b *BFF) stripPrefix(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		prefix := b.cfg.Prefix
		path := r.URL.Path
		if prefix != "" && (path == prefix || strings.HasPrefix(path, prefix+"/")) {
			rest := strings.TrimPrefix(path, prefix)
			if rest == "" {
				rest = "/"
			}
			r2 := r.Clone(r.Context())
			r2.URL.Path = rest
			r2.URL.RawPath = ""
			r = r2
		}

		securityHeaders(w, b.cfg.HSTS)
		next.ServeHTTP(w, r)
	})
}
