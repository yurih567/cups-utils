package parser

import (
	"bufio"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"
)

// windows1252 maps bytes 0x80-0x9F. Every other byte equals its Unicode code point. The five
// bytes the code page leaves undefined map to themselves, as browsers do.
var windows1252 = [32]rune{
	0x20AC, 0x0081, 0x201A, 0x0192, 0x201E, 0x2026, 0x2020, 0x2021,
	0x02C6, 0x2030, 0x0160, 0x2039, 0x0152, 0x008D, 0x017D, 0x008F,
	0x0090, 0x2018, 0x2019, 0x201C, 0x201D, 0x2022, 0x2013, 0x2014,
	0x02DC, 0x2122, 0x0161, 0x203A, 0x0153, 0x009D, 0x017E, 0x0178,
}

// charsetReader converts the encodings Brazilian systems still declare to UTF-8.
//
// ISO-8859-1 is read as windows-1252, like browsers do: they only differ in 0x80-0x9F, which
// are control characters in ISO-8859-1 and which files with that label use for "€" or "–".
func charsetReader(charset string, input io.Reader) (io.Reader, error) {
	switch strings.ToLower(strings.TrimSpace(charset)) {
	case "utf8":
		return input, nil
	case "iso-8859-1", "iso8859-1", "iso_8859-1", "latin1", "latin-1",
		"windows-1252", "cp1252", "cp-1252", "us-ascii", "ascii":
		return &singleByteReader{src: bufio.NewReader(input)}, nil
	default:
		return nil, fmt.Errorf("unsupported encoding %q: use UTF-8, ISO-8859-1 or windows-1252", charset)
	}
}

type singleByteReader struct {
	src     *bufio.Reader
	pending []byte
}

func (r *singleByteReader) Read(p []byte) (int, error) {
	n := 0
	for n < len(p) {
		if len(r.pending) == 0 {
			b, err := r.src.ReadByte()
			if err != nil {
				if n > 0 {
					return n, nil
				}
				return 0, err
			}
			c := rune(b)
			if b >= 0x80 && b <= 0x9F {
				c = windows1252[b-0x80]
			}
			r.pending = utf8.AppendRune(r.pending[:0], c)
		}
		copied := copy(p[n:], r.pending)
		r.pending = r.pending[copied:]
		n += copied
	}
	return n, nil
}
