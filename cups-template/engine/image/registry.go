package imagecodec

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const (
	// fetchTimeout covers the whole download: an order cannot wait long for a logo.
	fetchTimeout = 5 * time.Second
	// maxFetchBytes is the largest image accepted from a URL.
	maxFetchBytes = 10 << 20
	// maxPixels is the largest image decoded (40 megapixels, about 160 MB in memory).
	maxPixels = 40_000_000
)

type Decoder interface {
	Extensions() []string
	Decode(r io.Reader) (image.Image, error)
}

type Registry struct {
	decoders []Decoder
	client   *http.Client
}

func NewRegistry(decoders ...Decoder) *Registry {
	return &Registry{
		decoders: decoders,
		client: &http.Client{
			Timeout: fetchTimeout,
		},
	}
}

func (r *Registry) Register(d Decoder) {
	r.decoders = append(r.decoders, d)
}

func (r *Registry) DecodeFile(path string) (image.Image, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return r.decodeBytes(data, filepath.Ext(path))
}

func (r *Registry) DecodeURL(rawURL string) (image.Image, error) {
	req, err := http.NewRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, fmt.Errorf("fetch image: %w", err)
	}
	req.Header.Set("User-Agent", "cups-template/1.0")
	req.Header.Set("Accept", "image/svg+xml,image/webp,image/*;q=0.8,*/*;q=0.5")

	resp, err := r.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch image: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("fetch image: status %d", resp.StatusCode)
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxFetchBytes+1))
	if err != nil {
		return nil, fmt.Errorf("fetch image: %w", err)
	}
	if len(data) > maxFetchBytes {
		return nil, fmt.Errorf("fetch image: larger than %d MB", maxFetchBytes>>20)
	}

	return r.decodeBytes(data, extensionFromURL(rawURL), extensionFromContentType(resp.Header.Get("Content-Type")))
}

func (r *Registry) DecodeDataURI(src string) (image.Image, error) {
	if !strings.HasPrefix(src, "data:") {
		return nil, fmt.Errorf("not a data URI")
	}

	payload := strings.TrimPrefix(src, "data:")
	comma := strings.IndexByte(payload, ',')
	if comma < 0 {
		return nil, fmt.Errorf("invalid data URI")
	}

	meta := payload[:comma]
	dataPart := payload[comma+1:]

	ext := extensionFromContentType(strings.Split(meta, ";")[0])

	var data []byte
	if strings.Contains(meta, ";base64") {
		raw, err := base64.StdEncoding.DecodeString(dataPart)
		if err != nil {
			raw, err = base64.RawStdEncoding.DecodeString(dataPart)
			if err != nil {
				return nil, fmt.Errorf("decode data URI base64: %w", err)
			}
		}
		data = raw
	} else {
		decoded, err := url.QueryUnescape(dataPart)
		if err != nil {
			return nil, fmt.Errorf("decode data URI payload: %w", err)
		}
		data = []byte(decoded)
	}

	return r.decodeBytes(data, ext)
}

func (r *Registry) DecodeSource(src, assetBasePath string) (image.Image, error) {
	switch {
	case strings.HasPrefix(src, "data:"):
		return r.DecodeDataURI(src)
	case isRemoteURL(src):
		return r.DecodeURL(src)
	default:
		path := src
		if !filepath.IsAbs(path) && assetBasePath != "" {
			path = filepath.Join(assetBasePath, path)
		}
		return r.DecodeFile(path)
	}
}

func (r *Registry) Decode(ext string, reader io.Reader) (image.Image, error) {
	d := r.decoderFor(ext)
	if d == nil {
		return nil, fmt.Errorf("unsupported image format %q", normalizeExtension(ext))
	}
	return safeDecode(d, reader)
}

// decodeBytes tries the formats suggested by the source (file extension, Content-Type) and then
// the one the content itself shows, so "logo.php" or a mislabeled file still works.
func (r *Registry) decodeBytes(data []byte, hints ...string) (image.Image, error) {
	var firstErr error
	tried := map[string]bool{}
	for _, ext := range append(hints, sniffExtension(data)) {
		ext = normalizeExtension(ext)
		d := r.decoderFor(ext)
		if d == nil || tried[ext] {
			continue
		}
		tried[ext] = true
		img, err := safeDecode(d, bytes.NewReader(data))
		if err == nil {
			return img, nil
		}
		if firstErr == nil {
			firstErr = err
		}
	}
	if firstErr != nil {
		return nil, firstErr
	}
	return nil, fmt.Errorf("unsupported image format %q", strings.Join(hints, " "))
}

func (r *Registry) decoderFor(ext string) Decoder {
	ext = normalizeExtension(ext)
	for _, d := range r.decoders {
		if slices.Contains(d.Extensions(), ext) {
			return d
		}
	}
	return nil
}

// safeDecode turns a decoder panic into an error: a corrupt logo must not stop the receipt.
func safeDecode(d Decoder, reader io.Reader) (img image.Image, err error) {
	defer func() {
		if p := recover(); p != nil {
			img, err = nil, fmt.Errorf("decode image: %v", p)
		}
	}()
	return d.Decode(reader)
}

// checkSize refuses an image whose header announces more pixels than maxPixels.
func checkSize(cfg image.Config) error {
	if int64(cfg.Width)*int64(cfg.Height) > maxPixels {
		return fmt.Errorf("image is too large: %dx%d pixels", cfg.Width, cfg.Height)
	}
	return nil
}

func normalizeExtension(ext string) string {
	return strings.ToLower(strings.TrimPrefix(ext, "."))
}

func sniffExtension(data []byte) string {
	if ext := extensionFromContentType(http.DetectContentType(data)); ext != "" {
		return ext
	}
	if bytes.Contains(data[:min(len(data), 4096)], []byte("<svg")) {
		return "svg"
	}
	return ""
}

func DefaultRegistry() *Registry {
	return NewRegistry(StdDecoder{}, SVGDecoder{}, WebPDecoder{})
}

func isRemoteURL(src string) bool {
	u, err := url.Parse(src)
	if err != nil {
		return false
	}
	return u.Scheme == "http" || u.Scheme == "https"
}

func extensionFromURL(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	return strings.ToLower(strings.TrimPrefix(filepath.Ext(u.Path), "."))
}

func extensionFromContentType(ct string) string {
	ct = strings.ToLower(strings.TrimSpace(strings.Split(ct, ";")[0]))
	switch ct {
	case "image/svg+xml", "image/svg":
		return "svg"
	case "image/webp":
		return "webp"
	case "image/png", "image/x-png":
		return "png"
	case "image/jpeg", "image/jpg", "image/pjpeg":
		return "jpg"
	case "image/gif":
		return "gif"
	default:
		return ""
	}
}
