package transport

import (
	"context"
	"fmt"
	"net"
	"strings"
	"time"
)

const (
	defaultTCPPort = "9100"
	dialTimeout    = 10 * time.Second
)

// TCP sends raw bytes over JetDirect (typically port 9100).
type TCP struct {
	Addr string
}

func newTCP(hostPort string) (TCP, error) {
	hostPort = strings.TrimSpace(hostPort)
	if hostPort == "" {
		return TCP{}, fmt.Errorf("transport: empty tcp address")
	}
	host, port, err := splitHostPort(hostPort)
	if err != nil {
		return TCP{}, err
	}
	if port == "" {
		port = defaultTCPPort
	}
	return TCP{Addr: net.JoinHostPort(host, port)}, nil
}

func splitHostPort(hostPort string) (host, port string, err error) {
	if strings.HasPrefix(hostPort, "[") {
		h, p, e := net.SplitHostPort(hostPort)
		return h, p, e
	}
	if strings.Count(hostPort, ":") == 1 {
		return net.SplitHostPort(hostPort)
	}
	if strings.Contains(hostPort, ":") {
		h, p, e := net.SplitHostPort(hostPort)
		return h, p, e
	}
	return hostPort, "", nil
}

func (t TCP) String() string {
	return "tcp://" + t.Addr
}

// Send gives up connecting after 10 seconds. Writing may take 30 seconds (120 for a large payload),
// or until the deadline of ctx when it has one.
func (t TCP) Send(ctx context.Context, payload []byte) error {
	dialer := net.Dialer{Timeout: dialTimeout}
	conn, err := dialer.DialContext(ctx, "tcp", t.Addr)
	if err != nil {
		return notSent(fmt.Errorf("tcp %s: dial: %w", t.Addr, interrupted(ctx, err)))
	}
	defer conn.Close()

	if _, ok := ctx.Deadline(); !ok {
		_ = conn.SetDeadline(time.Now().Add(writeTimeout(len(payload))))
	}
	stop := context.AfterFunc(ctx, func() { _ = conn.SetDeadline(time.Unix(1, 0)) })
	defer stop()
	if err := ctx.Err(); err != nil {
		return notSent(fmt.Errorf("tcp %s: %w", t.Addr, err))
	}

	for sent := 0; sent < len(payload); {
		n, err := conn.Write(payload[sent:])
		if err != nil {
			return maybeSent(fmt.Errorf("tcp %s: write: %w", t.Addr, interrupted(ctx, err)))
		}
		if n == 0 {
			return maybeSent(fmt.Errorf("tcp %s: write: short write", t.Addr))
		}
		sent += n
	}
	return nil
}

func writeTimeout(size int) time.Duration {
	if size > 32*1024 {
		return 120 * time.Second
	}
	return 30 * time.Second
}
