package imagecodec

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func pngBytes(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 3, 2))); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestURLWithUnknownExtension(t *testing.T) {
	raw := pngBytes(t)
	svg := []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="3" height="2"></svg>`)
	cases := []struct {
		path, contentType string
		body              []byte
	}{
		{"/logo.php", "image/png", raw},
		{"/logo.php", "application/octet-stream", raw},
		{"/logo", "image/png", raw},
		{"/logo.svg", "image/png", raw},
		{"/logo.php", "image/svg+xml", svg},
		{"/logo.aspx", "text/plain", svg},
	}
	for _, tc := range cases {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", tc.contentType)
			w.Write(tc.body)
		}))
		img, err := DefaultRegistry().DecodeSource(srv.URL+tc.path, "")
		srv.Close()
		if err != nil {
			t.Errorf("%s (%s): %v", tc.path, tc.contentType, err)
		} else if img.Bounds().Dx() != 3 || img.Bounds().Dy() != 2 {
			t.Errorf("%s (%s): bounds %v", tc.path, tc.contentType, img.Bounds())
		}
	}
}

func TestURLThatIsNotAnImage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte("<html>login</html>"))
	}))
	defer srv.Close()
	if _, err := DefaultRegistry().DecodeSource(srv.URL+"/logo.php", ""); err == nil {
		t.Fatal("want an error")
	}
}

func TestFileWithUnknownExtension(t *testing.T) {
	path := filepath.Join(t.TempDir(), "logo.tmp")
	if err := os.WriteFile(path, pngBytes(t), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := DefaultRegistry().DecodeSource(path, ""); err != nil {
		t.Fatal(err)
	}
}

func TestFetchIsLimited(t *testing.T) {
	r := DefaultRegistry()
	if r.client.Timeout <= 0 || r.client.Timeout > 5*time.Second {
		t.Fatalf("timeout = %v, want at most 5s", r.client.Timeout)
	}

	slow := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Path == "/slow.png" {
			w.WriteHeader(http.StatusOK)
			w.(http.Flusher).Flush()
			<-slow
			return
		}
		w.Write(append(pngBytes(t), make([]byte, maxFetchBytes)...))
	}))
	defer srv.Close()
	defer close(slow)

	if _, err := r.DecodeURL(srv.URL + "/big.png"); err == nil || !strings.Contains(err.Error(), "larger than") {
		t.Errorf("big response: got %v", err)
	}
	r.client.Timeout = 50 * time.Millisecond
	if _, err := r.DecodeURL(srv.URL + "/slow.png"); err == nil {
		t.Error("slow response: want an error")
	}
}

func TestHugeSVGIsScaledDown(t *testing.T) {
	for _, size := range []string{
		`viewBox="0 0 2000000 1000000"`, `width="1e15" height="5e14"`,
	} {
		img, err := DefaultRegistry().Decode("svg", strings.NewReader(`<svg xmlns="http://www.w3.org/2000/svg" `+size+`></svg>`))
		if err != nil {
			t.Fatalf("%s: %v", size, err)
		}
		if b := img.Bounds(); b.Dx() != maxSVGSide || b.Dy() != maxSVGSide/2 {
			t.Errorf("%s: bounds %v", size, b)
		}
	}
	for _, size := range []string{`viewBox="0 0 Inf NaN"`, `width="Inf" height="10"`, ``} {
		img, err := DefaultRegistry().Decode("svg", strings.NewReader(`<svg xmlns="http://www.w3.org/2000/svg" `+size+`></svg>`))
		if err == nil && (img.Bounds().Dx() > maxSVGSide || img.Bounds().Dy() > maxSVGSide || img.Bounds().Empty()) {
			t.Errorf("%s: bounds %v", size, img.Bounds())
		}
	}
}

func TestHugePNGIsRefused(t *testing.T) {
	raw := pngBytes(t)
	// Rewrites the size in the IHDR chunk (offset 8 + length 4 + type 4) and its checksum.
	binary.BigEndian.PutUint32(raw[16:], 60000)
	binary.BigEndian.PutUint32(raw[20:], 60000)
	binary.BigEndian.PutUint32(raw[29:], crc32.ChecksumIEEE(raw[12:29]))
	if _, err := DefaultRegistry().Decode("png", bytes.NewReader(raw)); err == nil || !strings.Contains(err.Error(), "too large") {
		t.Fatalf("got %v", err)
	}
}
