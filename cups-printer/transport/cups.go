package transport

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// waitDelay is how long to wait for the output of a command that has already ended or been killed,
// since a child of it may keep the output open.
const waitDelay = time.Second

// Cups sends raw bytes to a CUPS queue via lp -o raw.
type Cups struct {
	Queue string
}

func (c Cups) String() string {
	return "cups:" + c.Queue
}

// Send has no time limit of its own: lp and lpstat run until they end or until ctx does.
func (c Cups) Send(ctx context.Context, payload []byte) error {
	// lp fails with the same status for an unknown queue and for a job cut short, so the queue is
	// checked first: an unknown one means that nothing was sent.
	if err := c.checkQueue(ctx); err != nil {
		return notSent(err)
	}

	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, "lp", "-d", c.Queue, "-o", "raw")
	cmd.Stdin = bytes.NewReader(payload)
	cmd.Stderr = &stderr
	cmd.WaitDelay = waitDelay
	if err := cmd.Start(); err != nil {
		return notSent(fmt.Errorf("cups %s: start lp: %w", c.Queue, err))
	}
	// ErrWaitDelay means that lp itself ended well.
	if err := cmd.Wait(); err != nil && !errors.Is(err, exec.ErrWaitDelay) {
		return maybeSent(fmt.Errorf("cups %s: lp failed: %w%s", c.Queue, interrupted(ctx, err), detail(&stderr)))
	}
	return nil
}

// checkQueue asks CUPS for the queue. Without lpstat there is nothing to check.
func (c Cups) checkQueue(ctx context.Context) error {
	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, "lpstat", "-p", c.Queue)
	cmd.Stderr = &stderr
	cmd.WaitDelay = waitDelay
	err := cmd.Run()
	if err == nil || errors.Is(err, exec.ErrWaitDelay) || errors.Is(err, exec.ErrNotFound) {
		return nil
	}
	return fmt.Errorf("cups %s: queue not available: %w%s%s", c.Queue, interrupted(ctx, err), detail(&stderr), portHint(c.Queue))
}

func detail(stderr *bytes.Buffer) string {
	if msg := strings.TrimSpace(stderr.String()); msg != "" {
		return ": " + msg
	}
	return ""
}
