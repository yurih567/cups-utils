package transport

import (
	"context"
	"errors"
	"fmt"
)

// SendError is a failed Send. MaybeSent tells whether the printer may have received part of the
// job (or all of it): only when it is false is it safe to send the same job again.
type SendError struct {
	Err       error
	MaybeSent bool
}

func (e *SendError) Error() string { return e.Err.Error() }
func (e *SendError) Unwrap() error { return e.Err }

// MaybeSent reports whether err comes from a Send that may have reached the printer.
func MaybeSent(err error) bool {
	var send *SendError
	return errors.As(err, &send) && send.MaybeSent
}

// interrupted adds the reason to an error caused by the end of ctx.
func interrupted(ctx context.Context, err error) error {
	if ctx.Err() == nil || errors.Is(err, ctx.Err()) {
		return err
	}
	return fmt.Errorf("%w: %w", ctx.Err(), err)
}

func notSent(err error) error {
	return &SendError{Err: err}
}

// maybeSent is for every failure once writing begins, even with 0 bytes reported: macOS drops the
// count of a partial write when the connection is reset, so the count proves nothing.
func maybeSent(err error) error {
	return &SendError{Err: err, MaybeSent: true}
}
