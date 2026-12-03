package workflow

import (
	"os"
	"testing"
	"time"

	"github.com/celsiainternet/elvis/et"
	"github.com/celsiainternet/elvis/event"
)

/**
* TestMain: Apunta NATS_HOST a un puerto local cerrado antes de que nadie lo lea
* (envar guarda el primer valor que lee). La conexión se rechaza al instante, sin esperar el timeout.
* Si init() conectara y hiciera panic (antes de F-113), el binario de pruebas no llegaría aquí.
* @param m *testing.M
**/
func TestMain(m *testing.M) {
	os.Setenv("NATS_HOST", "nats://127.0.0.1:1")
	os.Exit(m.Run())
}

/**
* TestImportWithoutNats: Importar el paquete no conecta a NATS y deja el registro de flujos listo.
* @param t *testing.T
**/
func TestImportWithoutNats(t *testing.T) {
	if workFlows == nil {
		t.Fatal("init() no creó el registro de flujos")
	}
	if event.HealthCheck() {
		t.Fatal("init() no debe conectar a NATS")
	}
}

/**
* TestNewWithoutNats: Definir un flujo sin NATS no hace panic (la conexión perezosa falla, se registra en el log y sigue).
* @param t *testing.T
**/
func TestNewWithoutNats(t *testing.T) {
	flow := New("f113-test", "1.0.0", "Prueba F-113", "flujo sin NATS", func(flow *Instance, ctx et.Json) (et.Json, error) {
		return ctx, nil
	}, false, "test")
	if flow == nil {
		t.Fatal("New devolvió nil")
	}
	if workFlows.Flows["f113-test"] == nil {
		t.Fatal("el flujo no quedó registrado")
	}
	if ok, err := DeleteFlow("f113-test"); !ok || err != nil {
		t.Fatalf("no se pudo borrar el flujo de prueba: %v", err)
	}
}

/**
* TestLoadUnreachableNats: Load devuelve el error de NATS en vez de hacer panic.
* @param t *testing.T
**/
func TestLoadUnreachableNats(t *testing.T) {
	start := time.Now()
	err := Load(nil)
	if err == nil {
		t.Fatal("Load debía devolver error con NATS_HOST inalcanzable")
	}
	if elapsed := time.Since(start); elapsed > 10*time.Second {
		t.Errorf("Load tardó %s", elapsed)
	}
	t.Logf("error esperado: %v", err)
}
