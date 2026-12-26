//go:build !functional && !integration

package control_test

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/evcorehq/octane-adapters/control"
)

const (
	wait     = time.Second
	tooLong  = 2 * time.Second
	soonTime = time.Millisecond
)

var errRequest = errors.New("refused")

// failAfter returns a request that fails after a time. It also fails with
// another error when its context has ended.
func failAfter(delay time.Duration) func(context.Context) error {
	return func(ctx context.Context) error {
		time.Sleep(delay)

		return errors.Join(ctx.Err(), errRequest)
	}
}

func TestInBackgroundEarlyError(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		t.Helper()

		err := control.InBackground(t.Context(), wait, failAfter(soonTime),
			func(err error) { t.Errorf("done got %v, want no call", err) })
		if !errors.Is(err, errRequest) {
			t.Errorf("InBackground = %v, want the error of the request", err)
		}
	})
}

// A request that outlives the call goes on, also after ctx has ended, and
// done gets its error.
func TestInBackgroundLateError(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		t.Helper()

		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan error)

		err := control.InBackground(ctx, wait, failAfter(tooLong),
			func(err error) { done <- err })
		if err != nil {
			t.Errorf("InBackground = %v, want nil", err)
		}

		cancel()

		err = <-done
		if !errors.Is(err, errRequest) || errors.Is(err, context.Canceled) {
			t.Errorf("done got %v, want only the error of the request", err)
		}
	})
}

// The end of ctx ends the wait.
func TestInBackgroundContextEnds(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		t.Helper()

		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		done := make(chan error)
		start := time.Now()

		err := control.InBackground(ctx, wait, failAfter(tooLong),
			func(err error) { done <- err })
		if err != nil || time.Since(start) >= wait {
			t.Errorf("InBackground = %v after %v, want nil at once",
				err, time.Since(start))
		}

		err = <-done
		if !errors.Is(err, errRequest) {
			t.Errorf("done got %v, want the error of the request", err)
		}
	})
}
