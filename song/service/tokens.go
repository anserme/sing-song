package service

import (
	"context"
	"sync"
	"time"
)

// 简洁 Token-Bucket（单位字节）；rate<=0 视为不限速（永远满桶）
type tokenBucket struct {
	mu     sync.Mutex
	rate   int64 // bytes/s
	burst  int64 // bytes
	tokens float64
	last   time.Time
}

func newTokenBucket(rateBps, burst int64) *tokenBucket {
	tb := &tokenBucket{}
	tb.SetRate(rateBps, burst)
	return tb
}

func (tb *tokenBucket) SetRate(rateBps, burst int64) {
	tb.mu.Lock()
	defer tb.mu.Unlock()
	tb.rate = rateBps
	if burst < 0 {
		burst = 0
	}
	tb.burst = burst
	if tb.tokens > float64(tb.burst) {
		tb.tokens = float64(tb.burst)
	}
	tb.last = time.Now()
}

func (tb *tokenBucket) available() int {
	tb.mu.Lock()
	tb.refillLocked()
	a := int(tb.tokens)
	tb.mu.Unlock()
	if a < 0 {
		return 0
	}
	return a
}

func (tb *tokenBucket) takeUpTo(n int) int {
	if n <= 0 {
		return 0
	}
	tb.mu.Lock()
	tb.refillLocked()
	take := n
	if take > int(tb.tokens) {
		take = int(tb.tokens)
	}
	tb.tokens -= float64(take)
	tb.mu.Unlock()
	return take
}

func (tb *tokenBucket) refund(n int) {
	if n <= 0 {
		return
	}
	tb.mu.Lock()
	tb.refillLocked()
	tb.tokens += float64(n)
	if tb.tokens > float64(tb.burst) {
		tb.tokens = float64(tb.burst)
	}
	tb.mu.Unlock()
}

func (tb *tokenBucket) waitN(ctx context.Context, n int) error {
	if n <= 0 {
		return nil
	}
	for {
		got := tb.takeUpTo(n)
		if got == n {
			return nil
		}
		need := n - got

		tb.mu.Lock()
		tb.refillLocked()
		rate := tb.rate
		tb.mu.Unlock()
		if rate <= 0 {
			if got > 0 {
				tb.refund(got)
			}
			return nil
		}

		sleep := time.Duration(float64(need) / float64(rate) * float64(time.Second))
		if sleep < time.Millisecond {
			sleep = time.Millisecond
		}
		t := time.NewTimer(sleep)
		select {
		case <-ctx.Done():
			t.Stop()
			if got > 0 {
				tb.refund(got)
			}
			return ctx.Err()
		case <-t.C:
		}
	}
}

func (tb *tokenBucket) refillLocked() {
	now := time.Now()
	if tb.last.IsZero() {
		tb.last = now
		return
	}
	el := now.Sub(tb.last)
	tb.last = now
	if el <= 0 {
		return
	}
	if tb.rate <= 0 {
		tb.tokens = float64(tb.burst)
		return
	}
	tb.tokens += float64(tb.rate) * el.Seconds()
	if tb.tokens > float64(tb.burst) {
		tb.tokens = float64(tb.burst)
	}
}

func calcBurst(rateBps int64, win time.Duration) int64 {
	if rateBps <= 0 {
		return 0
	}
	return int64(float64(rateBps) * win.Seconds())
}

func MbpsToBps(m float64) int64 {
	if m <= 0 {
		return 0
	}
	// 1 Mbps = 1_000_000 bit/s = 125_000 byte/s
	return int64(m * 1_000_000 / 8.0)
}
