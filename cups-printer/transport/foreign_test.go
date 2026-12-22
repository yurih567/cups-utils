package transport

import (
	"strings"
	"testing"
)

func TestPrinterNamesOnWindowsUseTheSpooler(t *testing.T) {
	for dest, want := range map[string]Transport{
		"Elgin i9":           Windows{Printer: "Elgin i9"},
		"MP-4200 TH (Cópia)": Windows{Printer: "MP-4200 TH (Cópia)"},
		`\\PC\Elgin`:         Windows{Printer: `\\PC\Elgin`},
		`win:\\PC\Elgin`:     Windows{Printer: `\\PC\Elgin`},
		"win:Caixa:2":        Windows{Printer: "Caixa:2"},
		"WIN: COM3":          Windows{Printer: "COM3"},
		"192.168.0.10":       TCP{Addr: "192.168.0.10:9100"},
		"tcp://impressora":   TCP{Addr: "impressora:9100"},
		`file:C:\x.bin`:      File{Path: `C:\x.bin`},
		"cups:TM20":          Cups{Queue: "TM20"},
		"stdout":             Stdout{},
	} {
		if tr, err := parse(dest, "windows"); err != nil || tr != want {
			t.Errorf("%q = %#v, %v want %#v", dest, tr, err, want)
		}
	}
}

func TestDestinationsThatAreNotPrintersAreRefused(t *testing.T) {
	const byName, byNetwork = "printer name shown in Windows", "network address"
	tests := []struct {
		dest, hint string
		systems    []string
	}{
		{`C:\x`, byName, []string{"linux", "darwin", "windows"}},
		{"c:/x", byName, []string{"linux", "darwin", "windows"}},
		{`\\.\COM3`, byName, []string{"linux", "darwin", "windows"}},
		{"COM3", byName, []string{"windows"}},
		{"com3:", byName, []string{"windows"}},
		{"LPT1", byName, []string{"windows"}},
		{"USB001", byName, []string{"windows"}},
		{`\\PC\Elgin`, byNetwork, []string{"linux", "darwin"}},
		{"win:Elgin i9", byNetwork, []string{"linux", "darwin"}},
		{"win:", "empty", []string{"linux", "windows"}},
	}
	for _, tt := range tests {
		for _, goos := range tt.systems {
			tr, err := parse(tt.dest, goos)
			if err == nil {
				t.Errorf("%s: %q became %v", goos, tt.dest, tr)
			} else if !strings.Contains(err.Error(), tt.hint) {
				t.Errorf("%s: %q: unclear message: %v", goos, tt.dest, err)
			}
		}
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
