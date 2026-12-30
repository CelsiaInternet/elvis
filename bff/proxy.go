package bff

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
)

// requestHeaders: lo único del navegador que llega al API, además de Config.ForwardHeaders.
var requestHeaders = []string{"Accept", "Accept-Language", "Content-Type"}

// responseHidden: lo que el API responde y no llega al navegador (cookies del API y cabeceras de conexión).
var responseHidden = map[string]bool{
	"Set-Cookie":        true,
	"Connection":        true,
	"Keep-Alive":        true,
	"Transfer-Encoding": true,
	"Content-Length":    true,
	"Upgrade":           true,
	"Trailer":           true,
}

/**
* matchRoute: La ruta permitida del API para el método y el path (prefijo más largo).
* @param method, path string
* @return *Route
**/
func (b *BFF) matchRoute(method, path string) *Route {
	var result *Route
	for i := range b.cfg.Routes {
		route := &b.cfg.Routes[i]
		if !strings.EqualFold(route.Method, method) || !strings.HasPrefix(path, route.Prefix) {
			continue
		}
		if result == nil || len(route.Prefix) > len(result.Prefix) {
			result = route
		}
	}

	return result
}

/**
* injectFor: Las credenciales que se agregan al método y al path.
* @param method, path string
* @return []Inject
**/
func (b *BFF) injectFor(method, path string) []Inject {
	result := []Inject{}
	for _, inject := range b.cfg.Inject {
		if strings.EqualFold(inject.Method, method) && strings.HasPrefix(path, inject.Prefix) {
			result = append(result, inject)
		}
	}

	return result
}

/**
* handlerApi: <api>/... valida origen, sesión, CSRF y límites y reenvía la ruta permitida al API con el token de servicio.
* @param w http.ResponseWriter, r *http.Request
**/
func (b *BFF) handlerApi(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
	if !checkOrigin(r, b.cfg.AllowedOrigins) {
		writeError(w, http.StatusForbidden, "origen no permitido")
		return
	}

	path := strings.TrimPrefix(r.URL.Path, b.cfg.ApiPrefix)
	if path == DefaultSessionPath {
		b.handlerSession(w, r)
		return
	}

	route := b.matchRoute(r.Method, path)
	if route == nil || b.cfg.ApiURL == "" {
		writeError(w, http.StatusNotFound, http.StatusText(http.StatusNotFound))
		return
	}

	session, err := b.loadSession(r)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "sesión no disponible")
		return
	}
	if session == nil {
		writeError(w, http.StatusUnauthorized, "sesión requerida")
		return
	}

	if isWrite(r.Method) && !sameToken(r.Header.Get(b.cfg.CSRFHeader), session.CSRF) {
		writeError(w, http.StatusForbidden, "token CSRF inválido")
		return
	}

	group := route.Group
	if group == "" {
		group = b.cfg.DefaultGroup
	}
	// AllGroups ("*") cuenta todos los requests del API además del grupo de la ruta (p. ej. un tope por segundo).
	if !b.allowIP(w, r, AllGroups) || !b.allowSession(w, session, AllGroups) {
		return
	}
	if !b.allowIP(w, r, group) || !b.allowSession(w, session, group) {
		return
	}

	if err := b.saveSession(w, session); err != nil {
		writeError(w, http.StatusServiceUnavailable, "sesión no disponible")
		return
	}

	b.proxy(w, r, path)
}

/**
* proxy: Reenvía el request al API (ApiURL + path + query) con el token de servicio y las credenciales extra, y copia la respuesta en streaming.
* @param w http.ResponseWriter, r *http.Request, path string
**/
func (b *BFF) proxy(w http.ResponseWriter, r *http.Request, path string) {
	target := b.cfg.ApiURL + path
	if r.URL.RawQuery != "" {
		target += "?" + r.URL.RawQuery
	}

	body, err := b.requestBody(r, path)
	if err != nil {
		status := http.StatusBadRequest
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			status = http.StatusRequestEntityTooLarge
		}
		writeError(w, status, err.Error())
		return
	}

	req, err := http.NewRequestWithContext(r.Context(), r.Method, target, body)
	if err != nil {
		writeError(w, http.StatusInternalServerError, http.StatusText(http.StatusInternalServerError))
		return
	}

	for _, name := range append(append([]string{}, requestHeaders...), b.cfg.ForwardHeaders...) {
		if value := r.Header.Get(name); value != "" {
			req.Header.Set(name, value)
		}
	}
	for _, inject := range b.injectFor(r.Method, path) {
		for name, value := range inject.Header {
			req.Header.Set(name, value)
		}
	}
	req.Header.Set("Authorization", "Bearer "+b.cfg.ApiKey)
	req.Header.Set("X-Forwarded-For", clientIP(r, b.cfg.TrustedProxyHops))

	res, err := b.cfg.Client.Do(req)
	if err != nil {
		writeError(w, http.StatusBadGateway, http.StatusText(http.StatusBadGateway))
		return
	}
	defer res.Body.Close()

	header := w.Header()
	for key, values := range res.Header {
		if responseHidden[http.CanonicalHeaderKey(key)] {
			continue
		}
		header[key] = values
	}
	header.Set("Cache-Control", "no-store")
	header.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
	w.WriteHeader(res.StatusCode)
	copyStream(w, res.Body)
}

/**
* requestBody: El cuerpo del request con el tope MaxBody; con campos para inyectar, el JSON con esos campos agregados.
* @param r *http.Request, path string
* @return io.Reader, error
**/
func (b *BFF) requestBody(r *http.Request, path string) (io.Reader, error) {
	if r.Body == nil || r.Body == http.NoBody {
		return nil, nil
	}

	data, err := io.ReadAll(http.MaxBytesReader(nil, r.Body, b.cfg.MaxBody))
	if err != nil {
		return nil, err
	}

	fields := map[string]string{}
	for _, inject := range b.injectFor(r.Method, path) {
		for key, value := range inject.Body {
			fields[key] = value
		}
	}
	if len(fields) == 0 {
		return bytes.NewReader(data), nil
	}

	payload := map[string]any{}
	if len(bytes.TrimSpace(data)) > 0 {
		if err := json.Unmarshal(data, &payload); err != nil {
			return nil, errors.New("el cuerpo debe ser un objeto JSON")
		}
	}
	for key, value := range fields {
		payload[key] = value
	}

	data, err = json.Marshal(payload)
	if err != nil {
		return nil, err
	}

	return bytes.NewReader(data), nil
}

/**
* copyStream: Copia el cuerpo y vacía el buffer en cada lectura si el writer lo permite (eventos y respuestas largas).
* @param w http.ResponseWriter, body io.Reader
**/
func copyStream(w http.ResponseWriter, body io.Reader) {
	flusher, ok := w.(http.Flusher)
	buf := make([]byte, 32*1024)
	for {
		n, err := body.Read(buf)
		if n > 0 {
			if _, werr := w.Write(buf[:n]); werr != nil {
				return
			}
			if ok {
				flusher.Flush()
			}
		}
		if err != nil {
			return
		}
	}
}
