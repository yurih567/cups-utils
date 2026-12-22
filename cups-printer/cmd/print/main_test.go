package main

import (
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLeftoverArgumentsAreRefused(t *testing.T) {
	tests := []struct {
		args []string
		hint string
	}{
		{[]string{"-cut", "false"}, "-cut=false"},
		{[]string{"--cut", "false", "-beep", "2"}, "-cut=false"},
		{[]string{"-partial-cut", "true"}, "-partial-cut=true"},
		{[]string{"-drawer", "0"}, "-drawer=0"},
		{[]string{"-drawer", "nao"}, "-drawer=false"},
		{[]string{"-beep", "1", "extra"}, "-cut=false"},
	}
	for _, tt := range tests {
		t.Run(strings.Join(tt.args, " "), func(t *testing.T) {
			out := filepath.Join(t.TempDir(), "job.bin")
			args := append([]string{"-template", template(t), "-dest", "file:" + out}, tt.args...)
			code, stderr := runCLI(t, args...)
			if code != exitNotSent {
				t.Fatalf("exit = %d want %d", code, exitNotSent)
			}
			if !strings.Contains(stderr, tt.hint) {
				t.Fatalf("message does not teach %s: %s", tt.hint, stderr)
			}
			if _, err := os.Stat(out); !os.IsNotExist(err) {
				t.Fatal("nothing should be sent")
			}
		})
	}
}

func TestBooleanFlagWithEquals(t *testing.T) {
	dir := t.TempDir()
	size := func(name string, extra ...string) int64 {
		out := filepath.Join(dir, name)
		code, stderr := runCLI(t, append([]string{"-template", template(t), "-dest", "file:" + out}, extra...)...)
		if code != exitOK {
			t.Fatalf("exit = %d: %s", code, stderr)
		}
		fi, err := os.Stat(out)
		if err != nil {
			t.Fatal(err)
		}
		return fi.Size()
	}
	if cut, uncut := size("cut"), size("uncut", "-cut=false"); uncut >= cut {
		t.Fatalf("-cut=false kept the cut: %d bytes, %d with cut", uncut, cut)
	}
}

func TestParseTimeout(t *testing.T) {
	for value, want := range map[string]time.Duration{"": 0, "0": 0, "0s": 0, "20s": 20 * time.Second, "1m30s": 90 * time.Second} {
		if got, err := parseTimeout(value); err != nil || got != want {
			t.Errorf("parseTimeout(%q) = %v, %v want %v", value, got, err, want)
		}
	}
	for _, value := range []string{"20", "-1s", "abc"} {
		if _, err := parseTimeout(value); err == nil {
			t.Errorf("parseTimeout(%q) should fail", value)
		}
	}
}

func TestInvalidTimeoutIsNotSent(t *testing.T) {
	if code, _ := runCLI(t, "-timeout", "20", "-dest", "stdout"); code != exitNotSent {
		t.Fatalf("exit = %d want %d", code, exitNotSent)
	}
}

// A time limit that ends before the send starts must be safe to repeat.
func TestTimeoutBeforeSending(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	code, stderr := runCLI(t, "-template", template(t), "-dest", ln.Addr().String(), "-timeout", "1ns")
	if code != exitNotSent {
		t.Fatalf("exit = %d want %d: %s", code, exitNotSent, stderr)
	}
}

func template(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "cupom.xml")
	if err := os.WriteFile(path, []byte(`<Page width="80mm"><Column><Text>Teste</Text></Column></Page>`), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// runCLI runs the command and returns its exit code and what it wrote to stderr.
func runCLI(t *testing.T, args ...string) (int, string) {
	t.Helper()
	file, err := os.CreateTemp(t.TempDir(), "stderr")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	old := os.Stderr
	os.Stderr = file
	defer func() { os.Stderr = old }()

	code := run(args)
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	msg, err := io.ReadAll(file)
	if err != nil {
		t.Fatal(err)
	}
	return code, string(msg)
}

func TestWarningsGoToStderrAndReceiptIsSent(t *testing.T) {
	dir := t.TempDir()
	xml := filepath.Join(dir, "in.xml")
	body := `<Page><Column><Image src="logo.png"/><Text sise="30">Pedido 10</Text></Column></Page>`
	if err := os.WriteFile(xml, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "job.bin")
	code, stderr := runCLI(t, "-template", xml, "-assets", dir, "-dest", "file:"+out)
	if code != exitOK {
		t.Fatalf("exit = %d: %s", code, stderr)
	}
	for _, want := range []string{"logo.png", "sise"} {
		if !strings.Contains(stderr, want) {
			t.Errorf("no warning about %q: %s", want, stderr)
		}
	}
	if n := strings.Count(stderr, "warning: "); n != 2 {
		t.Errorf("%d warnings want 2: %s", n, stderr)
	}
	if fi, err := os.Stat(out); err != nil || fi.Size() == 0 {
		t.Fatal("the receipt should be sent")
	}
}
