package otp

import (
	"runtime"
	"testing"
	"time"
)

// Simula o app aberto em segundo plano: 20 contas atualizadas a cada segundo
// durante ~14 horas. A memória viva não pode crescer.
func TestGenerateDoesNotLeak(t *testing.T) {
	entries := make([]Entry, 20)
	for i := range entries {
		entries[i] = Entry{Secret: "JBSWY3DPEHPK3PXP", Type: TOTP, Algorithm: SHA1, Digits: 6, Period: 30}
	}
	heap := func() uint64 {
		runtime.GC()
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		return m.HeapAlloc
	}

	start := time.Unix(1_700_000_000, 0)
	before := heap()
	for sec := 0; sec < 50_000; sec++ {
		now := start.Add(time.Duration(sec) * time.Second)
		for _, e := range entries {
			if _, err := Generate(e, now); err != nil {
				t.Fatal(err)
			}
		}
	}
	after := heap()

	growth := int64(after) - int64(before)
	t.Logf("1 milhão de códigos gerados; heap antes %d KiB, depois %d KiB", before/1024, after/1024)
	if growth > 256*1024 {
		t.Fatalf("memória cresceu %d KiB", growth/1024)
	}
}
