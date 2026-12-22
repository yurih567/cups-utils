package printer_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cups-printer/job"
	"cups-printer/printer"
	"cups-printer/transport"
)

func TestPrintSmokeToFile(t *testing.T) {
	out := filepath.Join(t.TempDir(), "job.bin")

	xml := []byte(`
<Page width="80mm" padding="8">
  <Column gap="4" align="center">
    <Text align="center" size="16" weight="bold">Smoke Test</Text>
  </Column>
</Page>
`)

	err := printer.Print(context.Background(), job.Job{
		XML:    xml,
		Model:  "epson",
		Dest:   "file:" + out,
		Beep:   1,
		Drawer: true,
		Cut:    true,
		Feed:   2,
		DPI:    203,
	})
	if err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) < 32 {
		t.Fatalf("payload too small: %d bytes", len(data))
	}
	if data[0] != 0x1b || data[1] != '@' {
		t.Fatalf("missing init prefix: %v", data[:4])
	}
}

func TestPrintUsesPaperWidth(t *testing.T) {
	xml := []byte(`<Page width="80mm"><Column><Row justify="between"><Text>1x Pizza Calabresa</Text><Text>45,00</Text></Row></Column></Page>`)

	for paper, dots := range map[int]int{0: 576, 80: 576, 58: 384} {
		out := filepath.Join(t.TempDir(), "job.bin")
		err := printer.Print(context.Background(), job.Job{
			XML:     xml,
			Model:   "bematech",
			Dest:    "file:" + out,
			DPI:     203,
			PaperMm: paper,
		})
		if err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		// GS v 0 m xL xH: width of the raster in bytes (8 dots each).
		at := bytes.Index(data, []byte{0x1d, 'v', '0', 0})
		if at < 0 {
			t.Fatal("raster not found in payload")
		}
		if got := (int(data[at+4]) | int(data[at+5])<<8) * 8; got != dots {
			t.Fatalf("paper %dmm: raster width = %d dots want %d", paper, got, dots)
		}
	}
}

func TestPrintRejectsUnknownPaper(t *testing.T) {
	out := filepath.Join(t.TempDir(), "job.bin")
	err := printer.Print(context.Background(), job.Job{XML: []byte(`<Page/>`), Dest: "file:" + out, PaperMm: 76})
	if err == nil {
		t.Fatal("expected error for unsupported paper width")
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatal("nothing should reach the printer")
	}
}

func TestPrintRespectsCanceledContext(t *testing.T) {
	out := filepath.Join(t.TempDir(), "job.bin")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := printer.Print(ctx, job.Job{XML: []byte(`<Page/>`), Dest: "file:" + out})
	if !errors.Is(err, context.Canceled) || transport.MaybeSent(err) {
		t.Fatalf("want context.Canceled with nothing sent, got %v", err)
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatal("nothing should reach the printer")
	}
}

// A QRCode without width must fit a Pix code on both papers.
func TestPrintPixQRCodeWithDefaultSize(t *testing.T) {
	xml := []byte(`<Page><Column align="center"><QRCode data="` + strings.Repeat("a1", 150) + `"/></Column></Page>`)
	for _, paper := range []int{58, 80} {
		err := printer.Print(context.Background(), job.Job{
			XML:     xml,
			Dest:    "file:" + filepath.Join(t.TempDir(), "job.bin"),
			PaperMm: paper,
		})
		if err != nil {
			t.Errorf("paper %dmm: %v", paper, err)
		}
	}
}
