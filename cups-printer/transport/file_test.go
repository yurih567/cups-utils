package transport

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// fakeDev points devDir to an empty folder, so the rules for /dev run without root.
func fakeDev(t *testing.T) string {
	t.Helper()
	old := devDir
	devDir = t.TempDir()
	t.Cleanup(func() { devDir = old })
	return devDir
}

func assertNotSent(t *testing.T, err error) {
	t.Helper()
	var send *SendError
	if !errors.As(err, &send) || send.MaybeSent {
		t.Fatalf("want a SendError with nothing sent, got %v", err)
	}
}

func TestFileMissingDeviceIsNotCreated(t *testing.T) {
	dev := fakeDev(t)
	node := filepath.Join(dev, "lp0")
	dir := t.TempDir()
	link, dirLink := filepath.Join(dir, "printer"), filepath.Join(dir, "dev")
	for name, target := range map[string]string{link: node, dirLink: dev} {
		if err := os.Symlink(target, name); err != nil {
			t.Skip(err)
		}
	}

	for _, path := range []string{
		node,
		dev + "/../" + filepath.Base(dev) + "/lp0",
		link,
		filepath.Join(dirLink, "lp0"),
	} {
		assertNotSent(t, File{Path: path}.Send(t.Context(), []byte("cupom")))
		if _, err := os.Lstat(node); !os.IsNotExist(err) {
			t.Fatalf("%s: a file was created in the device folder", path)
		}
	}
}

func TestFileRegularFileInDevIsRefusedAndKept(t *testing.T) {
	node := filepath.Join(fakeDev(t), "lp0")
	if err := os.WriteFile(node, []byte("antigo"), 0o644); err != nil {
		t.Fatal(err)
	}
	assertNotSent(t, File{Path: node}.Send(t.Context(), []byte("cupom")))
	if data, _ := os.ReadFile(node); string(data) != "antigo" {
		t.Fatalf("file was changed: %q", data)
	}
}

func TestFileOutsideDevIsCreatedAndReplaced(t *testing.T) {
	dev := fakeDev(t)
	for _, path := range []string{filepath.Join(t.TempDir(), "x.bin"), dev + "-debug.bin"} {
		t.Cleanup(func() { _ = os.Remove(path) })
		for _, want := range []string{"primeiro cupom", "cupom"} {
			if err := (File{Path: path}).Send(t.Context(), []byte(want)); err != nil {
				t.Fatal(err)
			}
			if data, _ := os.ReadFile(path); string(data) != want {
				t.Fatalf("got %q want %q", data, want)
			}
		}
	}
}

// /dev/stdout is a regular file when the shell redirects it to one.
func TestFileDescriptorsAreNotDevices(t *testing.T) {
	fd := filepath.Join(fakeDev(t), "fd")
	if err := os.Mkdir(fd, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(fd, "1")
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := (File{Path: path}).Send(t.Context(), []byte("cupom")); err != nil {
		t.Fatal(err)
	}
}

func TestDevNullStillWorks(t *testing.T) {
	if _, err := os.Stat("/dev/null"); err != nil {
		t.Skip(err)
	}
	if err := (File{Path: "/dev/null"}).Send(t.Context(), []byte("cupom")); err != nil {
		t.Fatal(err)
	}
}
