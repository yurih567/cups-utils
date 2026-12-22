package render

import (
	"bytes"
	"fmt"

	drivers "cups-drivers"
	"cups-template/engine"
	"cups-template/engine/font"
	"cups-template/engine/parser"
	"cups-template/engine/units"
	escposrenderer "cups-template/renderers/escpos"
)

// Options configures XML → ESC/POS body rendering.
type Options struct {
	Driver    drivers.Driver
	AssetsDir string
	DPI       float64
	FeedLines int
	// PaperMm is the paper roll width: 58 or 80 (0 = 80).
	PaperMm int
	// Warn receives each problem that did not stop the receipt, such as an image that did not load.
	Warn func(string)
}

// Render parses template XML and returns the ESC/POS body (no cut/beep/drawer).
//
// Page width from the XML (e.g. 80mm paper) is overridden to the printable width
// of the driver with that paper so content is not clipped on the right edge.
func Render(xml []byte, opts Options) ([]byte, error) {
	if opts.Driver == nil {
		return nil, fmt.Errorf("render: driver is required")
	}
	dpi := opts.DPI
	if dpi <= 0 {
		dpi = 203
	}
	feed := opts.FeedLines
	if feed < 0 {
		feed = 0
	}

	fonts, err := font.NewDefault(dpi)
	if err != nil {
		return nil, fmt.Errorf("render: fonts: %w", err)
	}

	doc, err := parser.Parse(bytes.NewReader(xml))
	if err != nil {
		return nil, fmt.Errorf("render: parse xml: %w", err)
	}

	printDots, err := drivers.PrintWidthDots(opts.Driver, opts.PaperMm)
	if err != nil {
		return nil, err
	}
	if printDots <= 0 {
		printDots = escposrenderer.DefaultMaxWidthDots
	}
	// Layout in printable dots converted back to mm at this DPI.
	// (80mm paper ≠ printable width — heads are typically ~72mm / 576 dots.)
	printableMm := float64(printDots) * 25.4 / dpi
	doc.Root.Style.Width = units.Mm(printableMm)

	tree, err := engine.Layout(doc, engine.Options{
		DPI:           dpi,
		Fonts:         fonts,
		AssetBasePath: opts.AssetsDir,
	})
	// Read after the layout, which is where images are loaded.
	if opts.Warn != nil {
		for _, warning := range doc.Warnings {
			opts.Warn(warning)
		}
	}
	if err != nil {
		return nil, fmt.Errorf("render: layout: %w", err)
	}

	commands := engine.BuildDisplayList(tree)
	body, err := escposrenderer.NewRenderer(fonts, escposrenderer.Options{
		Driver:       opts.Driver,
		Threshold:    128,
		FeedLines:    feed,
		MaxWidthDots: printDots,
	}).Render(commands)
	if err != nil {
		return nil, fmt.Errorf("render: escpos: %w", err)
	}
	return body, nil
}
