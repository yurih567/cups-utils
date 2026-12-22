package imagecodec

import (
	"bytes"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
)

// StdDecoder decodes PNG, JPEG and GIF via the Go standard library.
type StdDecoder struct{}

func (StdDecoder) Extensions() []string {
	return []string{"png", "jpg", "jpeg", "gif"}
}

func (StdDecoder) Decode(r io.Reader) (image.Image, error) {
	var header bytes.Buffer
	cfg, _, err := image.DecodeConfig(io.TeeReader(r, &header))
	if err != nil {
		return nil, fmt.Errorf("decode image: %w", err)
	}
	if err := checkSize(cfg); err != nil {
		return nil, err
	}
	img, _, err := image.Decode(io.MultiReader(&header, r))
	if err != nil {
		return nil, fmt.Errorf("decode image: %w", err)
	}
	return img, nil
}
