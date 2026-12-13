// Package haf reads the HKMC/ThunderBird navigation map files (.hafp, .hafaip, .haftlt,
// .hafls, .hafr, .haftpt, .hafmma). Only what FORMAT.md marks established is decoded;
// everything else is exposed as raw words. All reads go through io.ReaderAt so multi-GB
// parts are never loaded whole.
package haf

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

var le = binary.LittleEndian

// ErrFormat reports bytes that do not match the established layout.
var ErrFormat = errors.New("haf: unexpected format")

func formatErr(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrFormat, fmt.Sprintf(format, a...))
}

// readAt reads exactly n bytes at off.
func readAt(r io.ReaderAt, off int64, n int) ([]byte, error) {
	b := make([]byte, n)
	if _, err := r.ReadAt(b, off); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, io.ErrUnexpectedEOF
		}
		return nil, err
	}
	return b, nil
}

// Absent is the value of an optional u32 offset or reference that is not present.
const Absent = 0xffffffff
