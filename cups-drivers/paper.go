package drivers

import "fmt"

const (
	// Paper80 is the 80mm roll, the native width of every current model.
	Paper80 = 80
	// Paper58 is the 58mm roll.
	Paper58 = 58

	// printWidthDots58 is the common printable width of 58mm rolls at 203 DPI (48mm head).
	printWidthDots58 = 384
)

// NarrowPaperPrinter is optionally implemented by drivers whose printable width with a
// 58mm roll differs from the common 384 dots.
type NarrowPaperPrinter interface {
	PrintWidthDots58() int
}

// PrintWidthDots returns the printable width in dots of a model loaded with a paper roll.
// paperMm is 58 or 80; 0 means 80. It never exceeds the model's own head width.
func PrintWidthDots(d Driver, paperMm int) (int, error) {
	switch paperMm {
	case 0, Paper80:
		return d.PrintWidthDots(), nil
	case Paper58:
		if n, ok := d.(NarrowPaperPrinter); ok {
			return n.PrintWidthDots58(), nil
		}
		return min(printWidthDots58, d.PrintWidthDots()), nil
	default:
		return 0, fmt.Errorf("cups-drivers: unsupported paper width %dmm (available: %d, %d)", paperMm, Paper58, Paper80)
	}
}
