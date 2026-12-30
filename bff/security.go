package bff

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"net"
	"net/http"
	"net/url"
	"strings"
)

/**
* securityHeaders: Cabeceras de seguridad de toda respuesta del BFF (la CSP del index la pone handlerIndex).
* @param w http.ResponseWriter, hsts string
**/
func securityHeaders(w http.ResponseWriter, hsts string) {
	header := w.Header()
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("Referrer-Policy", "strict-origin-when-cross-origin")
	if hsts != "off" {
		header.Set("Strict-Transport-Security", hsts)
	}
}

/**
* randomToken: Un valor aleatorio de n bytes en base64 url, para ids de sesión, tokens CSRF y nonces.
* @param n int
* @return string, error
**/
func randomToken(n int) (string, error) {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}

	return base64.RawURLEncoding.EncodeToString(buf), nil
}

/**
* sameToken: Compara dos tokens en tiempo constante; vacío nunca es igual.
* @param a, b string
* @return bool
**/
func sameToken(a, b string) bool {
	if a == "" || b == "" {
		return false
	}

	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

/**
* sources: Une 'self' (o lo dado en base) con las fuentes extra de una directiva.
* @param base []string, extra []string
* @return string
**/
func sources(base []string, extra []string) string {
	all := append(append([]string{}, base...), extra...)
	return strings.Join(all, " ")
}

/**
* policy: La Content-Security-Policy del index.html con el nonce de la respuesta.
* @param nonce string
* @return string
**/
func (c CSP) policy(nonce string) string {
	style := []string{"'self'"}
	if !c.NoInlineStyle {
		style = append(style, "'unsafe-inline'")
	}
	frame := "'none'"
	if len(c.Frame) > 0 {
		frame = strings.Join(c.Frame, " ")
	}
	ancestors := "'self'"
	if len(c.FrameAncestors) > 0 {
		ancestors = strings.Join(c.FrameAncestors, " ")
	}

	directives := []string{
		"default-src 'self'",
		"script-src " + sources([]string{"'self'", "'nonce-" + nonce + "'"}, c.Script),
		"style-src " + sources(style, c.Style),
		"img-src " + sources([]string{"'self'", "data:"}, c.Img),
		"font-src " + sources([]string{"'self'", "data:"}, c.Font),
		"connect-src " + sources([]string{"'self'"}, c.Connect),
		"frame-src " + frame,
		"frame-ancestors " + ancestors,
		"object-src 'none'",
		"base-uri 'self'",
		"form-action 'self'",
	}
	return strings.Join(directives, "; ")
}

/**
* fromProxy: La conexión viene de una IP privada o local (el apigateway o el ingress), así que sus X-Forwarded-* cuentan.
* @param r *http.Request
* @return bool
**/
func fromProxy(r *http.Request) bool {
	peer := r.RemoteAddr
	if host, _, err := net.SplitHostPort(peer); err == nil {
		peer = host
	}
	ip := net.ParseIP(peer)
	return ip != nil && (ip.IsPrivate() || ip.IsLoopback())
}

/**
* clientIP: La IP del cliente: X-Forwarded-For contado desde la derecha con hops proxies propios, solo si la conexión viene de uno.
* @param r *http.Request, hops int
* @return string
**/
func clientIP(r *http.Request, hops int) string {
	peer := r.RemoteAddr
	if host, _, err := net.SplitHostPort(peer); err == nil {
		peer = host
	}
	if hops < 1 || !fromProxy(r) {
		return peer
	}

	var forwarded []string
	for _, h := range r.Header.Values("X-Forwarded-For") {
		for _, ip := range strings.Split(h, ",") {
			if ip = strings.TrimSpace(ip); ip != "" {
				forwarded = append(forwarded, ip)
			}
		}
	}
	if len(forwarded) >= hops {
		if ip := net.ParseIP(forwarded[len(forwarded)-hops]); ip != nil {
			return ip.String()
		}
	}

	return peer
}

/**
* requestHost: El host que pidió el navegador: X-Forwarded-Host si viene de un proxy propio, si no r.Host.
* @param r *http.Request
* @return string
**/
func requestHost(r *http.Request) string {
	if fromProxy(r) {
		if host := r.Header.Get("X-Forwarded-Host"); host != "" {
			return strings.TrimSpace(strings.Split(host, ",")[0])
		}
	}

	return r.Host
}

/**
* allowedOrigin: El Origin es el mismo host del request o uno de la lista.
* @param origin string, r *http.Request, allowed []string
* @return bool
**/
func allowedOrigin(origin string, r *http.Request, allowed []string) bool {
	for _, item := range allowed {
		if strings.EqualFold(strings.TrimSuffix(item, "/"), origin) {
			return true
		}
	}

	u, err := url.Parse(origin)
	if err != nil || u.Host == "" {
		return false
	}

	return strings.EqualFold(u.Host, requestHost(r))
}

/**
* checkOrigin: Valida las cabeceras que pone el navegador: Sec-Fetch-Site same-origin (o ausente) y un Origin permitido; en las escrituras el Origin o el Sec-Fetch-Site son obligatorios.
* @param r *http.Request, allowed []string
* @return bool
**/
func checkOrigin(r *http.Request, allowed []string) bool {
	site := r.Header.Get("Sec-Fetch-Site")
	origin := r.Header.Get("Origin")
	if site != "" && site != "same-origin" {
		return origin != "" && site == "same-site" && allowedOrigin(origin, r, allowed)
	}

	if origin != "" {
		return allowedOrigin(origin, r, allowed)
	}

	return site == "same-origin" || !isWrite(r.Method)
}

/**
* isWrite: Un método que cambia estado (lleva token CSRF).
* @param method string
* @return bool
**/
func isWrite(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return false
	default:
		return true
	}
}
