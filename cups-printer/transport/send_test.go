package transport_test

import (
	"bytes"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"cups-printer/transport"
)

func TestTCPSendsWholePayload(t *testing.T) {
	ln := listen(t)
	got := make(chan []byte, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			got <- nil
			return
		}
		defer conn.Close()
		data, _ := io.ReadAll(conn)
		got <- data
	}()

	want := bytes.Repeat([]byte("cupom"), 1000)
	if err := (transport.TCP{Addr: ln.Addr().String()}).Send(t.Context(), want); err != nil {
		t.Fatal(err)
	}
	if data := <-got; !bytes.Equal(data, want) {
		t.Fatalf("printer received %d bytes want %d", len(data), len(want))
	}
}

func TestTCPRefusedIsNotSent(t *testing.T) {
	ln := listen(t)
	addr := ln.Addr().String()
	_ = ln.Close()

	assertFailed(t, transport.TCP{Addr: addr}.Send(t.Context(), []byte("cupom")), false)
}

func TestTCPDroppedMidwayIsMaybeSent(t *testing.T) {
	ln := listen(t)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		_, _ = io.ReadFull(conn, make([]byte, 1024))
		_ = conn.(*net.TCPConn).SetLinger(0) // reset, like a printer switched off
		_ = conn.Close()
	}()

	assertFailed(t, transport.TCP{Addr: ln.Addr().String()}.Send(t.Context(), make([]byte, 64<<20)), true)
}

func TestFileOpenErrorIsNotSent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing", "lp0")
	assertFailed(t, transport.File{Path: path}.Send(t.Context(), []byte("cupom")), false)
}

func TestCupsWithoutLpIsNotSent(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	assertFailed(t, transport.Cups{Queue: "Cozinha"}.Send(t.Context(), []byte("cupom")), false)
}

func TestCupsUnknownQueueIsNotSent(t *testing.T) {
	fakeCups(t, "echo 'lpstat: Invalid destination name' >&2; exit 1", "exit 0")
	assertFailed(t, transport.Cups{Queue: "Cozinha"}.Send(t.Context(), []byte("cupom")), false)
}

func TestCupsLpFailureIsMaybeSent(t *testing.T) {
	fakeCups(t, "exit 0", "cat >/dev/null; exit 1")
	assertFailed(t, transport.Cups{Queue: "Cozinha"}.Send(t.Context(), []byte("cupom")), true)
}

func TestCupsSendsPayloadToLp(t *testing.T) {
	out := filepath.Join(t.TempDir(), "job")
	t.Setenv("OUT", out)
	fakeCups(t, "exit 0", `cat >"$OUT"`)

	if err := (transport.Cups{Queue: "Cozinha"}).Send(t.Context(), []byte("cupom")); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(out); string(data) != "cupom" {
		t.Fatalf("lp received %q", data)
	}
}

func TestMaybeSentIgnoresOtherErrors(t *testing.T) {
	if transport.MaybeSent(nil) || transport.MaybeSent(errors.New("invalid xml")) {
		t.Fatal("only a failed Send may have reached the printer")
	}
}

func listen(t *testing.T) net.Listener {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	return ln
}

// fakeCups puts lpstat and lp scripts first in PATH.
func fakeCups(t *testing.T, lpstat, lp string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("CUPS is not available on Windows")
	}
	dir := t.TempDir()
	for name, body := range map[string]string{"lpstat": lpstat, "lp": lp} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func assertFailed(t *testing.T, err error, maybeSent bool) {
	t.Helper()
	if err == nil {
		t.Fatal("expected Send to fail")
	}
	if got := transport.MaybeSent(err); got != maybeSent {
		t.Fatalf("MaybeSent = %v want %v (%v)", got, maybeSent, err)
	}
}
