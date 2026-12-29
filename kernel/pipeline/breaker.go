// Copyright (c) 2026 erik <erik@erik.xyz> — https://erik.xyz

package pipeline

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/erikwang2013/industrial-protocols-go/kernel"
)

// CircuitBreaker 熔断器。当连续失败达到阈值时打开熔断，
// 拒绝后续请求，冷却时间后进入半开状态只放行一个探测请求。
type CircuitBreaker struct {
	threshold   int
	cooldown    time.Duration
	failures    int
	lastFailure time.Time
	open        bool
	probing     bool
	mu          sync.Mutex
}

func (cb *CircuitBreaker) Middleware() Middleware {
	return func(next Handler) Handler {
		return func(ctx context.Context, req *kernel.Request) (*kernel.Response, error) {
			cb.mu.Lock()
			if cb.open {
				if !cb.probing && time.Since(cb.lastFailure) > cb.cooldown {
					cb.probing = true
				} else {
					cb.mu.Unlock()
					return nil, kernel.ErrCircuitOpen
				}
			}
			cb.mu.Unlock()

			resp, err := next(ctx, req)
			if err != nil && (errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)) {
				cb.mu.Lock()
				cb.probing = false
				cb.mu.Unlock()
				return resp, err
			}
			cb.mu.Lock()
			if err != nil {
				cb.probing = false
				cb.failures++
				cb.lastFailure = time.Now()
				if cb.failures >= cb.threshold {
					cb.open = true
				}
			} else {
				cb.failures = 0
				cb.open = false
				cb.probing = false
			}
			cb.mu.Unlock()
			return resp, err
		}
	}
}

// NewCircuitBreaker 创建熔断器。threshold 为失败阈值，cooldown 为冷却时间。
func NewCircuitBreaker(threshold int, cooldown time.Duration) *CircuitBreaker {
	if threshold < 1 {
		threshold = 1
	}
	return &CircuitBreaker{threshold: threshold, cooldown: cooldown}
}
