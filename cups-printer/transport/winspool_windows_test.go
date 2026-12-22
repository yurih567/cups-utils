package transport

import (
	"bytes"
	"os"
	"strings"
	"testing"
	"time"
)

func TestWindowsMissingPrinterIsNotSent(t *testing.T) {
	err := Windows{Printer: "Impressora que não existe"}.Send(t.Context(), []byte("cupom"))
	if err == nil || MaybeSent(err) || !strings.Contains(err.Error(), "printer not found") {
		t.Fatalf("err = %v, MaybeSent = %v", err, MaybeSent(err))
	}
}

// TestWindowsSpoolerKeepsBytes prints on a real printer whose port is a file and compares the bytes.
// The release workflow creates the printer; elsewhere the test is skipped.
func TestWindowsSpoolerKeepsBytes(t *testing.T) {
	printer, output := os.Getenv("CUPS_TEST_PRINTER"), os.Getenv("CUPS_TEST_OUTPUT")
	if printer == "" || output == "" {
		t.Skip("CUPS_TEST_PRINTER and CUPS_TEST_OUTPUT are not set")
	}
	// Every byte value, so that any conversion by the driver shows.
	var want []byte
	for i := range 100_000 {
		want = append(want, byte(i), byte(i>>8))
	}
	if err := (Windows{Printer: printer}).Send(t.Context(), want); err != nil {
		t.Fatal(err)
	}

	var got []byte
	for end := time.Now().Add(30 * time.Second); time.Now().Before(end); time.Sleep(200 * time.Millisecond) {
		// The spooler keeps the file locked while it writes.
		if got, _ = os.ReadFile(output); len(got) >= len(want) {
			break
		}
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("the port received %d bytes, sent %d; equal = false", len(got), len(want))
	}
}
