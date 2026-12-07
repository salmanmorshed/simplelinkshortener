package web

import (
	"context"
	"math"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

type SimpleRateLimiter struct {
	mu sync.Mutex

	limiters map[string]*rate.Limiter

	limit rate.Limit
	burst int
}

func NewSimpleRateLimiter(ctx context.Context, limit, burst int) *SimpleRateLimiter {
	srl := &SimpleRateLimiter{
		limiters: make(map[string]*rate.Limiter),
		limit:    rate.Limit(limit),
		burst:    burst,
	}

	go func() {
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				srl.cleanup()
			case <-ctx.Done():
				return
			}
		}
	}()

	return srl
}

func (srl *SimpleRateLimiter) Allow(identifier string) (bool, int) {
	srl.mu.Lock()
	defer srl.mu.Unlock()

	lim, ok := srl.limiters[identifier]
	if !ok {
		lim = rate.NewLimiter(srl.limit, srl.burst)
		srl.limiters[identifier] = lim
	}

	rsrvn := lim.Reserve()
	if delay := rsrvn.Delay(); delay > 0 {
		rsrvn.Cancel()
		return false, max(1, int(math.Ceil(delay.Seconds())))
	}

	return true, 0
}

func (srl *SimpleRateLimiter) cleanup() {
	srl.mu.Lock()
	defer srl.mu.Unlock()

	if len(srl.limiters) == 0 {
		srl.limiters = make(map[string]*rate.Limiter)
		return
	}

	for key, limiter := range srl.limiters {
		if limiter.Tokens() >= float64(srl.burst) {
			delete(srl.limiters, key)
		}
	}
}
