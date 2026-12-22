package png

import (
	"image"
	"image/color"
	"strings"
	"testing"

	"cups-template/engine/displaylist"
	"cups-template/engine/font"

	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/oned"
	"github.com/makiuchi-d/gozxing/qrcode"
)

func render(t *testing.T, commands ...displaylist.Command) (*image.RGBA, error) {
	t.Helper()
	fonts, err := font.NewDefault(203)
	if err != nil {
		t.Fatal(err)
	}
	return NewRenderer(fonts).Render(commands)
}

func mustRender(t *testing.T, commands ...displaylist.Command) *image.RGBA {
	t.Helper()
	img, err := render(t, commands...)
	if err != nil {
		t.Fatal(err)
	}
	return img
}

func dark(img *image.RGBA, r image.Rectangle) int {
	n := 0
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			if luminance(img.RGBAAt(x, y)) < 128 {
				n++
			}
		}
	}
	return n
}

func TestColorOutputCodesDecode(t *testing.T) {
	img := mustRender(t, displaylist.DrawQRCode{Width: 200, Height: 200, Data: "ação BBB"})
	bmp, _ := gozxing.NewBinaryBitmapFromImage(img)
	got, err := qrcode.NewQRCodeReader().Decode(bmp, nil)
	if err != nil || got.GetText() != "ação BBB" {
		t.Fatalf("qr: %v, %v", got, err)
	}

	img = mustRender(t, displaylist.DrawBarcode{Width: 400, Height: 50, Data: "4521"})
	bmp, _ = gozxing.NewBinaryBitmapFromImage(img)
	got, err = oned.NewCode128Reader().Decode(bmp, nil)
	if err != nil || got.GetText() != "4521" {
		t.Fatalf("code128: %v, %v", got, err)
	}
}

func TestQRCodeIsCenteredWithQuietZoneAndWholeModules(t *testing.T) {
	// "AAA" is version 1: 21 modules + 8 of quiet zone = 29; 100/29 = 3 dots, 87 used.
	img := mustRender(t, displaylist.DrawQRCode{Width: 100, Height: 100, Data: "AAA"})
	symbol := image.Rect(6+12, 6+12, 6+12+63, 6+12+63)
	if total, inside := dark(img, img.Bounds()), dark(img, symbol); total != inside {
		t.Fatalf("%d dark pixels in the quiet zone", total-inside)
	}
	for my := 0; my < 21; my++ {
		for mx := 0; mx < 21; mx++ {
			p := symbol.Min.Add(image.Pt(mx*3, my*3))
			if n := dark(img, image.Rectangle{Min: p, Max: p.Add(image.Pt(3, 3))}); n != 0 && n != 9 {
				t.Fatalf("module %d,%d has %d of 9 dark pixels", mx, my, n)
			}
		}
	}
}

func TestInvalidCodesReturnError(t *testing.T) {
	cases := []struct {
		name string
		cmd  displaylist.Command
		want string
	}{
		{"qr empty", displaylist.DrawQRCode{Width: 200, Height: 200}, "empty"},
		{"qr invalid utf-8", displaylist.DrawQRCode{Width: 200, Height: 200, Data: "a\xff"}, "UTF-8"},
		{"qr small box", displaylist.DrawQRCode{Width: 57, Height: 200, Data: "AAA"}, "at least 58x58"},
		{"qr too long", displaylist.DrawQRCode{Width: 500, Height: 500, Data: strings.Repeat("a", 3000)}, "do not fit"},
		{"qr off the page", displaylist.DrawQRCode{X: -50, Width: 200, Height: 200, Data: "AAA"}, "page"},
		{"barcode empty", displaylist.DrawBarcode{Width: 200, Height: 50}, "empty"},
		{"barcode accents", displaylist.DrawBarcode{Width: 500, Height: 50, Data: "señor"}, "ASCII"},
		{"barcode small box", displaylist.DrawBarcode{Width: 100, Height: 50, Data: "PEDIDO-4521"}, "increase width"},
		{"barcode format", displaylist.DrawBarcode{Width: 200, Height: 50, Data: "1", Format: "ean13"}, "format"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if _, err := render(t, c.cmd); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err = %v, want it to contain %q", err, c.want)
			}
		})
	}
	if _, err := render(t, displaylist.DrawQRCode{Width: 58, Height: 58, Data: "AAA"}); err != nil {
		t.Fatalf("exact fit: %v", err)
	}
}

func TestBorderKeepsContent(t *testing.T) {
	gray := color.RGBA{R: 200, G: 220, B: 240, A: 255}
	img := mustRender(t,
		displaylist.DrawRect{Width: 100, Height: 60, Fill: gray, Radius: 12},
		displaylist.DrawText{X: 20, Y: 10, Width: 60, Height: 30, Text: "X", FontSize: 14, Color: color.Black},
		displaylist.DrawRect{Width: 100, Height: 60, Stroke: color.Black, StrokeWidth: 2, Radius: 12},
	)
	if dark(img, image.Rect(10, 5, 90, 55)) == 0 {
		t.Error("border erased the text")
	}
	if got := img.RGBAAt(50, 50); got != gray {
		t.Errorf("background inside the border = %v", got)
	}
	for _, p := range []image.Point{{50, 0}, {50, 1}, {0, 30}, {1, 30}, {98, 30}, {99, 30}, {50, 58}, {50, 59}} {
		if got := img.RGBAAt(p.X, p.Y); got != (color.RGBA{A: 255}) {
			t.Errorf("border at %v = %v", p, got)
		}
	}
	if got := img.RGBAAt(0, 0); got != (color.RGBA{R: 255, G: 255, B: 255, A: 255}) {
		t.Errorf("rounded corner painted: %v", got)
	}
	if got := img.RGBAAt(50, 2); got != gray {
		t.Errorf("border thicker than asked: %v", got)
	}
}

func TestTextWithoutGlyphsDrawsLikePlainText(t *testing.T) {
	draw := func(text string) *image.RGBA {
		return mustRender(t, displaylist.DrawText{
			Width: 200, Height: 40, Text: text, FontSize: 14, Color: color.Black, Align: 2,
		})
	}
	if got, want := draw("A 👨‍👩‍👧 B ❤️🍕"), draw("A B ❤"); string(got.Pix) != string(want.Pix) {
		t.Error("emoji changed the drawing")
	}
}
