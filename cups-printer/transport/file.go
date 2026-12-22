package transport

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// devDir holds the device nodes. It is a variable only so that tests can point it elsewhere.
var devDir = "/dev"

// File writes raw bytes to a device node or regular file.
//
// A path outside /dev is created when missing (debug output). Under /dev it never is: a missing
// node means that the printer is off or unplugged, and a regular file in its place is not a printer.
type File struct {
	Path string
}

func (f File) String() string {
	return "file:" + f.Path
}

func (f File) Send(ctx context.Context, payload []byte) error {
	if err := ctx.Err(); err != nil {
		return notSent(fmt.Errorf("file %s: %w", f.Path, err))
	}

	flags := os.O_WRONLY
	fi, err := os.Stat(f.Path)
	switch {
	case os.IsNotExist(err):
		if inDevDir(f.Path) {
			return notSent(fmt.Errorf("file %s: device not found: printer off or unplugged", f.Path))
		}
		// O_CREATE follows a dangling link, which may point to /dev.
		if _, err := os.Lstat(f.Path); err == nil {
			return notSent(fmt.Errorf("file %s: link target not found", f.Path))
		}
		flags |= os.O_CREATE | os.O_TRUNC
	case err != nil:
		return notSent(fmt.Errorf("file %s: stat: %w", f.Path, err))
	case fi.Mode().IsRegular():
		if inDevDir(f.Path) {
			return notSent(fmt.Errorf("file %s: regular file, not a printer device; remove it and reconnect the printer", f.Path))
		}
		flags |= os.O_TRUNC
	}

	file, err := os.OpenFile(f.Path, flags, 0o644)
	if err != nil {
		return notSent(fmt.Errorf("file %s: open: %w", f.Path, err))
	}
	if _, err := file.Write(payload); err != nil {
		_ = file.Close()
		return maybeSent(fmt.Errorf("file %s: write: %w", f.Path, err))
	}
	if err := file.Close(); err != nil {
		return maybeSent(fmt.Errorf("file %s: close: %w", f.Path, err))
	}
	return nil
}

// inDevDir reports whether path ends up inside devDir once links are followed. The descriptors in
// /dev/fd do not count: /dev/stdout is a regular file when the shell redirects it to one.
func inDevDir(path string) bool {
	real := resolve(path)
	return within(real, resolve(devDir)) && !within(real, resolve(filepath.Join(devDir, "fd")))
}

// resolve follows the links in path as far as it exists.
func resolve(path string) string {
	path, err := filepath.Abs(path)
	if err != nil {
		return filepath.Clean(path)
	}
	if real, err := filepath.EvalSymlinks(path); err == nil {
		return real
	}
	dir := filepath.Dir(path)
	if dir == path {
		return path
	}
	return filepath.Join(resolve(dir), filepath.Base(path))
}

func within(path, dir string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// Stdout writes raw bytes to os.Stdout (debug).
type Stdout struct{}

func (Stdout) String() string { return "stdout" }

func (Stdout) Send(ctx context.Context, payload []byte) error {
	if err := ctx.Err(); err != nil {
		return notSent(fmt.Errorf("stdout: %w", err))
	}
	if _, err := os.Stdout.Write(payload); err != nil {
		return maybeSent(fmt.Errorf("stdout: write: %w", err))
	}
	return nil
}
