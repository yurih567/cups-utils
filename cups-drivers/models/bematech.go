package models

import drivers "cups-drivers"

func init() {
	drivers.Register(&Bematech{})
	drivers.Register(&BematechEscPos{})
}

// Operating modes accepted by GS F9h 20h n (temporary, not saved to flash).
const (
	bematechModeEscBema = 0
	bematechModeEscPos  = 1
)

const (
	// bematechDrawerMs is within both limits given by the manual for ESC v / ESC 80h
	// (range 50-250, description 50-200).
	bematechDrawerMs = 200
	bematechBeepMs   = 200
)

// bematechInit resets the printer and then selects the command set until power-off.
//
// ESC @ must come first: in ESC/POS mode it restores the mode in effect at power-on,
// so sending it after GS F9h 20h could undo the selection. The switch itself already
// starts the new mode as if ESC @ had been executed.
func bematechInit(mode byte) []byte {
	return []byte{esc, '@', gs, 0xf9, 0x20, mode}
}

// Bematech drives the MP-4200 TH in ESC/Bema mode, using only commands of that set.
// See the MP-4200 TH Programmer's Manual rev. 1.0, chapter 3.
type Bematech struct {
	Generic
}

func (Bematech) ID() string   { return "bematech" }
func (Bematech) Name() string { return "Bematech (ESC/Bema)" }

// PrintWidthDots is 576 for typical Bematech 80mm MP models at 203 DPI.
func (Bematech) PrintWidthDots() int { return 576 }

func (Bematech) Init() []byte { return bematechInit(bematechModeEscBema) }

// ClearBuffer equals Init: a bare ESC @ could leave the selected mode.
func (b Bematech) ClearBuffer() []byte { return b.Init() }

// Cut uses ESC i (full) and ESC m (partial). GS V does not exist in this mode.
func (Bematech) Cut(partial bool) []byte {
	if partial {
		return []byte{esc, 'm'}
	}
	return []byte{esc, 'i'}
}

// Beep repeats ESC ( A 4 0 fn n1 n2 vol, whose duration is n1 + n2*256 ms.
// The command has no repeat count nor pause.
func (Bematech) Beep(times int) []byte {
	var out []byte
	for range min(times, maxBeeps) {
		out = append(out, esc, '(', 'A', 4, 0, 1, bematechBeepMs, 0, 1)
	}
	return out
}

// OpenDrawer uses ESC v n (drawer 1, pin 0) or ESC 80h n (drawer 2, pin > 0).
func (Bematech) OpenDrawer(pin int) []byte {
	if pin > 0 {
		return []byte{esc, 0x80, bematechDrawerMs}
	}
	return []byte{esc, 'v', bematechDrawerMs}
}

// BematechEscPos drives the MP-4200 TH in ESC/POS mode, using only commands of that set.
// See the MP-4200 TH Programmer's Manual rev. 1.0, chapter 4. Cut (GS V) and
// OpenDrawer (ESC p) are the generic ones.
type BematechEscPos struct {
	Generic
}

func (BematechEscPos) ID() string   { return "bematech-escpos" }
func (BematechEscPos) Name() string { return "Bematech (ESC/POS)" }

func (BematechEscPos) Init() []byte { return bematechInit(bematechModeEscPos) }

// ClearBuffer equals Init: a bare ESC @ could leave the selected mode.
func (b BematechEscPos) ClearBuffer() []byte { return b.Init() }

// Beep uses ESC ( A 5 0 'a' 'd' c t1 t2: c cycles, t1 on and t2 off, in 100 ms units.
func (BematechEscPos) Beep(times int) []byte {
	if times <= 0 {
		return nil
	}
	return []byte{esc, '(', 'A', 5, 0, 'a', 'd', byte(min(times, maxBeeps)), 2, 2}
}

var (
	_ drivers.Driver = Bematech{}
	_ drivers.Driver = BematechEscPos{}
)
