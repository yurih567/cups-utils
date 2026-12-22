package transport

import (
	"fmt"
	"regexp"
)

var (
	drivePath   = regexp.MustCompile(`^[A-Za-z]:[\\/]`)
	windowsPort = regexp.MustCompile(`(?i)^(COM|LPT|USB)[0-9]+(:.*)?$`)
)

// checkWindowsDest refuses the ways Windows names a printer, which would otherwise be taken for a
// CUPS queue. Shares and drive paths are refused everywhere. COM3 is a valid queue name on Linux and
// macOS, so ports are refused only on Windows, where there is no CUPS and no plain name can work.
func checkWindowsDest(dest, goos string) error {
	switch {
	case len(dest) >= 2 && dest[:2] == `\\`:
		return unsupported(dest, "Windows printer shares")
	case drivePath.MatchString(dest):
		return unsupported(dest, "Windows paths")
	case goos != "windows":
		return nil
	case windowsPort.MatchString(dest):
		return unsupported(dest, "Windows ports")
	default:
		return unsupported(dest, "printer names on Windows")
	}
}

func unsupported(dest, what string) error {
	return fmt.Errorf("transport: %s: %s are not supported; use the printer's network address (e.g. 192.168.0.10)", dest, what)
}

// portHint explains a missing queue that has the name of a Windows port.
func portHint(queue string) string {
	if !windowsPort.MatchString(queue) {
		return ""
	}
	return " (Windows ports are not supported; use the printer's network address)"
}
