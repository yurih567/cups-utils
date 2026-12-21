package transport

import (
	"bytes"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// Cups sends raw bytes to a CUPS queue via lp -o raw.
type Cups struct {
	Queue string
}

func (c Cups) String() string {
	return "cups:" + c.Queue
}

func (c Cups) Send(payload []byte) error {
	// lp fails with the same status for an unknown queue and for a job cut short, so the queue is
	// checked first: an unknown one means that nothing was sent.
	if err := c.checkQueue(); err != nil {
		return notSent(err)
	}

	var stderr bytes.Buffer
	cmd := exec.Command("lp", "-d", c.Queue, "-o", "raw")
	cmd.Stdin = bytes.NewReader(payload)
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return notSent(fmt.Errorf("cups %s: start lp: %w", c.Queue, err))
	}
	if err := cmd.Wait(); err != nil {
		return maybeSent(fmt.Errorf("cups %s: lp failed: %w%s", c.Queue, err, detail(&stderr)))
	}
	return nil
}

// checkQueue asks CUPS for the queue. Without lpstat there is nothing to check.
func (c Cups) checkQueue() error {
	var stderr bytes.Buffer
	cmd := exec.Command("lpstat", "-p", c.Queue)
	cmd.Stderr = &stderr
	err := cmd.Run()
	if err == nil || errors.Is(err, exec.ErrNotFound) {
		return nil
	}
	return fmt.Errorf("cups %s: queue not available: %w%s", c.Queue, err, detail(&stderr))
}

func detail(stderr *bytes.Buffer) string {
	if msg := strings.TrimSpace(stderr.String()); msg != "" {
		return ": " + msg
	}
	return ""
}
