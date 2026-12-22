package transport

import (
	"context"
	"errors"
	"fmt"
	"io"
)

// Windows sends raw bytes to a printer installed on Windows, through its spooler. That is how a USB
// printer is reached there.
type Windows struct {
	// Printer is the name shown by Windows, or \\computer\share.
	Printer string
}

func (w Windows) String() string {
	return "win:" + w.Printer
}

// Send returns once the spooler has the whole job, which waits in the queue while the printer is
// off, as with CUPS. The end of ctx is noticed between blocks, not inside a call to the spooler.
func (w Windows) Send(ctx context.Context, payload []byte) error {
	return sendSpool(ctx, w, payload, openSpool)
}

// spoolBlock is the most bytes given to the spooler at once.
const spoolBlock = 64 * 1024

// spoolJob is a job being written to a spooler. Exactly one of finish and abort ends it.
type spoolJob interface {
	io.Writer
	finish() error
	abort()
}

func sendSpool(ctx context.Context, w Windows, payload []byte, open func(printer string) (spoolJob, error)) error {
	if err := ctx.Err(); err != nil {
		return notSent(fmt.Errorf("%s: %w", w, err))
	}
	job, err := open(w.Printer)
	if err != nil {
		return notSent(fmt.Errorf("%s: %w", w, err))
	}

	// Windows may start printing before the job is complete, so a failure from here on is maybeSent.
	for len(payload) > 0 {
		if err := ctx.Err(); err != nil {
			job.abort()
			return maybeSent(fmt.Errorf("%s: write: %w", w, err))
		}
		n, err := job.Write(payload[:min(len(payload), spoolBlock)])
		if err == nil && n <= 0 {
			err = errors.New("short write")
		}
		if err != nil {
			job.abort()
			return maybeSent(fmt.Errorf("%s: write: %w", w, err))
		}
		payload = payload[n:]
	}
	if err := job.finish(); err != nil {
		return maybeSent(fmt.Errorf("%s: finish: %w", w, err))
	}
	return nil
}
