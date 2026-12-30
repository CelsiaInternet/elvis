package bff

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

/**
* Session: Lo que se guarda en el store por cada cookie: el token CSRF y cuándo se creó.
**/
type Session struct {
	ID      string    `json:"-"`
	CSRF    string    `json:"csrf"`
	Created time.Time `json:"created"`
}

/**
* sessionKey: La llave del store de una sesión (compartida por los BFF del mismo host, que comparten la cookie).
* @param id string
* @return string
**/
func sessionKey(id string) string {
	return "bff:session:" + id
}

/**
* validSessionId: El id de la cookie tiene la forma de los que genera el BFF (base64 url, 43 caracteres).
* @param id string
* @return bool
**/
func validSessionId(id string) bool {
	if len(id) != 43 {
		return false
	}

	return strings.IndexFunc(id, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_')
	}) == -1
}

/**
* loadSession: La sesión de la cookie del request, o nil si no hay o venció.
* @param r *http.Request
* @return *Session, error
**/
func (b *BFF) loadSession(r *http.Request) (*Session, error) {
	cookie, err := r.Cookie(b.cfg.CookieName)
	if err != nil || !validSessionId(cookie.Value) {
		return nil, nil
	}

	value, ok, err := b.cfg.Store.Get(sessionKey(cookie.Value))
	if err != nil || !ok {
		return nil, err
	}

	result := &Session{}
	if err := json.Unmarshal([]byte(value), result); err != nil {
		return nil, nil
	}
	result.ID = cookie.Value
	return result, nil
}

/**
* saveSession: Guarda la sesión con el TTL (vencimiento deslizante) y vuelve a poner la cookie.
* @param w http.ResponseWriter, session *Session
* @return error
**/
func (b *BFF) saveSession(w http.ResponseWriter, session *Session) error {
	data, err := json.Marshal(session)
	if err != nil {
		return err
	}

	if err := b.cfg.Store.Set(sessionKey(session.ID), string(data), b.cfg.SessionTTL); err != nil {
		return err
	}

	http.SetCookie(w, b.cookie(session.ID, int(b.cfg.SessionTTL/time.Second)))
	return nil
}

/**
* cookie: La cookie de sesión: HttpOnly, Secure, SameSite=Strict y Path=/ sin Domain (exigencia del prefijo __Host-).
* @param value string, maxAge int
* @return *http.Cookie
**/
func (b *BFF) cookie(value string, maxAge int) *http.Cookie {
	return &http.Cookie{
		Name:     b.cfg.CookieName,
		Value:    value,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteStrictMode,
	}
}

/**
* newSession: Crea una sesión con id y token CSRF aleatorios.
* @return *Session, error
**/
func newSession() (*Session, error) {
	id, err := randomToken(32)
	if err != nil {
		return nil, err
	}

	csrf, err := randomToken(32)
	if err != nil {
		return nil, err
	}

	return &Session{ID: id, CSRF: csrf, Created: time.Now().UTC()}, nil
}

/**
* handlerSession: GET <api>/session crea o renueva la sesión y entrega el token CSRF; DELETE la revoca.
* @param w http.ResponseWriter, r *http.Request
**/
func (b *BFF) handlerSession(w http.ResponseWriter, r *http.Request) {
	session, err := b.loadSession(r)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "sesión no disponible")
		return
	}

	switch r.Method {
	case http.MethodGet:
		if session == nil {
			if !b.allowIP(w, r, SessionGroup) {
				return
			}
			session, err = newSession()
			if err != nil {
				writeError(w, http.StatusInternalServerError, "no se pudo crear la sesión")
				return
			}
		}

		if err := b.saveSession(w, session); err != nil {
			writeError(w, http.StatusServiceUnavailable, "sesión no disponible")
			return
		}

		writeJSON(w, http.StatusOK, map[string]any{"csrf": session.CSRF, "header": b.cfg.CSRFHeader, "ttl": int(b.cfg.SessionTTL / time.Second)})
	case http.MethodDelete:
		if session != nil {
			if !sameToken(r.Header.Get(b.cfg.CSRFHeader), session.CSRF) {
				writeError(w, http.StatusForbidden, "token CSRF inválido")
				return
			}
			b.cfg.Store.Delete(sessionKey(session.ID))
		}
		http.SetCookie(w, b.cookie("", -1))
		w.WriteHeader(http.StatusNoContent)
	default:
		writeError(w, http.StatusMethodNotAllowed, http.StatusText(http.StatusMethodNotAllowed))
	}
}

/**
* writeJSON: Responde un JSON sin caché.
* @param w http.ResponseWriter, status int, data any
**/
func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}

/**
* writeError: Responde {"ok": false, "message": ...} con el status.
* @param w http.ResponseWriter, status int, message string
**/
func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]any{"ok": false, "message": message})
}

/**
* window: La llave de un contador en su ventana fija (el Incr de Redis renueva el TTL, así que la ventana va en la llave).
* @param base string, limit Limit, now time.Time
* @return string
**/
func window(base string, limit Limit, now time.Time) string {
	seconds := int64(limit.Window / time.Second)
	if seconds < 1 {
		seconds = 1
	}

	return fmt.Sprintf("%s:%d", base, now.Unix()/seconds)
}

/**
* overLimit: Cuenta un request en el contador y dice si pasó el máximo; un store caído no bloquea.
* @param base string, limit Limit
* @return bool
**/
func (b *BFF) overLimit(base string, limit Limit) bool {
	if limit.Max <= 0 {
		return false
	}

	ttl := limit.Window
	if ttl < time.Second {
		ttl = time.Second
	}
	count, err := b.cfg.Store.Incr(window(base, limit, time.Now()), ttl+time.Second)
	if err != nil {
		return false
	}

	return count > limit.Max
}

/**
* allowIP: Aplica el límite por IP del grupo; responde 429 si se pasó.
* @param w http.ResponseWriter, r *http.Request, group string
* @return bool
**/
func (b *BFF) allowIP(w http.ResponseWriter, r *http.Request, group string) bool {
	limit, ok := b.cfg.IPLimits[group]
	if !ok {
		return true
	}

	ip := clientIP(r, b.cfg.TrustedProxyHops)
	if b.overLimit(fmt.Sprintf("bff:%s:limit:ip:%s:%s", b.cfg.Name, group, ip), limit) {
		writeError(w, http.StatusTooManyRequests, http.StatusText(http.StatusTooManyRequests))
		return false
	}

	return true
}

/**
* allowSession: Aplica el límite por sesión del grupo; responde 429 si se pasó.
* @param w http.ResponseWriter, session *Session, group string
* @return bool
**/
func (b *BFF) allowSession(w http.ResponseWriter, session *Session, group string) bool {
	limit, ok := b.cfg.SessionLimits[group]
	if !ok {
		return true
	}

	if b.overLimit(fmt.Sprintf("bff:%s:limit:sid:%s:%s", b.cfg.Name, group, session.ID), limit) {
		writeError(w, http.StatusTooManyRequests, http.StatusText(http.StatusTooManyRequests))
		return false
	}

	return true
}
