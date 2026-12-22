package imagecodec

import (
	"bytes"
	"fmt"
	"image"
	"io"

	"golang.org/x/image/webp"
)

type WebPDecoder struct{}

func (WebPDecoder) Extensions() []string {
	return []string{"webp"}
}

func (WebPDecoder) Decode(r io.Reader) (image.Image, error) {
	var header bytes.Buffer
	cfg, err := webp.DecodeConfig(io.TeeReader(r, &header))
	if err != nil {
		return nil, fmt.Errorf("decode webp: %w", err)
	}
	if err := checkSize(cfg); err != nil {
		return nil, err
	}
	img, err := webp.Decode(io.MultiReader(&header, r))
	if err != nil {
		return nil, fmt.Errorf("decode webp: %w", err)
	}
	return img, nil
}
