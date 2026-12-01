package dt

import (
	"sync"
	"time"
)

type Step struct {
	Step  int
	Limit int
}

// Resilencia y sus timers se comparten entre goroutines: todo acceso va bajo mu
// para evitar "concurrent map writes" (panic fatal que ni recover detiene).
var (
	Resilencia = make(map[string]*Step)
	timers     = make(map[string]*time.Timer)
	mu         sync.Mutex
)

const resilienceTTL = 24 * 7 * time.Hour

/**
* Resilience
* @param key string, limit int
* @return int
**/
func Resilience(key string, limit int) int {
	mu.Lock()
	defer mu.Unlock()

	if Resilencia[key] == nil {
		Resilencia[key] = &Step{Step: 0, Limit: limit}
	}

	Resilencia[key].Step++
	step := Resilencia[key].Step

	// Un solo timer por llave: se reinicia el existente en vez de acumular uno
	// por cada llamada (antes se creaba un time.AfterFunc de 7 dias en cada paso,
	// ademas dentro de un `go` redundante porque AfterFunc ya corre en su goroutine).
	if t := timers[key]; t != nil {
		t.Reset(resilienceTTL)
	} else {
		timers[key] = time.AfterFunc(resilienceTTL, func() {
			ResilienceReset(key)
		})
	}

	return step
}

/**
* ResilienceReset
* @param key string
**/
func ResilienceReset(key string) {
	mu.Lock()
	defer mu.Unlock()

	delete(Resilencia, key)
	if t := timers[key]; t != nil {
		t.Stop()
		delete(timers, key)
	}
}
