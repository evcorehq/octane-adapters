package control

import (
	"context"
	"time"
)

// InBackground calls request and waits at most wait for its error. When none
// comes in that time, InBackground returns nil, request goes on, and done gets
// its error at the end. The end of ctx does not stop request.
//
// Use it in [Target.SendCommand] when the API of your CSMS answers only after
// the station has answered. In a story the station answers only after the
// control call has ended, so a Target that waits for the station waits for
// nothing until a timeout. With InBackground, an early refusal still reaches
// Octane.
func InBackground(
	ctx context.Context,
	wait time.Duration,
	request func(ctx context.Context) error,
	done func(err error),
) error {
	result := make(chan error)
	left := make(chan struct{})

	go func() {
		err := request(context.WithoutCancel(ctx))

		select {
		case result <- err:
		case <-left:
			done(err)
		}
	}()

	timer := time.NewTimer(wait)
	defer timer.Stop()

	select {
	case err := <-result:
		return err
	case <-timer.C:
	case <-ctx.Done():
	}

	close(left)

	return nil
}
