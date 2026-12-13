package haf

import "io"

// Section is one entry of the .haftlt section table.
type Section struct {
	ID   uint8
	At   int64 // absolute
	Size int64
}

// TLTSections reads the .haftlt section table: the u32 at 0x44 is the count; from 0x80,
// count entries of (id<<24 | size, offset in u16 units). Offsets are relative to the
// first entry's, whose section starts right after the table.
func TLTSections(r io.ReaderAt) ([]Section, error) {
	h, err := readAt(r, 0x44, 4)
	if err != nil {
		return nil, err
	}
	n := int(le.Uint32(h))
	if n == 0 || n > 255 {
		return nil, formatErr("haftlt section count %d", n)
	}
	b, err := readAt(r, 0x80, 8*n)
	if err != nil {
		return nil, err
	}
	end := int64(0x80 + 8*n)
	first := int64(le.Uint32(b[4:]))
	out := make([]Section, n)
	for i := range out {
		a, off := le.Uint32(b[8*i:]), int64(le.Uint32(b[8*i+4:]))
		out[i] = Section{ID: uint8(a >> 24), At: end + 2*(off-first), Size: int64(a & 0xffffff)}
	}
	return out, nil
}
