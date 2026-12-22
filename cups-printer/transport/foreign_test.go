package transport

import (
	"strings"
	"testing"
)

func TestWindowsDestinationsAreRefused(t *testing.T) {
	everywhere := []string{`\\PC\Elgin`, `\\.\COM3`, `C:\x`, `c:/x`}
	windowsOnly := []string{"COM3", "com3:", "LPT1", "USB001", "Elgin i9"}

	for _, goos := range []string{"linux", "darwin", "windows"} {
		for _, dest := range everywhere {
			assertRefused(t, dest, goos)
		}
	}
	for _, dest := range windowsOnly {
		assertRefused(t, dest, "windows")
	}
}

func TestCupsQueueNamesAreKept(t *testing.T) {
	for _, goos := range []string{"linux", "darwin"} {
		for _, dest := range []string{"COM3", "LPT1", "USB001", "TM20", "Cozinha:2andar", "fila-1.x", `Caixa\1`, "C:"} {
			tr, err := parse(dest, goos)
			if err != nil {
				t.Errorf("%s: %q refused: %v", goos, dest, err)
			} else if tr != (Cups{Queue: dest}) {
				t.Errorf("%s: %q became %v", goos, dest, tr)
			}
		}
	}
}

func TestExplicitDestinationsWorkOnWindows(t *testing.T) {
	for dest, want := range map[string]string{
		"192.168.0.10":     "tcp://192.168.0.10:9100",
		"tcp://impressora": "tcp://impressora:9100",
		`file:C:\x.bin`:    `file:C:\x.bin`,
		"cups:TM20":        "cups:TM20",
		"stdout":           "stdout",
	} {
		tr, err := parse(dest, "windows")
		if err != nil || tr.String() != want {
			t.Errorf("%q = %v, %v want %s", dest, tr, err, want)
		}
	}
}

func assertRefused(t *testing.T, dest, goos string) {
	t.Helper()
	tr, err := parse(dest, goos)
	if err == nil {
		t.Errorf("%s: %q became %v", goos, dest, tr)
		return
	}
	if msg := err.Error(); !strings.Contains(msg, "not supported") || !strings.Contains(msg, "network address") {
		t.Errorf("%s: %q: unclear message: %s", goos, dest, msg)
	}
}
