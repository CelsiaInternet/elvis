package router

import (
	"testing"
)

/**
* TestPushStatic: La ruta que guarda y publica PushStatic tiene los mismos campos y valores que la de et/router.
* @param t *testing.T
**/
func TestPushStatic(t *testing.T) {
	id := PushStatic("/components/payments/", "http://component-payment/", ModeProxy, "index.html", 3, "component-payment")
	if id != "GET:/components/payments/*" {
		t.Fatalf("id %q", id)
	}
	if StaticId("/components/payments") != id {
		t.Fatalf("StaticId %q", StaticId("/components/payments"))
	}

	route, ok := GetRoutes()[id]
	if !ok {
		t.Fatal("la ruta no quedó guardada")
	}

	want := map[string]any{
		"_id":          id,
		"id":           id,
		"kind":         "static",
		"method":       "GET",
		"path":         "/components/payments/*",
		"resolve":      "http://component-payment/*",
		"mode":         "proxy",
		"fallback":     "index.html",
		"version":      3,
		"package_name": "component-payment",
	}
	if len(route) != len(want) {
		t.Errorf("campos %v, se esperaban %v", route, want)
	}
	for key, value := range want {
		if route[key] != value {
			t.Errorf("%s = %v, se esperaba %v", key, route[key], value)
		}
	}
	if !isStatic(route) {
		t.Error("isStatic false")
	}

	PushApiGateway("GET:/x", "GET", "/x", "http://x", nil, TpKeepHeader, nil, nil, nil, false, "component-payment")
	if isStatic(GetRoutes()["GET:/x"]) {
		t.Error("una ruta de PushApiGateway quedó como static")
	}

	RemoveStatic(id)
	if _, ok := GetRoutes()[id]; ok {
		t.Error("RemoveStatic no quitó la ruta")
	}
}
