package retry

import (
	"errors"
	"math/rand"
	"time"
)

// Policy 定义上游 tiny_rag 调用的有限重试策略。
type Policy struct {
	MaxRetries int
	BaseDelay  time.Duration
	MaxDelay   time.Duration
}

// RetryableError 标记一次失败允许按策略重试。
type RetryableError struct {
	Err error
}

func (e RetryableError) Error() string { return e.Err.Error() }
func (e RetryableError) Unwrap() error { return e.Err }

// ShouldRetryStatus 判断哪些 HTTP 状态码可以安全重试。
func ShouldRetryStatus(status int) bool {
	return status == httpStatusBadGateway || status == httpStatusServiceUnavailable || status == httpStatusGatewayTimeout
}

// Do 执行带有限重试的操作，默认最多重试一次以控制 embedding API 成本。
func Do(policy Policy, fn func() error) error {
	var last error
	for attempt := 0; attempt <= policy.MaxRetries; attempt++ {
		err := fn()
		if err == nil {
			return nil
		}
		last = err
		var retryable RetryableError
		if !errors.As(err, &retryable) || attempt == policy.MaxRetries {
			return err
		}
		time.Sleep(backoff(policy, attempt))
	}
	return last
}

func backoff(policy Policy, attempt int) time.Duration {
	base := policy.BaseDelay
	if base <= 0 {
		base = 100 * time.Millisecond
	}
	maxDelay := policy.MaxDelay
	if maxDelay <= 0 {
		maxDelay = 300 * time.Millisecond
	}
	delay := base * time.Duration(1<<attempt)
	if delay > maxDelay {
		delay = maxDelay
	}
	jitterLimit := int64(delay / 4)
	if jitterLimit <= 0 {
		return delay
	}
	jitter := time.Duration(rand.Int63n(jitterLimit + 1))
	if delay+jitter > maxDelay {
		return maxDelay
	}
	return delay + jitter
}

const (
	httpStatusBadGateway         = 502
	httpStatusServiceUnavailable = 503
	httpStatusGatewayTimeout     = 504
)
