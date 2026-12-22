//go:build !windows

package transport

import "errors"

func openSpool(string) (spoolJob, error) {
	return nil, errors.New("Windows printers are only available on Windows")
}
