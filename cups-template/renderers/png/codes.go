package png

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"unicode/utf8"

	"cups-template/engine/displaylist"

	"github.com/boombuler/barcode"
	"github.com/boombuler/barcode/code128"
	"github.com/boombuler/barcode/qr"
)

const (
	// minModuleDots is the smallest module a thermal head prints legibly.
	minModuleDots = 2
	// Quiet zones, in modules, required on each side by the QR and Code 128 standards.
	qrQuietZone      = 4
	code128QuietZone = 10
)

// Codes are always black on white with whole-dot modules; opacity is ignored because a
// faded code does not scan.

func drawQRCode(dst *canvas, c displaylist.DrawQRCode) error {
	if c.Data == "" {
		return errors.New("qrcode: data is empty")
	}
	if !utf8.ValidString(c.Data) {
		return errors.New("qrcode: data is not valid UTF-8")
	}

	box := dst.codeBox(c.X, c.Y, c.Width, c.Height)
	side := min(box.Dx(), box.Dy())

	// Prefer the largest module; among equals, the strongest error correction.
	var symbol barcode.Barcode
	module, needed := 0, 0
	for _, level := range []qr.ErrorCorrectionLevel{qr.L, qr.M, qr.Q, qr.H} {
		candidate, err := qr.Encode(c.Data, level, qr.Auto)
		if err != nil {
			if symbol == nil {
				return fmt.Errorf("qrcode: %d bytes do not fit in a QR code", len(c.Data))
			}
			break
		}
		total := candidate.Bounds().Dx() + 2*qrQuietZone
		if symbol == nil {
			needed = total * minModuleDots
		}
		if m := side / total; symbol == nil || m >= module {
			symbol, module = candidate, m
		}
	}
	if module < minModuleDots {
		return fmt.Errorf("qrcode: %d bytes need a box of at least %dx%d dots, got %dx%d: increase width",
			len(c.Data), needed, needed, box.Dx(), box.Dy())
	}

	n := symbol.Bounds().Dx()
	size := (n + 2*qrQuietZone) * module
	area := centered(box, size, size)
	return dst.drawModules(area, func(x, y int) bool {
		mx, my := x/module-qrQuietZone, y/module-qrQuietZone
		return mx >= 0 && my >= 0 && mx < n && my < n && isBlack(symbol.At(mx, my))
	})
}

func drawBarcode(dst *canvas, c displaylist.DrawBarcode) error {
	if c.Format != "" && c.Format != "code128" {
		return fmt.Errorf("barcode: unsupported format %q", c.Format)
	}
	if c.Data == "" {
		return errors.New("barcode: data is empty")
	}
	// Checked here because the encoder reads some accented letters as control functions.
	for _, r := range c.Data {
		if r > 127 {
			return fmt.Errorf("barcode: %q is not supported by Code 128 (ASCII only)", r)
		}
	}
	symbol, err := code128.Encode(c.Data)
	if err != nil {
		return fmt.Errorf("barcode: %w", err)
	}

	box := dst.codeBox(c.X, c.Y, c.Width, c.Height)
	n := symbol.Bounds().Dx()
	total := n + 2*code128QuietZone
	module := box.Dx() / total
	if module < minModuleDots {
		return fmt.Errorf("barcode: %d characters need a box at least %d dots wide, got %d: increase width or shorten data",
			len(c.Data), total*minModuleDots, box.Dx())
	}
	if box.Dy() < 1 {
		return errors.New("barcode: box has no height")
	}

	area := centered(box, total*module, box.Dy())
	return dst.drawModules(area, func(x, _ int) bool {
		mx := x/module - code128QuietZone
		return mx >= 0 && mx < n && isBlack(symbol.At(mx, 0))
	})
}

// codeBox returns the whole dots inside a layout box.
func (c *canvas) codeBox(x, y, w, h float64) image.Rectangle {
	const slack = 0.01 // float noise from unit conversion
	r := image.Rectangle{
		Min: image.Pt(int(math.Ceil(x*c.scale-slack)), int(math.Ceil(y*c.scale-slack))),
		Max: image.Pt(int(math.Floor((x+w)*c.scale+slack)), int(math.Floor((y+h)*c.scale+slack))),
	}
	r.Max.X = max(r.Max.X, r.Min.X)
	r.Max.Y = max(r.Max.Y, r.Min.Y)
	return r
}

// drawModules fills area with black or white; coordinates passed to black are relative to it.
func (c *canvas) drawModules(area image.Rectangle, black func(x, y int) bool) error {
	if !area.In(c.img.Bounds()) {
		return errors.New("qrcode/barcode: does not fit in the page")
	}
	for y := area.Min.Y; y < area.Max.Y; y++ {
		for x := area.Min.X; x < area.Max.X; x++ {
			v := uint8(255)
			if black(x-area.Min.X, y-area.Min.Y) {
				v = 0
			}
			c.img.SetRGBA(x, y, color.RGBA{R: v, G: v, B: v, A: 255})
			if c.mono != nil {
				c.mono.SetGray(x, y, color.Gray{Y: v})
			}
		}
	}
	return nil
}

func centered(box image.Rectangle, w, h int) image.Rectangle {
	x := box.Min.X + (box.Dx()-w)/2
	y := box.Min.Y + (box.Dy()-h)/2
	return image.Rect(x, y, x+w, y+h)
}

func isBlack(c color.Color) bool {
	r, _, _, _ := c.RGBA()
	return r == 0
}
