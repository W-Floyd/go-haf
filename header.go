package haf

import (
	"bytes"
	"io"
	"strings"
)

// TextHeader is the ASCII preamble of the text-headed files (all but .hafp parts and
// .haftpt parts).
type TextHeader struct {
	FormatVersion string // "01.04.00" from FORMAT_VERSION_01.04.00
	DataVersion   string // "2026.05.13.09" from DATA_VERSION_...
	// DataAt is where DATA_VERSION_ starts: 0x20 or 0x40. The binary header follows at
	// 2*DataAt (0x40 or 0x80).
	DataAt int
}

// BinaryAt is the offset of the binary header after the text preamble.
func (h TextHeader) BinaryAt() int64 { return int64(2 * h.DataAt) }

const (
	formatTag = "FORMAT_VERSION_"
	dataTag   = "DATA_VERSION_"
)

// ReadTextHeader reads the FORMAT_VERSION/DATA_VERSION preamble. It returns ErrFormat if
// the file does not start with FORMAT_VERSION_ (a .hafp part, for example).
func ReadTextHeader(r io.ReaderAt) (TextHeader, error) {
	b, err := readAt(r, 0, 0x80)
	if err != nil {
		return TextHeader{}, err
	}
	if !bytes.HasPrefix(b, []byte(formatTag)) {
		return TextHeader{}, formatErr("no %s preamble", formatTag)
	}
	h := TextHeader{FormatVersion: cstr(b[len(formatTag):0x20])}
	for _, at := range []int{0x20, 0x40} {
		if bytes.HasPrefix(b[at:], []byte(dataTag)) {
			h.DataAt = at
			h.DataVersion = cstr(b[at+len(dataTag) : 2*at])
			return h, nil
		}
	}
	return TextHeader{}, formatErr("no %s at 0x20 or 0x40", dataTag)
}

func cstr(b []byte) string {
	if i := bytes.IndexByte(b, 0); i >= 0 {
		b = b[:i]
	}
	return strings.TrimSpace(string(b))
}
