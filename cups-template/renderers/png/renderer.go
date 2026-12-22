package png

import (
	"image"
	"image/color"
	"image/draw"
	"math"
	"strings"

	"cups-template/engine/displaylist"
	"cups-template/engine/font"
	"cups-template/engine/style"

	xdraw "golang.org/x/image/draw"
	xfont "golang.org/x/image/font"
	"golang.org/x/image/math/f64"
	"golang.org/x/image/math/fixed"
)

type Renderer struct {
	Fonts         *font.Manager
	Background    color.Color
	PaddingBottom float64
}

func NewRenderer(fonts *font.Manager) *Renderer {
	return &Renderer{
		Fonts:      fonts,
		Background: color.White,
	}
}

// Render draws the display list in color. It fails when a QR code or barcode is empty,
// invalid or too big for its box.
func (r *Renderer) Render(commands []displaylist.Command) (*image.RGBA, error) {
	c := r.newCanvas(commands, 0)
	if err := r.drawAll(c, commands); err != nil {
		return nil, err
	}
	return c.img, nil
}

// RenderMono draws the display list for a 1-bit printer: every pixel is 0 (dot) or 255.
// Text, lines and borders come out solid, images are dithered and codes keep whole-dot
// modules. Content wider than maxWidth is shrunk to it (0 = no limit). Threshold is the
// luminance below which a pixel becomes a dot (0 = 128).
func (r *Renderer) RenderMono(commands []displaylist.Command, maxWidth int, threshold uint8) (*image.Gray, error) {
	if threshold == 0 {
		threshold = 128
	}
	c := r.newCanvas(commands, maxWidth)
	c.threshold = threshold
	c.mono = image.NewGray(c.img.Bounds())
	paper := bilevel(luminance(c.img.RGBAAt(0, 0)), threshold)
	draw.Draw(c.mono, c.mono.Bounds(), &image.Uniform{C: paper}, image.Point{}, draw.Src)

	if err := r.drawAll(c, commands); err != nil {
		return nil, err
	}
	return c.mono, nil
}

func (r *Renderer) newCanvas(commands []displaylist.Command, maxWidth int) *canvas {
	bounds := measureBounds(commands)
	scale := 1.0
	if maxWidth > 0 && dots(bounds.Width) > maxWidth {
		scale = float64(maxWidth) / bounds.Width
	}
	w := max(1, dots(bounds.Width*scale))
	h := max(1, dots((bounds.Height+r.PaddingBottom)*scale))

	img := image.NewRGBA(image.Rect(0, 0, w, h))
	bg := r.Background
	if bg == nil {
		bg = color.White
	}
	draw.Draw(img, img.Bounds(), &image.Uniform{C: bg}, image.Point{}, draw.Src)
	return &canvas{img: img, scale: scale}
}

// dots rounds a length up, ignoring float noise from unit conversion: 576.0000001 is 576.
func dots(v float64) int {
	return int(math.Ceil(v - 0.01))
}

func (r *Renderer) drawAll(dst *canvas, commands []displaylist.Command) error {
	for _, cmd := range commands {
		if err := r.draw(dst, cmd); err != nil {
			return err
		}
	}
	return nil
}

func (r *Renderer) draw(dst *canvas, cmd displaylist.Command) error {
	switch c := cmd.(type) {
	case displaylist.DrawRect:
		drawRect(dst, c)
	case displaylist.DrawText:
		r.drawText(dst, c)
	case displaylist.DrawImage:
		drawImage(dst, c)
	case displaylist.DrawLine:
		drawLine(dst, c)
	case displaylist.DrawQRCode:
		return drawQRCode(dst, c)
	case displaylist.DrawBarcode:
		return drawBarcode(dst, c)
	}
	return nil
}

func measureBounds(commands []displaylist.Command) displaylist.DrawRect {
	maxX, maxY := 0.0, 0.0
	for _, cmd := range commands {
		var x2, y2 float64
		switch c := cmd.(type) {
		case displaylist.DrawRect:
			x2, y2 = c.X+c.Width, c.Y+c.Height
		case displaylist.DrawText:
			x2, y2 = c.X+c.Width, c.Y+c.Height
		case displaylist.DrawImage:
			x2, y2 = c.X+c.Width, c.Y+c.Height
		case displaylist.DrawLine:
			x2 = math.Max(c.X1, c.X2)
			y2 = math.Max(c.Y1, c.Y2) + c.StrokeWidth
		case displaylist.DrawQRCode:
			x2, y2 = c.X+c.Width, c.Y+c.Height
		case displaylist.DrawBarcode:
			x2, y2 = c.X+c.Width, c.Y+c.Height
		}
		if x2 > maxX {
			maxX = x2
		}
		if y2 > maxY {
			maxY = y2
		}
	}
	return displaylist.DrawRect{Width: maxX, Height: maxY}
}

func drawRect(dst *canvas, c displaylist.DrawRect) {
	if c.Width <= 0 || c.Height <= 0 {
		return
	}
	k := dst.scale
	x, y, w, h, radius := c.X*k, c.Y*k, c.Width*k, c.Height*k, c.Radius*k

	if c.Fill != nil {
		fillRounded(dst, x, y, w, h, radius, applyOpacity(c.Fill, c.Opacity))
	}
	if c.Stroke != nil && c.StrokeWidth > 0 {
		// Thinner than one dot would vanish between pixel centers.
		stroke := math.Max(1, c.StrokeWidth*k)
		strokeRounded(dst, x, y, w, h, radius, stroke, applyOpacity(c.Stroke, c.Opacity))
	}
}

func (r *Renderer) drawText(dst *canvas, c displaylist.DrawText) {
	if r.Fonts == nil || c.Text == "" {
		return
	}
	face, err := r.Fonts.Face(c.FontFamily, c.FontWeight, c.FontSize)
	if err != nil {
		return
	}

	metrics := face.Metrics()
	ascent := float64(metrics.Ascent) / 64
	lineH := float64(metrics.Height) / 64
	if lineH <= 0 {
		lineH = ascent + float64(metrics.Descent)/64
	}

	type textLine struct {
		text string
		x, y float64
	}
	var lines []textLine
	left, right := math.Inf(1), math.Inf(-1)
	y := c.Y + ascent
	for i, raw := range strings.Split(c.Text, "\n") {
		if i > 0 {
			y += lineH
		}
		line := r.Fonts.Printable(c.FontFamily, c.FontWeight, raw)
		textW := float64(xfont.MeasureString(face, line)) / 64
		x := c.X
		switch style.Align(c.Align) {
		case style.AlignCenter:
			x = c.X + (c.Width-textW)/2
		case style.AlignEnd:
			x = c.X + c.Width - textW
		}
		lines = append(lines, textLine{line, x, y})
		left = math.Min(left, x)
		right = math.Max(right, x+textW)
	}

	// The mask is in layout pixels, with room for glyphs that overhang their advance.
	page := image.Rect(0, 0,
		int(math.Ceil(float64(dst.img.Bounds().Dx())/dst.scale)),
		int(math.Ceil(float64(dst.img.Bounds().Dy())/dst.scale)))
	margin := lineH
	mask := image.NewAlpha(image.Rect(
		int(math.Floor(left-margin)), int(math.Floor(c.Y-margin)),
		int(math.Ceil(right+margin)), int(math.Ceil(y+margin)),
	).Intersect(page))
	for _, line := range lines {
		d := &xfont.Drawer{
			Dst:  mask,
			Src:  image.Opaque,
			Face: face,
			Dot:  fixed.Point26_6{X: fixed.Int26_6(line.x * 64), Y: fixed.Int26_6(line.y * 64)},
		}
		d.DrawString(line.text)
	}
	dst.paintMask(scaleMask(mask, dst.scale), applyOpacity(c.Color, c.Opacity))
}

func scaleMask(src *image.Alpha, scale float64) *image.Alpha {
	if scale == 1 {
		return src
	}
	b := src.Bounds()
	dst := image.NewAlpha(image.Rect(
		int(math.Floor(float64(b.Min.X)*scale)), int(math.Floor(float64(b.Min.Y)*scale)),
		int(math.Ceil(float64(b.Max.X)*scale)), int(math.Ceil(float64(b.Max.Y)*scale)),
	))
	xdraw.CatmullRom.Transform(dst, f64.Aff3{scale, 0, 0, 0, scale, 0}, src, b, xdraw.Src, nil)
	return dst
}

func drawImage(dst *canvas, c displaylist.DrawImage) {
	if c.Image == nil || c.Width <= 0 || c.Height <= 0 {
		return
	}
	k := dst.scale
	target := image.Rect(
		int(math.Round(c.X*k)),
		int(math.Round(c.Y*k)),
		int(math.Round((c.X+c.Width)*k)),
		int(math.Round((c.Y+c.Height)*k)),
	)
	scaled := image.NewRGBA(image.Rect(0, 0, target.Dx(), target.Dy()))
	xdraw.CatmullRom.Scale(scaled, scaled.Bounds(), c.Image, c.Image.Bounds(), xdraw.Over, nil)

	op := c.Opacity
	if op <= 0 || op >= 1 {
		draw.Draw(dst.img, target, scaled, image.Point{}, draw.Over)
	} else {
		draw.DrawMask(dst.img, target, scaled, image.Point{}, &image.Uniform{C: color.Alpha{A: uint8(op * 255)}}, image.Point{}, draw.Over)
	}
	if dst.mono != nil {
		dst.dither(target, scaled)
	}
}

func drawLine(dst *canvas, c displaylist.DrawLine) {
	thickness := c.StrokeWidth
	if thickness <= 0 {
		thickness = 1
	}
	k := dst.scale
	thickness = math.Max(1, thickness*k)
	x0, y0 := c.X1*k, c.Y1*k
	x1, y1 := c.X2*k, c.Y2*k
	dx := x1 - x0
	dy := y1 - y0
	steps := int(math.Ceil(math.Hypot(dx, dy)))
	if steps < 1 {
		steps = 1
	}
	mask := image.NewAlpha(image.Rect(
		int(math.Floor(math.Min(x0, x1)-thickness)), int(math.Floor(math.Min(y0, y1)-thickness)),
		int(math.Ceil(math.Max(x0, x1)+thickness))+1, int(math.Ceil(math.Max(y0, y1)+thickness))+1,
	).Intersect(dst.img.Bounds()))
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		x := x0 + dx*t
		y := y0 + dy*t
		fillCircle(mask, x, y, thickness/2)
	}
	dst.paintMask(mask, applyOpacity(c.Color, c.Opacity))
}

func fillRounded(dst *canvas, x, y, w, h, radius float64, col color.NRGBA) {
	if w <= 0 || h <= 0 {
		return
	}
	r := math.Min(radius, math.Min(w, h)/2)
	b := pixelBounds(x, y, w, h)
	for py := b.Min.Y; py < b.Max.Y; py++ {
		for px := b.Min.X; px < b.Max.X; px++ {
			if insideRounded(float64(px)+0.5, float64(py)+0.5, x, y, w, h, r) {
				dst.fillPixel(px, py, col)
			}
		}
	}
}

// strokeRounded draws only the ring between the outer edge and the edge inset by stroke;
// whatever is inside the box stays as it was.
func strokeRounded(dst *canvas, x, y, w, h, radius, stroke float64, col color.NRGBA) {
	if w <= 0 || h <= 0 {
		return
	}
	outerR := math.Min(radius, math.Min(w, h)/2)
	innerR := math.Max(0, outerR-stroke)
	ix, iy, iw, ih := x+stroke, y+stroke, w-2*stroke, h-2*stroke
	hollow := iw > 0 && ih > 0

	mask := image.NewAlpha(pixelBounds(x, y, w, h).Intersect(dst.img.Bounds()))
	b := mask.Bounds()
	for py := b.Min.Y; py < b.Max.Y; py++ {
		for px := b.Min.X; px < b.Max.X; px++ {
			cx, cy := float64(px)+0.5, float64(py)+0.5
			if !insideRounded(cx, cy, x, y, w, h, outerR) {
				continue
			}
			if hollow && insideRounded(cx, cy, ix, iy, iw, ih, innerR) {
				continue
			}
			mask.SetAlpha(px, py, color.Alpha{A: 255})
		}
	}
	dst.paintMask(mask, col)
}

func pixelBounds(x, y, w, h float64) image.Rectangle {
	return image.Rect(int(math.Floor(x)), int(math.Floor(y)), int(math.Ceil(x+w)), int(math.Ceil(y+h)))
}

func insideRounded(px, py, x, y, w, h, r float64) bool {
	if px < x || py < y || px > x+w || py > y+h {
		return false
	}
	if r <= 0 {
		return true
	}
	cx := clamp(px, x+r, x+w-r)
	cy := clamp(py, y+r, y+h-r)
	if px >= x+r && px <= x+w-r {
		return true
	}
	if py >= y+r && py <= y+h-r {
		return true
	}
	dx := px - cx
	dy := py - cy
	return dx*dx+dy*dy <= r*r
}

func fillCircle(dst *image.Alpha, cx, cy, radius float64) {
	if radius <= 0 {
		return
	}
	r := int(math.Ceil(radius))
	ix, iy := int(math.Round(cx)), int(math.Round(cy))
	for y := -r; y <= r; y++ {
		for x := -r; x <= r; x++ {
			if float64(x*x+y*y) <= radius*radius {
				dst.SetAlpha(ix+x, iy+y, color.Alpha{A: 255})
			}
		}
	}
}

// applyOpacity returns c with its alpha multiplied by opacity (0 or less means unset).
// Template colors carry straight, not premultiplied, channels.
func applyOpacity(c color.Color, opacity float64) color.NRGBA {
	if c == nil {
		return color.NRGBA{}
	}
	if opacity <= 0 {
		opacity = 1
	}
	r, g, b, a := c.RGBA()
	return color.NRGBA{
		R: uint8(r >> 8),
		G: uint8(g >> 8),
		B: uint8(b >> 8),
		A: uint8(float64(a>>8) * clamp(opacity, 0, 1)),
	}
}

func clamp(v, min, max float64) float64 {
	if v < min {
		return min
	}
	if v > max {
		return max
	}
	return v
}
