package png

import (
	"image"
	"image/color"
	"math"
)

// canvas is the drawing surface. It always keeps the color image and, for thermal
// output, a second 1-bit image: each command decides there how it turns into dots
// (solid ink for text and lines, dithering for images), which a single threshold
// over the finished picture cannot do.
type canvas struct {
	img       *image.RGBA
	mono      *image.Gray // nil for color output; pixels are only 0 or 255
	threshold uint8
	// scale converts layout pixels to canvas pixels (below 1 when the content is
	// wider than the print head).
	scale float64
}

// paintMask draws text, lines and borders: a single color through a coverage mask.
func (c *canvas) paintMask(mask *image.Alpha, col color.NRGBA) {
	b := mask.Bounds().Intersect(c.img.Bounds())
	if b.Empty() || col.A == 0 {
		return
	}
	if c.mono != nil {
		c.inkMask(mask, b, col)
	}
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if a := mask.AlphaAt(x, y).A; a > 0 {
				c.img.SetRGBA(x, y, blend(c.img.RGBAAt(x, y), col, a))
			}
		}
	}
}

// inkMask draws the mask on the 1-bit image as solid dots. The ink contrasts with what
// is already there, so any color that differs from its background stays legible: light
// gray on white prints black, white on black prints white, white on white is invisible.
func (c *canvas) inkMask(mask *image.Alpha, b image.Rectangle, col color.NRGBA) {
	covered := func(x, y int) bool {
		return 255-int(mask.AlphaAt(x, y).A) < int(c.threshold)
	}

	var count, dark, sumR, sumG, sumB int
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if !covered(x, y) {
				continue
			}
			p := c.img.RGBAAt(x, y)
			sumR += int(p.R)
			sumG += int(p.G)
			sumB += int(p.B)
			if c.mono.GrayAt(x, y).Y == 0 {
				dark++
			}
			count++
		}
	}
	if count == 0 {
		return
	}

	back := color.RGBA{R: uint8(sumR / count), G: uint8(sumG / count), B: uint8(sumB / count), A: 255}
	front := blend(back, col, 255)
	if front == back {
		return
	}

	ink := color.Gray{Y: 0}
	switch {
	case dark*10 >= count*9: // solid black background
		ink.Y = 255
	case dark*10 > count && luminance(front) > luminance(back): // dithered background
		ink.Y = 255
	}
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if covered(x, y) {
				c.mono.SetGray(x, y, ink)
			}
		}
	}
}

// fillPixel paints one pixel of a filled area. Fills are not dithered: the dots would
// make the text on top of them hard to read.
func (c *canvas) fillPixel(x, y int, col color.NRGBA) {
	if !image.Pt(x, y).In(c.img.Bounds()) || col.A == 0 {
		return
	}
	p := blend(c.img.RGBAAt(x, y), col, 255)
	c.img.SetRGBA(x, y, p)
	if c.mono != nil {
		c.mono.SetGray(x, y, bilevel(luminance(p), c.threshold))
	}
}

const (
	// Tones this close to black or white print solid, so flat areas stay clean.
	nearBlack = 24
	nearWhite = 243
	// A pixel whose neighborhood spans this much is an antialiased edge, not a tone. The
	// radius also covers the wider ramps of enlarged images.
	edgeContrast = 160
	edgeRadius   = 2
)

// dither converts the opaque part of an image just drawn at area to 1 bit using
// Floyd-Steinberg. Solid areas and sharp edges are kept crisp, so logos, line art and
// codes sent as images are not dirtied.
func (c *canvas) dither(area image.Rectangle, drawn *image.RGBA) {
	b := area.Intersect(c.img.Bounds())
	if b.Empty() {
		return
	}
	w, h := b.Dx(), b.Dy()
	lum := make([]float64, w*h)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			lum[y*w+x] = luminance(c.img.RGBAAt(b.Min.X+x, b.Min.Y+y))
		}
	}

	isEdge := func(x, y int) bool {
		lo, hi := 255.0, 0.0
		for ny := max(0, y-edgeRadius); ny <= min(h-1, y+edgeRadius); ny++ {
			for nx := max(0, x-edgeRadius); nx <= min(w-1, x+edgeRadius); nx++ {
				lo = math.Min(lo, lum[ny*w+nx])
				hi = math.Max(hi, lum[ny*w+nx])
			}
		}
		return hi-lo >= edgeContrast
	}

	// Rows are padded by one on each side so the error never needs bounds checks.
	current := make([]float64, w+2)
	next := make([]float64, w+2)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			px, py := b.Min.X+x, b.Min.Y+y
			if drawn.RGBAAt(px-area.Min.X, py-area.Min.Y).A == 0 {
				continue
			}
			l := lum[y*w+x]
			if l <= nearBlack || l >= nearWhite || isEdge(x, y) {
				c.mono.SetGray(px, py, bilevel(l, c.threshold))
				continue
			}
			v := l + current[x+1]
			dot := bilevel(v, c.threshold)
			c.mono.SetGray(px, py, dot)
			e := v - float64(dot.Y)
			current[x+2] += e * 7 / 16
			next[x] += e * 3 / 16
			next[x+1] += e * 5 / 16
			next[x+2] += e * 1 / 16
		}
		current, next = next, current
		clear(next)
	}
}

func bilevel(lum float64, threshold uint8) color.Gray {
	if lum < float64(threshold) {
		return color.Gray{Y: 0}
	}
	return color.Gray{Y: 255}
}

func luminance(c color.RGBA) float64 {
	return float64(int(c.R)*299+int(c.G)*587+int(c.B)*114) / 1000
}

// blend composes col, further attenuated by coverage, over an opaque or translucent pixel.
func blend(dst color.RGBA, col color.NRGBA, coverage uint8) color.RGBA {
	a := (int(col.A)*int(coverage) + 127) / 255
	mix := func(s, d uint8) uint8 {
		return uint8((int(s)*a + int(d)*(255-a) + 127) / 255)
	}
	return color.RGBA{R: mix(col.R, dst.R), G: mix(col.G, dst.G), B: mix(col.B, dst.B), A: mix(255, dst.A)}
}
