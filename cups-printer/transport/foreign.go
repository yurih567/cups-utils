package transport

import (
	"fmt"
	"regexp"
	"strings"
)

var (
	drivePath   = regexp.MustCompile(`^[A-Za-z]:[\\/]`)
	windowsPort = regexp.MustCompile(`(?i)^(COM|LPT|USB)[0-9]+(:.*)?$`)
)

// namedPrinter builds the transport for a plain printer name: the spooler on Windows, CUPS elsewhere.
//
// Names that only make sense on Windows are refused on the other systems, where they would be taken
// for a CUPS queue. COM3 is a valid queue name there, so ports are refused only on Windows, whose
// spooler knows printers by name and not by port.
func namedPrinter(dest, goos string) (Transport, error) {
	share := strings.HasPrefix(dest, `\\`)
	switch {
	case strings.HasPrefix(dest, `\\.\`):
		return nil, fmt.Errorf("transport: %s: Windows devices are not supported; %s", dest, useName)
	case drivePath.MatchString(dest):
		return nil, fmt.Errorf("transport: %s: Windows paths are not supported as a printer; %s; for a debug file use file:%s", dest, useName, dest)
	case goos == "windows" && windowsPort.MatchString(dest):
		return nil, fmt.Errorf("transport: %s: Windows ports are not supported; %s", dest, useName)
	case goos == "windows":
		return Windows{Printer: dest}, nil
	case share:
		return nil, onlyOnWindows(dest)
	default:
		return Cups{Queue: dest}, nil
	}
}

const useName = "use the printer name shown in Windows or its network address (e.g. 192.168.0.10)"

func onlyOnWindows(dest string) error {
	return fmt.Errorf("transport: %s: Windows printers are only available on Windows; use the printer's network address (e.g. 192.168.0.10)", dest)
}

// portHint explains a missing queue that has the name of a Windows port.
func portHint(queue string) string {
	if !windowsPort.MatchString(queue) {
		return ""
	}
	return " (Windows ports are not supported; use the printer's network address)"
}
