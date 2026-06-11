package retry

import (
	"errors"
	"testing"
	"time"
)

func TestShouldRetryStatus(t *testing.T) {
	for _, status := range []int{502, 503, 504} {
		if !ShouldRetryStatus(status) {
			t.Fatalf("status %d should retry", status)
		}
	}
	for _, status := range []int{400, 401, 403, 404, 409, 500} {
		if ShouldRetryStatus(status) {
			t.Fatalf("status %d should not retry", status)
		}
	}
}

func TestDoRetriesOnce(t *testing.T) {
	calls := 0
	err := Do(Policy{MaxRetries: 1}, func() error {
		calls++
		if calls == 1 {
			return RetryableError{Err: errors.New("temporary")}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("Do() error = %v", err)
	}
	if calls != 2 {
		t.Fatalf("calls = %d", calls)
	}
}

func TestDoDoesNotRetryPermanentError(t *testing.T) {
	calls := 0
	err := Do(Policy{MaxRetries: 1}, func() error {
		calls++
		return errors.New("permanent")
	})
	if err == nil {
		t.Fatalf("expected error")
	}
	if calls != 1 {
		t.Fatalf("calls = %d", calls)
	}
}

func TestBackoffIsBounded(t *testing.T) {
	got := backoff(Policy{BaseDelay: 100 * time.Millisecond, MaxDelay: 150 * time.Millisecond}, 3)
	if got <= 0 || got > 150*time.Millisecond {
		t.Fatalf("backoff = %s", got)
	}
}
