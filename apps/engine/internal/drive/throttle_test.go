package drive

import (
	"bytes"
	"context"
	"io"
	"testing"
	"time"
)

func TestBandwidthLimiterRateAndCancel(t *testing.T) {
	// 1. Modo ilimitado (<= 0) não atrasa
	lim := NewBandwidthLimiter(0)
	if lim.Active() {
		t.Fatal("limitador 0 não deveria estar ativo")
	}
	start := time.Now()
	if err := lim.WaitN(context.Background(), 64*1024); err != nil {
		t.Fatal(err)
	}
	if time.Since(start) > 100*time.Millisecond {
		t.Fatalf("modo ilimitado demorou demais: %v", time.Since(start))
	}

	// 2. Modo throttled: 64 KiB/s para 48 KiB (750ms teóricos - 250ms burst máximo = ~500ms)
	lim.SetLimitKbps(64)
	if !lim.Active() {
		t.Fatal("limitador 64 KiB/s deveria estar ativo")
	}
	tStart := time.Now()
	if err := lim.WaitN(context.Background(), 48*1024); err != nil {
		t.Fatal(err)
	}
	elapsed := time.Since(tStart)
	if elapsed < 200*time.Millisecond {
		t.Fatalf("esperava atraso mensurável >= 200ms sob throttle, obtido %v", elapsed)
	}

	// 3. Cancelamento de contexto interrompe espera imediatamente
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	limSlow := NewBandwidthLimiter(1) // 1 KiB/s
	if err := limSlow.WaitN(ctx, 16*1024); err == nil {
		t.Fatal("esperava erro por cancelamento de contexto")
	}
}

func TestThrottledReaderIntegrity(t *testing.T) {
	payload := bytes.Repeat([]byte("DriveSyncThrottle!"), 3000) // ~54 KB
	lim := NewBandwidthLimiter(512)
	r := newThrottledReader(context.Background(), bytes.NewReader(payload), lim)
	got, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("throttledReader alterou bytes lidos (%d vs %d)", len(got), len(payload))
	}
}
