package transport_test

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"cups-printer/transport"
)

func TestCanceledBeforeSendIsNotSent(t *testing.T) {
	ln := listen(t)
	out := filepath.Join(t.TempDir(), "job")
	t.Setenv("OUT", out)
	fakeCups(t, "exit 0", `cat >"$OUT"`)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	for _, tr := range []transport.Transport{
		transport.TCP{Addr: ln.Addr().String()},
		transport.Cups{Queue: "Cozinha"},
		transport.File{Path: out},
		transport.Stdout{},
	} {
		err := tr.Send(ctx, []byte("cupom"))
		assertFailed(t, err, false)
		if !errors.Is(err, context.Canceled) {
			t.Errorf("%s: %v is not context.Canceled", tr, err)
		}
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatal("nothing should be sent")
	}
}

// The printer accepts the connection, reads a little and then stops, as with no paper.
func TestTCPInterruptedWhileWritingIsMaybeSent(t *testing.T) {
	tests := map[string]struct {
		start func(ctx context.Context, reading <-chan struct{}) (context.Context, context.CancelFunc)
		want  error
	}{
		"cancel": {func(ctx context.Context, reading <-chan struct{}) (context.Context, context.CancelFunc) {
			ctx, cancel := context.WithCancel(ctx)
			go func() { <-reading; cancel() }()
			return ctx, cancel
		}, context.Canceled},
		"deadline": {func(ctx context.Context, _ <-chan struct{}) (context.Context, context.CancelFunc) {
			return context.WithTimeout(ctx, 500*time.Millisecond)
		}, context.DeadlineExceeded},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			ln := listen(t)
			reading := make(chan struct{})
			done := make(chan struct{})
			defer close(done)
			go func() {
				conn, err := ln.Accept()
				if err != nil {
					return
				}
				defer conn.Close()
				_, _ = conn.(*net.TCPConn).Read(make([]byte, 1024))
				close(reading)
				<-done
			}()

			ctx, cancel := tt.start(t.Context(), reading)
			defer cancel()
			started := time.Now()
			err := transport.TCP{Addr: ln.Addr().String()}.Send(ctx, make([]byte, 64<<20))
			assertFailed(t, err, true)
			assertSoon(t, started)
			if !errors.Is(err, tt.want) {
				t.Fatalf("%v is not %v", err, tt.want)
			}
		})
	}
}

func TestCupsDeadlineCheckingQueueIsNotSent(t *testing.T) {
	fakeCups(t, "sleep 20", "exit 0")
	assertDeadline(t, false)
}

func TestCupsInterruptedDuringLpIsMaybeSent(t *testing.T) {
	// sleep is a child of the shell and keeps the output open after the shell is killed.
	// lp tells when it starts, since a fixed deadline could end before that on a busy machine.
	lpStarted := filepath.Join(t.TempDir(), "started")
	t.Setenv("STARTED", lpStarted)
	fakeCups(t, "exit 0", `: >"$STARTED"; sleep 20; exit 0`)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	interrupted := make(chan time.Time, 1)
	go func() {
		for ctx.Err() == nil {
			if _, err := os.Stat(lpStarted); err == nil {
				interrupted <- time.Now()
				cancel()
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
	}()

	err := transport.Cups{Queue: "Cozinha"}.Send(ctx, []byte("cupom"))
	assertFailed(t, err, true)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("%v is not context.Canceled", err)
	}
	assertSoon(t, <-interrupted)
}

func TestCupsMissingQueueNamedAsWindowsPort(t *testing.T) {
	fakeCups(t, "exit 1", "exit 0")
	err := transport.Cups{Queue: "COM3"}.Send(t.Context(), []byte("cupom"))
	assertFailed(t, err, false)
	if !strings.Contains(err.Error(), "Windows ports are not supported") {
		t.Fatalf("unclear message: %v", err)
	}
}

func assertDeadline(t *testing.T, maybeSent bool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	started := time.Now()
	err := transport.Cups{Queue: "Cozinha"}.Send(ctx, []byte("cupom"))
	assertFailed(t, err, maybeSent)
	assertSoon(t, started)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("%v is not context.DeadlineExceeded", err)
	}
}

func assertSoon(t *testing.T, started time.Time) {
	t.Helper()
	if took := time.Since(started); took > 10*time.Second {
		t.Fatalf("Send took %v after the context ended", took)
	}
}
