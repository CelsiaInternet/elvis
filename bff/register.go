package bff

import (
	"errors"

	"github.com/celsiainternet/elvis/et"
	"github.com/celsiainternet/elvis/router"
)

// apiMethods: los métodos con que se registra el API del BFF en el apigateway (la ruta static solo es GET).
var apiMethods = []string{router.Get, router.Post, router.Put, router.Patch, router.Delete}

/**
* Registration: Lo que el BFF publica en el apigateway: la ruta static y las rutas de su API.
**/
type Registration struct {
	Static string
	Api    []string
}

/**
* Routes: Las rutas que Register publicaría, sin publicarlas: GET <prefijo>/* con PushStatic y <prefijo><api>/* por método.
* @return []et.Json, error
**/
func (b *BFF) Routes() ([]et.Json, error) {
	if b.cfg.Prefix == "" || b.cfg.Origin == "" || b.cfg.Name == "" {
		return nil, errors.New("bff: Name, Prefix y Origin son requeridos para registrarse")
	}

	result := []et.Json{}
	for _, method := range apiMethods {
		path := b.cfg.Prefix + b.cfg.ApiPrefix + "/*"
		result = append(result, et.Json{
			"_id":     method + ":" + path,
			"method":  method,
			"path":    path,
			"resolve": b.cfg.Origin + b.cfg.ApiPrefix + "/*",
		})
	}

	return result, nil
}

/**
* Register: Publica en el apigateway (NATS) la ruta static de la SPA con router.PushStatic y las rutas de su API, que llevan la cookie.
* @return Registration, error
**/
func (b *BFF) Register() (Registration, error) {
	routes, err := b.Routes()
	if err != nil {
		return Registration{}, err
	}

	mode := b.cfg.Mode
	if mode == "" {
		mode = router.ModeProxy
	}

	result := Registration{}
	result.Static = router.PushStatic(b.cfg.Prefix, b.cfg.Origin, mode, b.cfg.Fallback, b.cfg.Version, b.cfg.Name)
	for _, route := range routes {
		router.PushApiGateway(route.Str("_id"), route.Str("method"), route.Str("path"), route.Str("resolve"), et.Json{}, router.TpKeepHeader, []string{}, et.Json{}, et.Json{}, false, b.cfg.Name)
		result.Api = append(result.Api, route.Str("_id"))
	}

	return result, nil
}
