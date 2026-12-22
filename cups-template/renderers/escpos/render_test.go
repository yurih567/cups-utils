package escpos

import (
	"fmt"
	"image"
	"image/color"
	"strings"
	"testing"

	drivers "cups-drivers"
	"cups-template/engine"
	"cups-template/engine/displaylist"
	"cups-template/engine/font"
	"cups-template/engine/parser"

	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/oned"
	"github.com/makiuchi-d/gozxing/qrcode"
)

const pix = "00020126910014br.gov.bcb.pix2569qrcodes.exemplo.com.br/v2/9d36b84f-c70b-478f-b95c-12729b90ca25" +
	"5204000053039865406123.455802BR5925RESTAURANTE DO ZE LTDA ME6009SAO PAULO62290525PEDIDO00000000000000045216304A1B2"

// captureDriver keeps the 1-bit raster exactly as it is handed to the printer driver.
type captureDriver struct {
	drivers.Driver
	img *image.Gray
}

func (d *captureDriver) Raster(width, height int, mono []byte) ([]byte, error) {
	d.img = image.NewGray(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			if mono[y*((width+7)/8)+x/8]&(0x80>>(x%8)) == 0 {
				d.img.SetGray(x, y, color.Gray{Y: 255})
			}
		}
	}
	return []byte{0}, nil
}

func renderCommands(t *testing.T, commands []displaylist.Command) (*image.Gray, error) {
	t.Helper()
	fonts, err := font.NewDefault(203)
	if err != nil {
		t.Fatal(err)
	}
	d := &captureDriver{Driver: drivers.MustGet("generic")}
	_, err = NewRenderer(fonts, Options{Driver: d}).Render(commands)
	return d.img, err
}

func commandsFor(t *testing.T, xml string) []displaylist.Command {
	t.Helper()
	fonts, err := font.NewDefault(203)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := parser.Parse(strings.NewReader(xml))
	if err != nil {
		t.Fatal(err)
	}
	tree, err := engine.Layout(doc, engine.Options{DPI: 203, Fonts: fonts})
	if err != nil {
		t.Fatal(err)
	}
	return engine.BuildDisplayList(tree)
}

func renderXML(t *testing.T, xml string) *image.Gray {
	t.Helper()
	img, err := renderCommands(t, commandsFor(t, xml))
	if err != nil {
		t.Fatal(err)
	}
	return img
}

func blackIn(img *image.Gray, r image.Rectangle) int {
	n := 0
	r = r.Intersect(img.Bounds())
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			if img.GrayAt(x, y).Y == 0 {
				n++
			}
		}
	}
	return n
}

func TestCodesDecodeAfterMonoConversion(t *testing.T) {
	page := func(w float64) displaylist.Command { return displaylist.DrawRect{Width: w, Height: 420} }
	// 640 is wider than the head: the page shrinks, but modules must stay whole dots.
	for _, width := range []float64{576, 640} {
		for _, data := range []string{"AAA", pix, "Pedido nº 42 — São João"} {
			t.Run(fmt.Sprintf("qr/%v/%d", width, len(data)), func(t *testing.T) {
				img, err := renderCommands(t, []displaylist.Command{page(width),
					displaylist.DrawQRCode{X: 100.4, Y: 10.7, Width: 300, Height: 300, Data: data, Opacity: 0.4}})
				if err != nil {
					t.Fatal(err)
				}
				bmp, err := gozxing.NewBinaryBitmapFromImage(img)
				if err != nil {
					t.Fatal(err)
				}
				got, err := qrcode.NewQRCodeReader().Decode(bmp, nil)
				if err != nil {
					t.Fatal(err)
				}
				if got.GetText() != data {
					t.Fatalf("got %q want %q", got.GetText(), data)
				}
			})
		}
		for _, data := range []string{"7891234567895", "PEDIDO-4521", "abc 123456"} {
			t.Run(fmt.Sprintf("code128/%v/%s", width, data), func(t *testing.T) {
				img, err := renderCommands(t, []displaylist.Command{page(width),
					displaylist.DrawBarcode{X: 20.3, Y: 5, Width: 530, Height: 60, Data: data, Format: "code128"}})
				if err != nil {
					t.Fatal(err)
				}
				bmp, err := gozxing.NewBinaryBitmapFromImage(img)
				if err != nil {
					t.Fatal(err)
				}
				got, err := oned.NewCode128Reader().Decode(bmp, map[gozxing.DecodeHintType]interface{}{
					gozxing.DecodeHintType_TRY_HARDER: true,
				})
				if err != nil {
					t.Fatal(err)
				}
				if got.GetText() != data {
					t.Fatalf("got %q want %q", got.GetText(), data)
				}
			})
		}
	}
}

func TestLightTextPrintsAsSolidAsBlack(t *testing.T) {
	const tpl = `<Page width="72mm" padding="8"><Text size="20" color="%s">Obrigado pela preferência</Text></Page>`
	want := blackIn(renderXML(t, fmt.Sprintf(tpl, "black")), image.Rect(0, 0, 576, 999))
	if want == 0 {
		t.Fatal("black text printed nothing")
	}
	for _, c := range []string{"#666666", "#999999", "#dddddd", "#99999980"} {
		if got := blackIn(renderXML(t, fmt.Sprintf(tpl, c)), image.Rect(0, 0, 576, 999)); got != want {
			t.Errorf("%s: %d black dots, want %d", c, got, want)
		}
	}
	if got := blackIn(renderXML(t, fmt.Sprintf(tpl, "white")), image.Rect(0, 0, 576, 999)); got != 0 {
		t.Errorf("white text on white paper printed %d dots", got)
	}
}

func TestTextOnDarkBackgroundPrintsWhite(t *testing.T) {
	const tpl = `<Page width="72mm"><Column background="%s" padding="10"><Text size="20" color="%s">TOTAL</Text></Column></Page>`
	solid := renderXML(t, fmt.Sprintf(tpl, "black", "black"))
	full := blackIn(solid, solid.Bounds())
	for _, c := range [][2]string{{"black", "white"}, {"black", "#999999"}, {"#333333", "#dddddd"}} {
		img := renderXML(t, fmt.Sprintf(tpl, c[0], c[1]))
		white := full - blackIn(img, img.Bounds())
		if white < 200 {
			t.Errorf("%s on %s: only %d white dots", c[1], c[0], white)
		}
	}
}

func TestImagesAreDitheredAndLineArtIsNot(t *testing.T) {
	uniform := func(y uint8) image.Image {
		img := image.NewRGBA(image.Rect(0, 0, 100, 100))
		for i := range img.Pix {
			img.Pix[i] = y
			if i%4 == 3 {
				img.Pix[i] = 255
			}
		}
		return img
	}
	page := displaylist.DrawRect{Width: 576, Height: 120}
	for _, tone := range []uint8{60, 153, 200} {
		img, err := renderCommands(t, []displaylist.Command{page,
			displaylist.DrawImage{X: 10, Y: 10, Width: 100, Height: 100, Image: uniform(tone)}})
		if err != nil {
			t.Fatal(err)
		}
		got := float64(blackIn(img, image.Rect(10, 10, 110, 110))) / 10000
		want := 1 - float64(tone)/255
		if got < want-0.03 || got > want+0.03 {
			t.Errorf("tone %d: %.2f black, want about %.2f", tone, got, want)
		}
	}

	// A black square with antialiased edges keeps clean surroundings.
	square := image.NewRGBA(image.Rect(0, 0, 10, 10))
	for y := 0; y < 10; y++ {
		for x := 0; x < 10; x++ {
			square.Set(x, y, color.White)
			if x >= 3 && x < 7 && y >= 3 && y < 7 {
				square.Set(x, y, color.Black)
			}
		}
	}
	img, err := renderCommands(t, []displaylist.Command{page,
		displaylist.DrawImage{X: 0, Y: 0, Width: 40, Height: 40, Image: square}})
	if err != nil {
		t.Fatal(err)
	}
	total := blackIn(img, image.Rect(0, 0, 40, 40))
	// Smooth enlarging may round the four corners by one dot.
	if inside := blackIn(img, image.Rect(12, 12, 28, 28)); inside < 252 || total != inside {
		t.Errorf("square: %d black inside (want 256 minus corners), %d outside (want 0)", inside, total-inside)
	}
}

func TestLightLinesAndBordersPrintSolid(t *testing.T) {
	img, err := renderCommands(t, []displaylist.Command{
		displaylist.DrawRect{Width: 576, Height: 60},
		displaylist.DrawLine{X1: 10, Y1: 5, X2: 500, Y2: 5, Color: color.RGBA{R: 180, G: 180, B: 180, A: 255}, StrokeWidth: 1},
		displaylist.DrawRect{X: 10, Y: 20, Width: 100, Height: 30, Stroke: color.RGBA{R: 200, G: 200, B: 200, A: 255}, StrokeWidth: 0.5},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := blackIn(img, image.Rect(10, 5, 500, 6)); got != 490 {
		t.Errorf("line: %d black dots, want 490", got)
	}
	if got := blackIn(img, image.Rect(0, 15, 576, 60)); got != 2*100+2*28 {
		t.Errorf("border: %d black dots, want %d", got, 2*100+2*28)
	}
}

func TestRenderReturnsCodeErrors(t *testing.T) {
	_, err := renderCommands(t, commandsFor(t, `<Page width="72mm"><QRCode width="96" data="`+pix+`"/></Page>`))
	if err == nil || !strings.Contains(err.Error(), "increase width") {
		t.Fatalf("err = %v", err)
	}
}
