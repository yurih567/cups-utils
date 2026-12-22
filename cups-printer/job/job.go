package job

// Job describes a print request: XML body, printer model, destination, and hardware signals.
type Job struct {
	XML        []byte
	Model      string
	Dest       string
	Beep       int
	Drawer     bool
	DrawerPin  int
	Cut        bool
	PartialCut bool
	Feed       int
	Assets     string
	DPI        float64
	// PaperMm is the paper roll width: 58 or 80 (0 = 80).
	PaperMm int
	// Warn receives each problem that did not stop the receipt, such as a missing logo (optional).
	Warn func(string)
}
