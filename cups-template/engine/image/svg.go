package imagecodec

import (
	"fmt"
	"image"
	"io"
	"math"

	"github.com/srwiley/oksvg"
	"github.com/srwiley/rasterx"
)

// maxSVGSide limits the bitmap of an SVG, whose viewBox can be any number. Larger drawings are
// scaled down keeping their proportions; it is still several times the width of the print head.
const maxSVGSide = 4096

type SVGDecoder struct{}

func (SVGDecoder) Extensions() []string {
	return []string{"svg"}
}

func (SVGDecoder) Decode(r io.Reader) (image.Image, error) {
	icon, err := oksvg.ReadIconStream(r)
	if err != nil {
		return nil, fmt.Errorf("decode svg: %w", err)
	}

	vw, vh := svgSide(icon.ViewBox.W), svgSide(icon.ViewBox.H)
	icon.ViewBox.W, icon.ViewBox.H = vw, vh
	if scale := maxSVGSide / math.Max(vw, vh); scale < 1 {
		vw, vh = vw*scale, vh*scale
	}
	w := max(1, int(vw))
	h := max(1, int(vh))

	icon.SetTarget(0, 0, float64(w), float64(h))
	rgba := image.NewRGBA(image.Rect(0, 0, w, h))
	scanner := rasterx.NewScannerGV(w, h, rgba, rgba.Bounds())
	raster := rasterx.NewDasher(w, h, scanner)
	icon.Draw(raster, 1)
	return rgba, nil
}

// svgSide returns a usable viewBox side, with 128 for a missing or invalid one.
func svgSide(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < 1 {
		return 128
	}
	return v
}
