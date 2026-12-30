package router

import (
	"fmt"
	"strings"

	"github.com/celsiainternet/elvis/et"
	"github.com/celsiainternet/elvis/event"
)

// Eventos V_1 del apigateway, los mismos de github.com/cgalvisleon/et/router (F-166).
const (
	APIGATEWAY_SET_ROUTER    = "event:apigateway:set:router"
	APIGATEWAY_REMOVE_ROUTER = "event:apigateway:remove:router"
	APIGATEWAY_RESET_ROUTER  = "event:apigateway:reset:router"
)

// Modos de una ruta static (PushStatic): el gateway copia los archivos (proxy) o responde 302 al origen (redirect).
const (
	ModeProxy    = "proxy"
	ModeRedirect = "redirect"
	KindStatic   = "static"
)

/**
* StaticId: Id en el gateway de la ruta static de un prefijo (GET:<path>/*), para RemoveStatic.
* @param path string
* @return string
**/
func StaticId(path string) string {
	return fmt.Sprintf("%s:%s/*", Get, strings.TrimSuffix(path, "/"))
}

/**
* isStatic: La ruta guardada es una ruta static (kind "static"); las de PushApiGateway llevan kind entero.
* @param route et.Json
* @return bool
**/
func isStatic(route et.Json) bool {
	kind, ok := route["kind"].(string)
	return ok && kind == KindStatic
}

/**
* PushStatic: Publica en el gateway los archivos de un origen bajo un prefijo, igual que et/router: GET <path>/* -> <origin>/*.
* @param path, origin, mode, fallback string, version int, packageName string
* @return string
**/
func PushStatic(path, origin, mode, fallback string, version int, packageName string) string {
	prefix := strings.TrimSuffix(path, "/")
	resolve := strings.TrimSuffix(origin, "/") + "/*"
	id := StaticId(prefix)
	initRouter(packageName)
	route := et.Json{
		"_id":          id,
		"id":           id,
		"kind":         KindStatic,
		"method":       Get,
		"path":         prefix + "/*",
		"resolve":      resolve,
		"mode":         mode,
		"fallback":     fallback,
		"version":      version,
		"package_name": packageName,
	}
	router.routes[id] = route

	event.Publish(APIGATEWAY_SET_ROUTER, route)
	return id
}

/**
* RemoveStatic: Quita del gateway una ruta publicada con PushStatic (evento APIGATEWAY_REMOVE_ROUTER con su id).
* @param id string
**/
func RemoveStatic(id string) {
	if router != nil {
		delete(router.routes, id)
	}

	event.Publish(APIGATEWAY_REMOVE_ROUTER, et.Json{"id": id})
}

/**
* publishRoute: Vuelve a publicar una ruta guardada en su evento: las static por APIGATEWAY_SET_ROUTER y las demás por APIGATEWAY_SET_RESOLVE.
* @param route et.Json
**/
func publishRoute(route et.Json) {
	if isStatic(route) {
		event.Publish(APIGATEWAY_SET_ROUTER, route)
		return
	}

	event.Publish(APIGATEWAY_SET_RESOLVE, route)
}

/**
* resetStatic: Al pedir el gateway APIGATEWAY_RESET_ROUTER, una réplica de cada paquete vuelve a publicar sus rutas static.
**/
func resetStatic() {
	queue := fmt.Sprintf("%s:%s", event.QUEUE_STACK, router.name)
	handler := func(m event.EvenMessage) {
		for _, r := range router.routes {
			if isStatic(r) {
				publishRoute(r)
			}
		}
	}

	event.Queue(APIGATEWAY_RESET_ROUTER, queue, handler)
	event.Queue(fmt.Sprintf("%s:%s", APIGATEWAY_RESET_ROUTER, router.name), queue, handler)
}
