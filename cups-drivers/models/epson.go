package models

import drivers "cups-drivers"

func init() {
	drivers.Register(&Epson{})
	drivers.Register(&EpsonT20{})
	drivers.Register(&EpsonT88{})
}

// Epson is the Epson-branded ESC/POS dialect. Its widths are kept for compatibility;
// prefer EpsonT20 or EpsonT88 when the family is known.
type Epson struct {
	Generic
}

func (Epson) ID() string   { return "epson" }
func (Epson) Name() string { return "Epson ESC/POS" }

// PrintWidthDots matches the TM-T88 family (512 dots at 180 DPI).
func (Epson) PrintWidthDots() int { return 512 }

// Beep uses ESC ( A function 97: 3 0 'a' n c, sound pattern n (1 = A) repeated c times.
// ESC B, used by Generic, is not an Epson command. The buzzer is optional hardware that
// must be enabled in the printer settings.
func (Epson) Beep(times int) []byte {
	if times <= 0 {
		return nil // c = 0 would repeat forever
	}
	return []byte{esc, '(', 'A', 3, 0, 'a', 1, byte(min(times, maxBeeps))}
}

// EpsonT20 is the TM-T20 family: 203 DPI, 576 dots with 80mm paper.
type EpsonT20 struct {
	Epson
}

func (EpsonT20) ID() string          { return "epson-t20" }
func (EpsonT20) Name() string        { return "Epson TM-T20" }
func (EpsonT20) PrintWidthDots() int { return 576 }

// PrintWidthDots58 is 416: the printer has 420 dots, rounded down to whole raster bytes.
func (EpsonT20) PrintWidthDots58() int { return 416 }

// EpsonT88 is the TM-T88 family: 180 DPI, 512 dots with 80mm paper.
type EpsonT88 struct {
	Epson
}

func (EpsonT88) ID() string            { return "epson-t88" }
func (EpsonT88) Name() string          { return "Epson TM-T88" }
func (EpsonT88) PrintWidthDots58() int { return 360 }

var (
	_ drivers.Driver             = Epson{}
	_ drivers.Driver             = EpsonT20{}
	_ drivers.Driver             = EpsonT88{}
	_ drivers.NarrowPaperPrinter = EpsonT20{}
	_ drivers.NarrowPaperPrinter = EpsonT88{}
)
