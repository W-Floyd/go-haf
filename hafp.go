package haf

import (
	"bytes"
	"io"
)

// PartMagic is the first 8 bytes of every .hafpNN part seen (hafp05, hafp07).
var PartMagic = []byte{0x02, 0x20, 0x00, 0x00, 0x02, 0x40, 0x00, 0x00}

// FirstRecord is where the first record of a part starts.
const FirstRecord = 8

const (
	tagBody  = 0x601b // first body block: u16 tag, u32 length in u16 words
	absent24 = 0xffffff
)

// Record is one feature record of a .hafp part. All offsets are absolute; the head
// stores them in u16 words from the record start.
type Record struct {
	At       int64  // record start, 4-byte aligned
	HeadLen  int    // header bytes; the body block starts at At+HeadLen
	Kind     uint8  // 4..7; selects the header layout (see FORMAT.md)
	Code     uint32 // header word at +12; meaning unknown (0x89038c0a-like)
	PlaceIDs []uint32

	BodyEnd  int64  // end of the 0x601b block
	StyleEnd int64  // end of the second block
	StyleTag uint16 // second block's tag: 0x13da, 0x140a, ...

	// Optional sections; -1 when the header marks them absent. S1 starts at StyleEnd
	// when present.
	S1, S2 int64
	// Kind >= 5: section A starts at A and is ASize bytes long.
	A, ASize int64
	// Kind 7: section C follows A and is CSize bytes long.
	CSize int64

	// End is the declared end (Kind >= 5), rounded up to 4; Kind 4 declares none and
	// End is StyleEnd. Bytes from End to Next are described by no head.
	End int64
	// Next is where the walker found the next record, or the part size.
	Next int64
}

// ParseRecordHead decodes a record header from b, which must start at the record and
// hold at least its header. It returns ErrFormat if b does not start with a record.
func ParseRecordHead(b []byte, at int64) (Record, error) {
	if len(b) < 8 || b[2] != 1 || b[3] != 0 || b[0] != b[7] || b[0] < 8 {
		return Record{}, formatErr("no record head at 0x%x", at)
	}
	r := Record{At: at, HeadLen: 2 * int(b[0]), Kind: b[1], S1: -1, S2: -1, A: -1}
	if len(b) < r.HeadLen+6 {
		return Record{}, formatErr("short record head at 0x%x", at)
	}
	fixed := 16 + 2
	switch {
	case r.Kind >= 7:
		fixed += 12
	case r.Kind >= 5:
		fixed += 6
	}
	if r.HeadLen < fixed {
		return Record{}, formatErr("record 0x%x: kind %d needs a %d-byte head, has %d", at, r.Kind, fixed, r.HeadLen)
	}
	word := func(n int64) int64 { return at + 2*n }
	if v := uint32(b[4]) | uint32(b[5])<<8 | uint32(b[6])<<16; v != absent24 {
		r.S1 = word(int64(v))
	}
	if v := le.Uint32(b[8:]); v != Absent {
		r.S2 = word(int64(v))
	}
	r.Code = le.Uint32(b[12:])
	p := 16
	switch {
	case r.Kind >= 7:
		a, asz := le.Uint32(b[p:]), le.Uint16(b[p+4:])
		ab, csz := le.Uint32(b[p+6:]), le.Uint16(b[p+10:])
		if ab != a+uint32(asz) {
			return Record{}, formatErr("record 0x%x: A+B %d != %d", at, ab, a+uint32(asz))
		}
		r.A, r.ASize, r.CSize = word(int64(a)), 2*int64(asz), 2*int64(csz)
		p += 12
	case r.Kind >= 5:
		r.A, r.ASize = word(int64(le.Uint32(b[p:]))), 2*int64(le.Uint16(b[p+4:]))
		p += 6
	}
	n := int(le.Uint16(b[p:]))
	p += 2
	if p+4*n > r.HeadLen {
		return Record{}, formatErr("record 0x%x: %d place IDs overflow a %d-byte head", at, n, r.HeadLen)
	}
	for i := range n {
		r.PlaceIDs = append(r.PlaceIDs, le.Uint32(b[p+4*i:]))
	}
	h := b[r.HeadLen:]
	if le.Uint16(h) != tagBody {
		return Record{}, formatErr("record 0x%x: no 0x601b block at +%d", at, r.HeadLen)
	}
	r.BodyEnd = at + int64(r.HeadLen) + 2*int64(le.Uint32(h[2:]))
	return r, nil
}

// Part walks the records of one .hafpNN part.
type Part struct {
	r    io.ReaderAt
	size int64
}

// OpenPart checks the part magic.
func OpenPart(r io.ReaderAt, size int64) (*Part, error) {
	b, err := readAt(r, 0, len(PartMagic))
	if err != nil {
		return nil, err
	}
	if !bytes.Equal(b, PartMagic) {
		return nil, formatErr("part magic % x", b)
	}
	return &Part{r: r, size: size}, nil
}

// window caches one span of the part for head checks and scanning.
type window struct {
	r    io.ReaderAt
	size int64
	off  int64
	buf  []byte
}

const windowSize = 4 << 20

// at returns at least n bytes from off, or fewer at the end of the part.
func (w *window) at(off int64, n int) []byte {
	if off >= w.off && off+int64(n) <= w.off+int64(len(w.buf)) {
		return w.buf[off-w.off:]
	}
	l := int64(max(n, windowSize))
	l = min(l, w.size-off)
	if l <= 0 {
		return nil
	}
	if cap(w.buf) < int(l) {
		w.buf = make([]byte, l)
	}
	w.buf = w.buf[:l]
	k, _ := w.r.ReadAt(w.buf, off)
	w.buf, w.off = w.buf[:k], off
	return w.buf
}

// maxHead is the longest record head plus the first body-block header.
const maxHead = 2*255 + 6

// head returns the record at off if one starts there.
func (w *window) head(off int64) (Record, bool) {
	b := w.at(off, maxHead)
	if len(b) < 8 || b[2] != 1 || b[3] != 0 || b[0] != b[7] || b[0] < 8 {
		return Record{}, false
	}
	r, err := ParseRecordHead(b, off)
	if err != nil || r.BodyEnd+4 > w.size {
		return Record{}, false
	}
	s := w.at(r.BodyEnd, 4)
	if len(s) < 4 || le.Uint16(s) < 2 {
		return Record{}, false
	}
	r.StyleTag = le.Uint16(s[2:])
	r.StyleEnd = r.BodyEnd + 2*int64(le.Uint16(s))
	r.End = r.StyleEnd
	switch {
	case r.Kind >= 7:
		r.End = r.A + r.ASize + r.CSize
	case r.Kind >= 5:
		r.End = r.A + r.ASize
	}
	// The second block's tag varies (0x13da, 0x140a, ...), so a head is confirmed by
	// its offsets agreeing instead.
	if r.End < r.StyleEnd || r.End > w.size {
		return Record{}, false
	}
	for _, o := range []int64{r.S2, r.A} {
		if o >= 0 && (o < r.StyleEnd || o > r.End) {
			return Record{}, false
		}
	}
	r.End = (r.End + 3) &^ 3
	return r, true
}

// scanner pairs a window for pattern scanning with one for confirming heads, so a
// confirmation reading elsewhere never invalidates the slice being scanned.
type scanner struct{ scan, check window }

// next finds the first record head at or after off, 4-byte aligned.
func (s *scanner) next(off int64) (Record, bool) {
	off = (off + 3) &^ 3
	size := s.scan.size
	for off+8 <= size {
		b := s.scan.at(off, maxHead)
		lim := len(b) - maxHead
		if off+int64(len(b)) >= size {
			lim = len(b) - 8
		}
		for i := 0; i <= lim; i += 4 {
			if b[i+2] == 1 && b[i+3] == 0 && b[i] == b[i+7] && b[i] >= 8 {
				if r, ok := s.check.head(off + int64(i)); ok {
					return r, true
				}
			}
		}
		off += int64(max(lim, 0)) + 4
	}
	return Record{}, false
}

// Records calls fn for each record in order. The next record is found by scanning from
// the end of the second body block for a valid head (pattern, body block, offsets) rather
// than trusting End, which Kind 4 heads do not declare; a corrupt or unknown stretch
// costs coverage, not the walk.
func (p *Part) Records(fn func(Record) error) error {
	w := &scanner{window{r: p.r, size: p.size}, window{r: p.r, size: p.size}}
	r, ok := w.check.head(FirstRecord)
	if !ok {
		if r, ok = w.next(FirstRecord); !ok {
			return nil
		}
	}
	for {
		nx, more := w.next(r.StyleEnd)
		r.Next = p.size
		if more {
			r.Next = nx.At
		}
		if err := fn(r); err != nil {
			return err
		}
		if !more {
			return nil
		}
		r = nx
	}
}
