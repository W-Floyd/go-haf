package haf

import (
	"errors"
	"os"
	"slices"
	"testing"
)

// recSpec describes one synthetic .hafp record; sizes are bytes and even.
type recSpec struct {
	kind           uint8
	places         []uint32
	body, style    int // block sizes including their 6- and 4-byte headers
	s1, s2         int // optional section sizes; 0 = absent
	a, c           int // section A and C sizes (kind >= 5, kind 7)
	trailing       int // undeclared payload after the record
	tag            uint16
	code           uint32
	wantS1, wantS2 int64
	wantA, wantEnd int64
	wantStyle, wAt int64
	wantBodyEnd    int64
}

func align4(n int) int { return (n + 3) &^ 3 }

// put writes r at off and returns the offset after its trailing payload, filling in the
// expected offsets.
func (r *recSpec) put(f *buf, off int) int {
	hl := 16 + 2 + 4*len(r.places)
	switch {
	case r.kind >= 7:
		hl += 12
	case r.kind >= 5:
		hl += 6
	}
	hl = align4(hl)
	words := func(n int) uint32 { return uint32(n / 2) }
	body := off + hl
	style := body + r.body
	s1 := style + r.style
	s2 := s1 + r.s1
	a := s2 + r.s2
	end := a + r.a + r.c

	f.u8(off, uint8(hl/2))
	f.u8(off+1, r.kind)
	f.u16(off+2, 1)
	if r.s1 > 0 {
		f.u16(off+4, uint16(words(s1-off)))
		f.u8(off+6, uint8(words(s1-off)>>16))
	} else {
		f.fill(off+4, 3, 0xff)
	}
	f.u8(off+7, uint8(hl/2))
	if r.s2 > 0 {
		f.u32(off+8, words(s2-off))
	} else {
		f.u32(off+8, Absent)
	}
	f.u32(off+12, r.code)
	p := off + 16
	switch {
	case r.kind >= 7:
		f.u32(p, words(a-off))
		f.u16(p+4, uint16(words(r.a)))
		f.u32(p+6, words(a-off)+words(r.a))
		f.u16(p+10, uint16(words(r.c)))
		p += 12
	case r.kind >= 5:
		f.u32(p, words(a-off))
		f.u16(p+4, uint16(words(r.a)))
		p += 6
	}
	f.u16(p, uint16(len(r.places)))
	for i, id := range r.places {
		f.u32(p+2+4*i, id)
	}
	f.u16(body, tagBody)
	f.u32(body+2, words(r.body))
	f.fill(body+6, r.body-6, 0xff) // 0xff never starts a head: b[2] must be 1
	f.u16(style, uint16(words(r.style)))
	f.u16(style+2, r.tag)
	f.fill(style+4, r.style-4, 0x11)
	f.fill(s1, end-s1, 0x22)

	r.wAt, r.wantBodyEnd, r.wantStyle = int64(off), int64(style), int64(s1)
	r.wantS1, r.wantS2, r.wantA = -1, -1, -1
	if r.s1 > 0 {
		r.wantS1 = int64(s1)
	}
	if r.s2 > 0 {
		r.wantS2 = int64(s2)
	}
	declared := s1 // kind 4 declares nothing past the second block
	if r.kind >= 5 {
		r.wantA = int64(a)
		declared = end
	}
	r.wantEnd = int64(align4(declared))
	next := align4(end) + r.trailing
	f.fill(end, next-end, 0x33)
	return next
}

func TestPartRecords(t *testing.T) {
	specs := []recSpec{
		{kind: 4, places: []uint32{107182800}, body: 290, style: 44, tag: 0x13da, code: 0x89038c0a},
		{kind: 4, places: []uint32{107182800}, body: 206, style: 44, s1: 94, tag: 0x13da, code: 0x89038c0a},
		{kind: 6, places: []uint32{107182800, 119014500}, body: 692, style: 156, s1: 56, a: 188, tag: 0x140a, code: 0x89038c0a},
		{kind: 5, places: []uint32{119014500}, body: 130, style: 28, a: 98, trailing: 1024, tag: 0x13da, code: 0x89038c09},
		{kind: 7, places: []uint32{48082700, 119014500, 128213900}, body: 2852, style: 788, s1: 950, s2: 158, a: 944, c: 376, tag: 0x13ea, code: 0x89038c09},
		{kind: 7, places: []uint32{48082700}, body: 200, style: 40, s2: 60, a: 100, c: 20, trailing: 4096, tag: 0x13da, code: 0x89048be4},
	}
	f := &buf{}
	f.bytes(0, PartMagic)
	off := FirstRecord
	for i := range specs {
		off = specs[i].put(f, off)
	}
	r, size := f.reader()
	p, err := OpenPart(r, size)
	if err != nil {
		t.Fatal(err)
	}
	var got []Record
	if err := p.Records(func(rec Record) error { got = append(got, rec); return nil }); err != nil {
		t.Fatal(err)
	}
	if len(got) != len(specs) {
		t.Fatalf("walked %d records, built %d", len(got), len(specs))
	}
	for i, s := range specs {
		g := got[i]
		next := size
		if i+1 < len(specs) {
			next = specs[i+1].wAt
		}
		checks := []struct {
			name      string
			got, want int64
		}{
			{"At", g.At, s.wAt},
			{"Kind", int64(g.Kind), int64(s.kind)},
			{"BodyEnd", g.BodyEnd, s.wantBodyEnd},
			{"StyleEnd", g.StyleEnd, s.wantStyle},
			{"StyleTag", int64(g.StyleTag), int64(s.tag)},
			{"S1", g.S1, s.wantS1},
			{"S2", g.S2, s.wantS2},
			{"A", g.A, s.wantA},
			{"End", g.End, s.wantEnd},
			{"Next", g.Next, next},
			{"Code", int64(g.Code), int64(s.code)},
		}
		for _, c := range checks {
			if c.got != c.want {
				t.Errorf("record %d %s = 0x%x, want 0x%x", i, c.name, c.got, c.want)
			}
		}
		if !slices.Equal(g.PlaceIDs, s.places) {
			t.Errorf("record %d places %v, want %v", i, g.PlaceIDs, s.places)
		}
		// The invariant the real parts hold: a declared end never passes the next record.
		if g.End > g.Next {
			t.Errorf("record %d declared end 0x%x past next 0x%x", i, g.End, g.Next)
		}
	}
}

func TestParseRecordHeadRejects(t *testing.T) {
	good := &buf{}
	(&recSpec{kind: 5, places: []uint32{1}, body: 64, style: 8, a: 8}).put(good, 0)
	cases := []struct {
		name string
		edit func(*buf)
	}{
		{"head length bytes differ", func(f *buf) { f.u8(7, f.b[0]+1) }},
		{"third word not 1", func(f *buf) { f.u16(2, 2) }},
		{"no 0x601b block", func(f *buf) { f.u16(2*int(f.b[0]), 0x1234) }},
		{"place IDs overflow head", func(f *buf) { f.u16(22, 200) }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := &buf{b: slices.Clone(good.b)}
			c.edit(f)
			if _, err := ParseRecordHead(f.b, 0); !errors.Is(err, ErrFormat) {
				t.Errorf("err = %v, want ErrFormat", err)
			}
		})
	}
	if _, err := ParseRecordHead(good.b, 0); err != nil {
		t.Errorf("unedited head: %v", err)
	}
}

// TestRealPart walks a real part given by HAF_PART and checks the invariants FORMAT.md
// relies on.
func TestRealPart(t *testing.T) {
	path := os.Getenv("HAF_PART")
	if path == "" {
		t.Skip("HAF_PART not set")
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	st, _ := f.Stat()
	p, err := OpenPart(f, st.Size())
	if err != nil {
		t.Fatal(err)
	}
	var n, overlaps, s1off int
	prev := int64(0)
	err = p.Records(func(r Record) error {
		n++
		if r.At < prev || r.At%4 != 0 {
			t.Errorf("record at 0x%x after 0x%x or unaligned", r.At, prev)
		}
		prev = r.At
		if r.End > r.Next {
			overlaps++
		}
		if r.S1 >= 0 && r.S1 != r.StyleEnd {
			s1off++
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%d records; S1 away from the second block's end in %d", n, s1off)
	if overlaps > 0 {
		t.Errorf("%d records declare an end past the next record", overlaps)
	}
}
