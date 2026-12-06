package web

import (
	"context"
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

func (srl *SimpleRateLimiter) Allow(identifier string) bool {
	srl.mu.Lock()
	defer srl.mu.Unlock()

	lim, ok := srl.limiters[identifier]
	if !ok {
		lim = rate.NewLimiter(srl.limit, srl.burst)
		srl.limiters[identifier] = lim
	}

	return lim.Allow()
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
