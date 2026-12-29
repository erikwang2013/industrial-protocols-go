// Copyright (c) 2026 erik <erik@erik.xyz> — https://erik.xyz

package pipeline

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"time"

	"github.com/erikwang2013/industrial-protocols-go/kernel"
)

// BackoffFunc 根据当前尝试次数计算等待时长。
type BackoffFunc func(attempt int) time.Duration

// LinearBackoff 线性退避：每次等待 base * attempt
func LinearBackoff(base time.Duration) BackoffFunc {
	return func(attempt int) time.Duration {
		return base * time.Duration(attempt)
	}
}

// ExponentialBackoff 指数退避：每次等待 base * 2^(attempt-1)
func ExponentialBackoff(base time.Duration) BackoffFunc {
	return func(attempt int) time.Duration {
		d := base
		for i := 1; i < attempt; i++ {
			d *= 2
		}
		return d
	}
}

// JitterBackoff 抖动退避：在 [d/2, 3d/2) 内随机，d = base * attempt。
func JitterBackoff(base time.Duration) BackoffFunc {
	return func(attempt int) time.Duration {
		d := base * time.Duration(attempt)
		if d <= 0 {
			return 0
		}
		return d/2 + time.Duration(rand.Int64N(int64(d)))
	}
}

func retryable(err error) bool {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	if errors.Is(err, kernel.ErrInvalidAddress) || errors.Is(err, kernel.ErrInvalidToken) {
		return false
	}
	var pe *kernel.ProtocolError
	return !errors.As(err, &pe)
}

// Retry 重试中间件。在 maxAttempts 次内重试失败的请求。
func Retry(maxAttempts int, backoff BackoffFunc) Middleware {
	if maxAttempts <= 0 {
		maxAttempts = 1
	}
	if backoff == nil {
		backoff = func(int) time.Duration { return 0 }
	}
	return func(next Handler) Handler {
		return func(ctx context.Context, req *kernel.Request) (*kernel.Response, error) {
			var lastErr error
			for i := 0; i < maxAttempts; i++ {
				resp, err := next(ctx, req)
				if err == nil {
					return resp, nil
				}
				lastErr = err
				if !retryable(err) {
					return nil, err
				}
				if i == maxAttempts-1 {
					break
				}
				if d := backoff(i + 1); d > 0 {
					timer := time.NewTimer(d)
					select {
					case <-ctx.Done():
						timer.Stop()
						return nil, ctx.Err()
					case <-timer.C:
					}
				} else if err := ctx.Err(); err != nil {
					return nil, err
				}
			}
			return nil, fmt.Errorf("%w: %w", kernel.ErrRetryExhausted, lastErr)
		}
	}
}
