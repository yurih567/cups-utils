package models

import (
	"bytes"
	"testing"

	drivers "cups-drivers"
)

func TestRegistryListsModels(t *testing.T) {
	for _, id := range []string{"generic", "epson", "epson-t20", "epson-t88", "bematech", "bematech-escpos"} {
		if _, err := drivers.Get(id); err != nil {
			t.Fatalf("Get(%q): %v", id, err)
		}
	}
}

func TestUnknownModel(t *testing.T) {
	if _, err := drivers.Get("no-such-model"); err == nil {
		t.Fatal("expected error for unknown model")
	}
}

func TestModelCommands(t *testing.T) {
	const (
		esc = 0x1b
		gs  = 0x1d
	)
	bema := []byte{esc, '@', gs, 0xf9, 0x20, 0}
	escpos := []byte{esc, '@', gs, 0xf9, 0x20, 1}
	reset := []byte{esc, '@'}
	epsonBeep := []byte{esc, '(', 'A', 3, 0, 'a', 1, 2}

	type want struct {
		init, cut, partial, beep2, drawer0, drawer1 []byte
	}
	epson := want{
		init: reset,
		cut:  []byte{gs, 'V', 0}, partial: []byte{gs, 'V', 1},
		beep2:   epsonBeep,
		drawer0: []byte{esc, 'p', 0, 0x19, 0xfa}, drawer1: []byte{esc, 'p', 1, 0x19, 0xfa},
	}
	tests := map[string]want{
		"generic": {
			init: reset,
			cut:  []byte{gs, 'V', 0}, partial: []byte{gs, 'V', 1},
			beep2:   []byte{esc, 'B', 2, 2},
			drawer0: []byte{esc, 'p', 0, 0x19, 0xfa}, drawer1: []byte{esc, 'p', 1, 0x19, 0xfa},
		},
		"epson":     epson,
		"epson-t20": epson,
		"epson-t88": epson,
		"bematech": {
			init: bema,
			cut:  []byte{esc, 'i'}, partial: []byte{esc, 'm'},
			beep2: []byte{
				esc, '(', 'A', 4, 0, 1, 200, 0, 1,
				esc, '(', 'A', 4, 0, 1, 200, 0, 1,
			},
			drawer0: []byte{esc, 'v', 200}, drawer1: []byte{esc, 0x80, 200},
		},
		"bematech-escpos": {
			init: escpos,
			cut:  []byte{gs, 'V', 0}, partial: []byte{gs, 'V', 1},
			beep2:   []byte{esc, '(', 'A', 5, 0, 'a', 'd', 2, 2, 2},
			drawer0: []byte{esc, 'p', 0, 0x19, 0xfa}, drawer1: []byte{esc, 'p', 1, 0x19, 0xfa},
		},
	}
	for _, id := range drivers.List() {
		w, ok := tests[id]
		if !ok {
			t.Errorf("model %q has no expected bytes", id)
			continue
		}
		t.Run(id, func(t *testing.T) {
			d := drivers.MustGet(id)
			if d.ID() != id {
				t.Errorf("ID = %q", d.ID())
			}
			for _, c := range []struct {
				name      string
				got, want []byte
			}{
				{"Init", d.Init(), w.init},
				{"ClearBuffer", d.ClearBuffer(), w.init},
				{"LineEnd", d.LineEnd(), []byte{0x0a}},
				{"AlignLeft", d.AlignLeft(), []byte{esc, 'a', 0}},
				{"AlignCenter", d.AlignCenter(), []byte{esc, 'a', 1}},
				{"Feed(2)", d.Feed(2), []byte{0x0a, 0x0a}},
				{"Cut(false)", d.Cut(false), w.cut},
				{"Cut(true)", d.Cut(true), w.partial},
				{"Beep(0)", d.Beep(0), nil},
				{"Beep(-1)", d.Beep(-1), nil},
				{"Beep(2)", d.Beep(2), w.beep2},
				{"Beep(50)", d.Beep(50), d.Beep(9)},
				{"OpenDrawer(0)", d.OpenDrawer(0), w.drawer0},
				{"OpenDrawer(1)", d.OpenDrawer(1), w.drawer1},
			} {
				if !bytes.Equal(c.got, c.want) {
					t.Errorf("%s = % x want % x", c.name, c.got, c.want)
				}
			}
		})
	}
}

// ESC @ may restore the power-on mode, so nothing may reset after the mode switch.
func TestBematechInitEndsWithTemporaryModeSwitch(t *testing.T) {
	for id, mode := range map[string]byte{"bematech": 0, "bematech-escpos": 1} {
		d := drivers.MustGet(id)
		seq := append(append([]byte{}, d.Init()...), d.ClearBuffer()...)
		if !bytes.HasSuffix(seq, []byte{0x1d, 0xf9, 0x20, mode}) {
			t.Errorf("%s: Init+ClearBuffer = % x", id, seq)
		}
		// GS F9h 35h saves the mode to the printer memory and must never be sent.
		if bytes.Contains(seq, []byte{0x1d, 0xf9, 0x35}) {
			t.Errorf("%s: Init+ClearBuffer saves the mode: % x", id, seq)
		}
	}
}

func TestRasterEnvelope(t *testing.T) {
	d := drivers.MustGet("generic")
	data := make([]byte, 8) // 8px wide, 1 row
	out, err := d.Raster(8, 1, data)
	if err != nil {
		t.Fatal(err)
	}
	wantPrefix := []byte{0x1d, 'v', '0', 0, 1, 0, 1, 0}
	if !bytes.HasPrefix(out, wantPrefix) {
		t.Fatalf("raster prefix = %v want %v", out[:8], wantPrefix)
	}
}

func TestRasterBandsLongImage(t *testing.T) {
	d := drivers.MustGet("generic")
	width := 8
	height := 300
	rowBytes := 1
	data := make([]byte, rowBytes*height)
	out, err := d.Raster(width, height, data)
	if err != nil {
		t.Fatal(err)
	}
	// two bands: 256 + 44
	bands := 0
	i := 0
	for i+8 <= len(out) {
		if out[i] == 0x1d && out[i+1] == 'v' && out[i+2] == '0' {
			bands++
			rowBytes := int(out[i+4]) | int(out[i+5])<<8
			h := int(out[i+6]) | int(out[i+7])<<8
			i += 8 + rowBytes*h
			continue
		}
		t.Fatalf("unexpected bytes at %d: %v", i, out[i:min(i+8, len(out))])
	}
	if bands != 2 {
		t.Fatalf("expected 2 bands, got %d (len=%d)", bands, len(out))
	}
}

func TestPrintWidthDotsByPaper(t *testing.T) {
	tests := []struct {
		model string
		paper int
		want  int
	}{
		{"generic", 0, 576},
		{"generic", 80, 576},
		{"generic", 58, 384},
		{"bematech", 80, 576},
		{"bematech", 58, 384},
		{"epson", 80, 512},
		{"epson", 58, 384},
		{"epson-t20", 80, 576},
		{"epson-t20", 58, 416},
		{"epson-t88", 0, 512},
		{"epson-t88", 80, 512},
		{"epson-t88", 58, 360},
		{"bematech-escpos", 80, 576},
		{"bematech-escpos", 58, 384},
	}
	for _, tt := range tests {
		got, err := drivers.PrintWidthDots(drivers.MustGet(tt.model), tt.paper)
		if err != nil {
			t.Fatalf("PrintWidthDots(%s, %d): %v", tt.model, tt.paper, err)
		}
		if got != tt.want {
			t.Fatalf("PrintWidthDots(%s, %d) = %d want %d", tt.model, tt.paper, got, tt.want)
		}
	}
	if _, err := drivers.PrintWidthDots(drivers.MustGet("generic"), 76); err == nil {
		t.Fatal("expected error for unsupported paper width")
	}
}
