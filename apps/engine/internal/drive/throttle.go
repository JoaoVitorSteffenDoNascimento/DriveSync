package drive

import (
	"context"
	"io"
	"sync"
	"time"
)

const (
	throttleMaxBurst   = 250 * time.Millisecond
	throttleSliceBytes = 32 * 1024
)

// BandwidthLimiter implementa um limitador de taxa thread-safe (token/time-pacing)
// em KiB/s para controlar uploads e downloads sem bloquear indefinidamente.
type BandwidthLimiter struct {
	mu          sync.Mutex
	bytesPerSec int64
	nextAllowed time.Time
}

// NewBandwidthLimiter cria um limitador configurado em KiB/s (<= 0 significa ilimitado).
func NewBandwidthLimiter(kbps int) *BandwidthLimiter {
	l := &BandwidthLimiter{}
	l.SetLimitKbps(kbps)
	return l
}

// SetLimitKbps atualiza dinamicamente o limite em KiB/s (<= 0 desativa o limite).
func (l *BandwidthLimiter) SetLimitKbps(kbps int) {
	if l == nil {
		return
	}
	l.mu.Lock()
	if kbps <= 0 {
		l.bytesPerSec = 0
		l.nextAllowed = time.Time{}
	} else {
		l.bytesPerSec = int64(kbps) * 1024
	}
	l.mu.Unlock()
}

// Active indica se o limitador está habilitado com taxa positiva.
func (l *BandwidthLimiter) Active() bool {
	if l == nil {
		return false
	}
	l.mu.Lock()
	active := l.bytesPerSec > 0
	l.mu.Unlock()
	return active
}

// WaitN aguarda o tempo proporcional para consumir n bytes respeitando o contexto.
func (l *BandwidthLimiter) WaitN(ctx context.Context, n int) error {
	if l == nil || n <= 0 {
		return nil
	}
	for remaining := n; remaining > 0; {
		chunk := remaining
		if chunk > throttleSliceBytes {
			chunk = throttleSliceBytes
		}
		l.mu.Lock()
		bps := l.bytesPerSec
		if bps <= 0 {
			l.mu.Unlock()
			return nil
		}
		now := time.Now()
		earliest := now.Add(-throttleMaxBurst)
		if l.nextAllowed.Before(earliest) {
			l.nextAllowed = earliest
		}
		dur := time.Duration(chunk) * time.Second / time.Duration(bps)
		scheduled := l.nextAllowed.Add(dur)
		l.nextAllowed = scheduled
		wait := scheduled.Sub(now)
		l.mu.Unlock()

		if wait > 0 {
			timer := time.NewTimer(wait)
			select {
			case <-ctx.Done():
				timer.Stop()
				return ctx.Err()
			case <-timer.C:
			}
		}
		remaining -= chunk
	}
	return nil
}

type throttledReader struct {
	ctx context.Context
	r   io.Reader
	lim *BandwidthLimiter
}

func newThrottledReader(ctx context.Context, r io.Reader, lim *BandwidthLimiter) io.Reader {
	if lim == nil || !lim.Active() {
		return r
	}
	return &throttledReader{ctx: ctx, r: r, lim: lim}
}

func (tr *throttledReader) Read(p []byte) (int, error) {
	if len(p) > throttleSliceBytes {
		p = p[:throttleSliceBytes]
	}
	n, err := tr.r.Read(p)
	if n > 0 {
		if wErr := tr.lim.WaitN(tr.ctx, n); wErr != nil {
			return n, wErr
		}
	}
	return n, err
}
