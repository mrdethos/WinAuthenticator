package store

import (
	"runtime"
	"testing"
)

// mib devolve quanto o Go está segurando de memória (heap em uso + reservado
// e ainda não devolvido ao sistema operacional), em MiB.
func heldMiB() (alloc, held float64) {
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return float64(m.HeapAlloc) / (1 << 20), float64(m.HeapSys-m.HeapReleased) / (1 << 20)
}

// Garante que os 256 MiB do Argon2id são devolvidos ao Windows logo depois
// de abrir o cofre, e que abrir várias vezes (ex.: destravar de novo depois do
// bloqueio automático) não acumula memória.
func TestArgon2MemoryIsReleased(t *testing.T) {
	if testing.Short() {
		t.Skip("usa os parâmetros reais (256 MiB)")
	}
	old := defaultParams
	defaultParams = productionParams
	defer func() { defaultParams = old }()

	s := newStore(t)
	pw := []byte("senha forte 123")
	sess, _, err := s.Create(pw)
	if err != nil {
		t.Fatal(err)
	}
	if err := sess.Save(sample); err != nil {
		t.Fatal(err)
	}

	const limit = 16.0 // MiB; o pico do Argon2id é 256
	for i := 1; i <= 5; i++ {
		sess, _, err := s.Open(pw)
		if err != nil {
			t.Fatal(err)
		}
		sess.Close()
		alloc, held := heldMiB()
		t.Logf("abertura %d: heap em uso %.1f MiB, retido %.1f MiB", i, alloc, held)
		if held > limit {
			t.Fatalf("depois da abertura %d o processo ainda retém %.1f MiB (limite %.0f)", i, held, limit)
		}
	}
}
