package bff

import (
	"bytes"
	"encoding/json"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"regexp"
	"strings"
	"time"
)

// Igual que ettp/v2 handlerStatic: los archivos de entrada se revalidan siempre y los que llevan hash son inmutables.
var entryFiles = map[string]bool{
	"index.html":       true,
	"mf-manifest.json": true,
	"mf-stats.json":    true,
	"remoteEntry.js":   true,
}

var hashedRx = regexp.MustCompile(`[-.][A-Za-z0-9_-]{8,}\.[A-Za-z0-9]+$`)

var scriptRx = regexp.MustCompile(`<script\b`)

var preloadRx = regexp.MustCompile(`<link\s+rel="modulepreload"`)

const (
	CacheNoCache   = "no-cache"
	CacheImmutable = "public, max-age=31536000, immutable"
	CacheShort     = "public, max-age=300"
)

/**
* isEntry: Un archivo de entrada (entryFiles o cualquier .html).
* @param file string
* @return bool
**/
func isEntry(file string) bool {
	name := path.Base(file)
	return entryFiles[name] || strings.HasSuffix(name, ".html")
}

/**
* cacheOf: El Cache-Control de un archivo: no-cache si es de entrada, immutable si lleva hash y corto para los demás.
* @param file string
* @return string
**/
func cacheOf(file string) string {
	if isEntry(file) {
		return CacheNoCache
	}
	if hashedRx.MatchString(path.Base(file)) {
		return CacheImmutable
	}

	return CacheShort
}

/**
* wantsFallback: Una página de la SPA: la raíz, o un path sin extensión que el navegador pide como html.
* @param r *http.Request, rest string
* @return bool
**/
func wantsFallback(r *http.Request, rest string) bool {
	if rest == "" {
		return true
	}
	if path.Ext(rest) != "" {
		return false
	}

	return strings.Contains(r.Header.Get("Accept"), "text/html")
}

/**
* cors: Deja cargar los archivos desde los hosts que embeben el remoto (Module Federation); nunca en el API.
* @param w http.ResponseWriter, r *http.Request
**/
func (b *BFF) cors(w http.ResponseWriter, r *http.Request) {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return
	}

	w.Header().Add("Vary", "Origin")
	for _, item := range b.cfg.CorsOrigins {
		if strings.EqualFold(strings.TrimSuffix(item, "/"), origin) {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			return
		}
	}
}

/**
* handlerStatic: Sirve la SPA desde el fs embebido: la config pública, el index con nonce para sus páginas y los archivos con su caché.
* @param w http.ResponseWriter, r *http.Request
**/
func (b *BFF) handlerStatic(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeError(w, http.StatusMethodNotAllowed, http.StatusText(http.StatusMethodNotAllowed))
		return
	}

	b.cors(w, r)
	rest := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
	if "/"+rest == DefaultConfigPath {
		writeJSON(w, http.StatusOK, b.publicConfig())
		return
	}

	if rest == "" || rest == b.cfg.Fallback {
		b.handlerIndex(w, r)
		return
	}

	file, err := b.cfg.Files.Open(rest)
	if err == nil {
		defer file.Close()
		stat, err := file.Stat()
		if err == nil && !stat.IsDir() {
			b.serveFile(w, r, rest, file, stat)
			return
		}
	}

	if wantsFallback(r, rest) {
		b.handlerIndex(w, r)
		return
	}

	writeError(w, http.StatusNotFound, http.StatusText(http.StatusNotFound))
}

/**
* serveFile: Sirve un archivo del fs con su tipo y su Cache-Control (con Range y HEAD por http.ServeContent).
* @param w http.ResponseWriter, r *http.Request, name string, file fs.File, stat fs.FileInfo
**/
func (b *BFF) serveFile(w http.ResponseWriter, r *http.Request, name string, file fs.File, stat fs.FileInfo) {
	if strings.HasSuffix(name, ".html") {
		w.Header().Set(b.cspHeader(), b.cfg.CSP.policy("none"))
	}
	if ctype := mime.TypeByExtension(path.Ext(name)); ctype != "" {
		w.Header().Set("Content-Type", ctype)
	}
	w.Header().Set("Cache-Control", cacheOf(name))

	seeker, ok := file.(io.ReadSeeker)
	if !ok {
		data, err := io.ReadAll(file)
		if err != nil {
			writeError(w, http.StatusInternalServerError, http.StatusText(http.StatusInternalServerError))
			return
		}
		seeker = bytes.NewReader(data)
	}

	http.ServeContent(w, r, stat.Name(), stat.ModTime(), seeker)
}

/**
* publicConfig: La config pública del frontend (valores del env/ConfigMap, nunca secretos) con la ruta de su API.
* @return map[string]any
**/
func (b *BFF) publicConfig() map[string]any {
	result := map[string]any{}
	for key, value := range b.cfg.PublicConfig {
		result[key] = value
	}
	result["apiPath"] = b.cfg.Prefix + b.cfg.ApiPrefix
	result["csrfHeader"] = b.cfg.CSRFHeader

	return result
}

/**
* renderIndex: El index.html con el nonce en cada script y modulepreload y la config pública en window.<ConfigVar>.
* @param nonce string
* @return []byte, error
**/
func (b *BFF) renderIndex(nonce string) ([]byte, error) {
	config, err := json.Marshal(b.publicConfig())
	if err != nil {
		return nil, err
	}

	attr := ` nonce="` + nonce + `"`
	html := scriptRx.ReplaceAll(b.index, []byte("<script"+attr))
	html = preloadRx.ReplaceAllFunc(html, func(m []byte) []byte {
		return append(append([]byte{}, m...), attr...)
	})

	script := []byte(`<script` + attr + `>window.` + b.cfg.ConfigVar + `=` + string(config) + `;</script>`)
	if i := bytes.Index(bytes.ToLower(html), []byte("<head>")); i >= 0 {
		at := i + len("<head>")
		html = append(append(append([]byte{}, html[:at]...), script...), html[at:]...)
	} else {
		html = append(script, html...)
	}

	return html, nil
}

/**
* handlerIndex: El index.html de la SPA con un nonce nuevo, su CSP y no-cache.
* @param w http.ResponseWriter, r *http.Request
**/
func (b *BFF) handlerIndex(w http.ResponseWriter, r *http.Request) {
	nonce, err := randomToken(16)
	if err != nil {
		writeError(w, http.StatusInternalServerError, http.StatusText(http.StatusInternalServerError))
		return
	}

	html, err := b.renderIndex(nonce)
	if err != nil {
		writeError(w, http.StatusInternalServerError, http.StatusText(http.StatusInternalServerError))
		return
	}

	header := w.Header()
	header.Set("Content-Type", "text/html; charset=utf-8")
	header.Set("Cache-Control", CacheNoCache)
	header.Set(b.cspHeader(), b.cfg.CSP.policy(nonce))
	http.ServeContent(w, r, b.cfg.Fallback, time.Time{}, bytes.NewReader(html))
}

/**
* cspHeader: La cabecera de la CSP de las páginas: la que bloquea o, con CSPReportOnly, la que solo avisa (para un piloto).
* @return string
**/
func (b *BFF) cspHeader() string {
	if b.cfg.CSPReportOnly {
		return "Content-Security-Policy-Report-Only"
	}

	return "Content-Security-Policy"
}
