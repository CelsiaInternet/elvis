package dt

import (
	"sync"
	"testing"
)

// TestResilienceConcurrent ejercita Resilience/ResilienceReset desde varias
// goroutines: antes tumbaba el proceso con "concurrent map writes". Correr con
// -race para confirmar que el acceso al mapa esta protegido.
func TestResilienceConcurrent(t *testing.T) {
	const goroutines = 50
	const iters = 200

	var wg sync.WaitGroup
	wg.Add(goroutines)
	for g := 0; g < goroutines; g++ {
		go func(id int) {
			defer wg.Done()
			keys := []string{"a", "b", "c"}
			for i := 0; i < iters; i++ {
				k := keys[i%len(keys)]
				Resilience(k, 10)
				if i%7 == 0 {
					ResilienceReset(k)
				}
			}
		}(g)
	}
	wg.Wait()
}

func TestResilienceStep(t *testing.T) {
	ResilienceReset("step-test")
	if got := Resilience("step-test", 5); got != 1 {
		t.Fatalf("primer paso = %d; se esperaba 1", got)
	}
	if got := Resilience("step-test", 5); got != 2 {
		t.Fatalf("segundo paso = %d; se esperaba 2", got)
	}
	ResilienceReset("step-test")
	if got := Resilience("step-test", 5); got != 1 {
		t.Fatalf("tras reset = %d; se esperaba 1", got)
	}
	ResilienceReset("step-test")
}
