package haf

import (
	"errors"
	"os"
	"testing"
)

func TestReadTextHeader(t *testing.T) {
	cases := []struct {
		name    string
		build   func(*buf)
		want    TextHeader
		wantErr bool
	}{
		{"data at 0x20 (.hafls, .haftlt)", func(f *buf) { f.textHeader("01.04.00", "2026.05.13.09", 0x20) },
			TextHeader{"01.04.00", "2026.05.13.09", 0x20}, false},
		{"data at 0x40 (.hafaip, .hafr, .hafp)", func(f *buf) { f.textHeader("03.09.09", "2026.05.13.03", 0x40) },
			TextHeader{"03.09.09", "2026.05.13.03", 0x40}, false},
		{"part, no preamble", func(f *buf) { f.bytes(0, PartMagic); f.grow(0x80) }, TextHeader{}, true},
		{"no data version", func(f *buf) { f.bytes(0, []byte(formatTag+"01.00.00")); f.grow(0x80) }, TextHeader{}, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := &buf{}
			c.build(f)
			r, _ := f.reader()
			got, err := ReadTextHeader(r)
			if c.wantErr {
				if !errors.Is(err, ErrFormat) {
					t.Fatalf("err = %v, want ErrFormat", err)
				}
				return
			}
			if err != nil || got != c.want || got.BinaryAt() != int64(2*c.want.DataAt) {
				t.Fatalf("got %+v, %v; want %+v", got, err, c.want)
			}
		})
	}
}

// signPoint is one synthetic SIGN record: its cell, its offset in the cell, and its ID.
type signPoint struct {
	cell    Cell
	dx, dy  uint16
	heading uint16
	id      uint32
}

// buildSign lays out a SIGN-style grid file: 2x2 L1 cells over naBox, 2x2 L2 cells
// each, blocks after the L2 tables, the attribute table last.
func buildSign(points []signPoint) *buf {
	const l1c, l1r, l2c, l2r = 2, 2, 2, 2
	f := &buf{}
	f.textHeader("02.02.02", "2026.04.09.58", 0x40)
	f.u32(0x84, 0x100/4)
	f.u32(0x8c, uint32(len(points)))
	f.u32(0x90, 0x20200000)
	f.box(0x94, naBox)
	f.u16(0xa4, l1c)
	f.u16(0xa6, l1r)
	f.u16(0xa8, l2c)
	f.u16(0xaa, l2r)
	f.fill(0x100, 4*l1c*l1r, 0xff)
	// Group points by cell, in the order Blocks visits them.
	byCell := map[Cell][]signPoint{}
	var used []int // L1 indexes with points, in order
	for _, p := range points {
		i := p.cell.Row*l1c + p.cell.Col
		if len(byCell) == 0 || !containsInt(used, i) {
			used = append(used, i)
		}
		byCell[p.cell] = append(byCell[p.cell], p)
	}
	sortInts(used)
	tables := 0x100 + 4*l1c*l1r
	data := tables + len(used)*8*l2c*l2r
	g := Grid{H: GridHeader{Box: naBox, L1Cols: l1c, L1Rows: l1r, L2Cols: l2c, L2Rows: l2r}}
	for k, i := range used {
		tab := tables + k*8*l2c*l2r
		f.u32(0x100+4*i, uint32(tab/4))
		f.fill(tab, 8*l2c*l2r, 0xff)
		for j := range l2c * l2r {
			c := Cell{Col: i % l1c, Row: i / l1c, SubCol: j % l2c, SubRow: j / l2c}
			ps := byCell[c]
			if len(ps) == 0 {
				continue
			}
			size := 16 + SignRecordSize*len(ps)
			f.u32(tab+8*j, uint32(data/4))
			f.u32(tab+8*j+4, uint32(size/2))
			o := g.CellOrigin(c)
			f.u32(data, uint32(len(ps)))
			f.i32(data+4, o.Lon)
			f.i32(data+8, o.Lat)
			for n, p := range ps {
				r := data + 16 + SignRecordSize*n
				f.u16(r, 0xc123)
				f.u16(r+2, p.dx)
				f.u16(r+4, p.dy)
				f.u16(r+6, p.heading)
				f.u32(r+8, p.id)
				f.u32(r+14, 0x29d8f8b6)
			}
			data = align4(data + size)
		}
	}
	f.u32(0x88, uint32(data/4))
	ids := make([]signPoint, len(points))
	for _, p := range points {
		ids[p.id-1] = p
	}
	for n, p := range ids {
		a := data + 12*n
		f.u32(a, uint32(n+1))
		f.u16(a+4, uint16(p.cell.Col))
		f.u16(a+6, uint16(p.cell.Row))
		f.u16(a+8, uint16(p.cell.SubCol))
		f.u16(a+10, uint16(p.cell.SubRow))
	}
	return f
}

func containsInt(s []int, v int) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

func sortInts(s []int) {
	for i := range s {
		for j := i + 1; j < len(s); j++ {
			if s[j] < s[i] {
				s[i], s[j] = s[j], s[i]
			}
		}
	}
}

func TestGridSign(t *testing.T) {
	points := []signPoint{
		{Cell{0, 0, 1, 1}, 28113, 2043, 26, 3},
		{Cell{0, 0, 1, 1}, 28113, 2043, 93, 1},
		{Cell{1, 0, 0, 1}, 100, 59999, 359, 4},
		{Cell{1, 1, 1, 0}, 0, 0, 0, 2},
	}
	f := buildSign(points)
	r, _ := f.reader()
	g, err := OpenGrid(r)
	if err != nil {
		t.Fatal(err)
	}
	var seen []SignRecord
	err = g.Blocks(func(b Block) error {
		if b.Origin != g.CellOrigin(b.Cell) {
			t.Errorf("block %v origin %v, cell origin %v", b.Cell, b.Origin, g.CellOrigin(b.Cell))
		}
		recs, err := g.SignRecords(b)
		if err != nil {
			return err
		}
		for _, rec := range recs {
			p := points[indexOfID(points, rec.ID)]
			want := g.CellOrigin(p.cell)
			want.Lon += int32(p.dx)
			want.Lat += int32(p.dy)
			if b.Cell != p.cell || rec.Pos != want || rec.Heading != p.heading || rec.Type != 0xc123 {
				t.Errorf("id %d: cell %v pos %v heading %d; want %v %v %d", rec.ID, b.Cell, rec.Pos, rec.Heading, p.cell, want, p.heading)
			}
		}
		seen = append(seen, recs...)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(seen) != len(points) {
		t.Fatalf("decoded %d points, built %d", len(seen), len(points))
	}
	attrs, err := g.Attrs()
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range attrs {
		if p := points[indexOfID(points, a.ID)]; a.Cell != p.cell {
			t.Errorf("attr id %d cell %v, want %v", a.ID, a.Cell, p.cell)
		}
	}
	// 128 deg of longitude / 2 cells / 2 subcells.
	if w, h := g.H.SubcellSize(); w != 32*UnitsPerDegree || h != (naBox.Max.Lat-naBox.Min.Lat)/4 {
		t.Errorf("subcell %dx%d", w, h)
	}
}

func indexOfID(ps []signPoint, id uint32) int {
	for i, p := range ps {
		if p.id == id {
			return i
		}
	}
	panic("no such id")
}

func TestOpenGridRejectsWideL1(t *testing.T) {
	f := buildSign([]signPoint{{Cell{0, 0, 0, 0}, 1, 1, 1, 1}})
	// Point the first L2 table one table further, as VIT_NA.hafaip's 8-byte L1 does.
	f.u32(0x100, f.u32At(0x100)+0x10)
	r, _ := f.reader()
	if _, err := OpenGrid(r); !errors.Is(err, ErrFormat) {
		t.Fatalf("err = %v, want ErrFormat", err)
	}
}

func (f *buf) u32At(off int) uint32 { return le.Uint32(f.b[off:]) }

// placeSpec is one synthetic place entry.
type placeSpec struct {
	key         uint32
	typ         uint8
	first       uint32
	flags       uint16
	count       uint32
	name, phone string
}

func buildPlaces(ps []placeSpec) *buf {
	f := &buf{}
	f.textHeader("03.09.09", "2026.05.13.03", 0x40)
	f.box(0x80, naBox)
	f.u32(0x90, 2026042919)
	f.u16(0xa2, 10)
	names := placeFirst + placeEntry*len(ps)
	f.u32(placeBase+4, uint32(names-placeBase))
	at := names
	for i, p := range ps {
		e := placeFirst + placeEntry*i
		f.u32(e, p.key)
		f.u8(e+7, p.typ)
		f.u32(e+8, p.first|uint32(p.flags)<<20)
		f.u32(e+12, p.count)
		f.u32(e+16, uint32((at-placeBase)/2))
		f.u8(at, uint8(len(p.name)))
		f.u8(at+1, p.typ)
		f.bytes(at+2, []byte(p.name))
		f.u8(at+2+len(p.name), uint8(len(p.phone)))
		f.bytes(at+3+len(p.name), []byte(p.phone))
		at = (at + 3 + len(p.name) + len(p.phone) + 1) &^ 1
	}
	f.grow(at)
	return f
}

func TestPlaces(t *testing.T) {
	ps := []placeSpec{
		{1000000, 0x02, 2, 0x801, 2, "AL", `%{|l@|*"b{|m@`},
		{48000000, 0x02, 4, 0x801, 1, "TX", `*"tEk|s@s`},
		{1000200, 0x02, NoChild, 0x981, 0, "Adamsville", `*"{|d@mz|%vIl`},
		{1000300, 0x02, NoChild, 0x981, 0, "Addison", `*"{|d@|s@n`},
		{48082700, 0x02, NoChild, 0x981, 0, "Laredo", `l@|*"re|do`},
		{119014500, 0x2f, NoChild, 0x980, 0, "An\xe1huac", `a|"na|Wak`},
	}
	f := buildPlaces(ps)
	r, _ := f.reader()
	p, err := OpenPlaces(r)
	if err != nil {
		t.Fatal(err)
	}
	if p.Parts != 10 || p.Build != 2026042919 || p.Box != naBox || p.NumPlaces() != len(ps) {
		t.Fatalf("header %+v", p)
	}
	var got []Place
	if err := p.Places(func(i int, e Place) error { got = append(got, e); return nil }); err != nil {
		t.Fatal(err)
	}
	for i, s := range ps {
		e := got[i]
		n, err := p.ReadName(e.Name)
		if err != nil {
			t.Fatal(err)
		}
		want := latin1([]byte(s.name))
		if e.Key != s.key || e.Type != s.typ || e.First != s.first || e.Flags != s.flags || e.Count != s.count ||
			n.Text != want || n.Phonetic != s.phone || n.Type != s.typ {
			t.Errorf("entry %d: %+v %+v; want %+v", i, e, n, s)
		}
		// A parent's children share its state prefix: what keys mean.
		for j := e.First; e.First != NoChild && j < e.First+e.Count; j++ {
			if got[j].Key/1000000 != e.Key/1000000 {
				t.Errorf("child %d of %d has key %d", j, e.Key, got[j].Key)
			}
		}
	}
}

func TestTLTSections(t *testing.T) {
	sizes := []uint32{40, 0x1000, 6}
	f := &buf{}
	f.textHeader("01.04.00", "2026.05.13.09", 0x20)
	f.u32(0x40, 202602)
	f.u32(0x44, uint32(len(sizes)))
	end := 0x80 + 8*len(sizes)
	first, off := uint32(0x680000), uint32(0)
	for i, s := range sizes {
		f.u32(0x80+8*i, uint32(i+1)<<24|s)
		f.u32(0x84+8*i, first+off/2)
		off += s
	}
	f.grow(end + int(off))
	r, _ := f.reader()
	got, err := TLTSections(r)
	if err != nil {
		t.Fatal(err)
	}
	at := int64(end)
	for i, s := range got {
		if s.ID != uint8(i+1) || s.Size != int64(sizes[i]) || s.At != at {
			t.Errorf("section %d = %+v, want id %d at 0x%x size %d", i, s, i+1, at, sizes[i])
		}
		at += s.Size
	}
}

func TestRouteTree(t *testing.T) {
	type node struct {
		n, s, w, e           int32
		parent, first, count uint16
	}
	levels := [][]node{
		{{59, 6, -172, -108, 0xffff, 0, 2}, {27, 6, -108, -28, 0xffff, 2, 1}},
		{{45, 6, -172, -122, 0, 0xffff, 0}, {59, 45, -172, -120, 0, 0xffff, 0}, {20, 6, -108, -90, 1, 0xffff, 0}},
	}
	f := &buf{}
	f.textHeader("02.02.47", "2026.04.30.13", 0x40)
	f.u32(0x80, 2026042919)
	total := 0
	for _, l := range levels {
		total += len(l)
	}
	f.u16(0x88, uint16(len(levels)))
	f.u16(0x8a, uint16(total))
	at := hafrNodes + 4*len(levels)
	for i, l := range levels {
		f.u16(hafrNodes+4*i, uint16(0x0483-0x400*i))
		f.u16(hafrNodes+4*i+2, uint16(len(l)))
		for _, nd := range l {
			f.i32(at, nd.n*UnitsPerDegree)
			f.i32(at+4, nd.s*UnitsPerDegree)
			f.i32(at+8, nd.w*UnitsPerDegree)
			f.i32(at+12, nd.e*UnitsPerDegree)
			f.u16(at+16, nd.parent)
			f.u16(at+18, nd.first)
			f.u16(at+20, nd.count)
			at += 36
		}
	}
	f.grow(at)
	r, _ := f.reader()
	tr, err := ReadRouteTree(r)
	if err != nil {
		t.Fatal(err)
	}
	if len(tr.Nodes) != total || tr.Build != 2026042919 {
		t.Fatalf("got %d nodes, build %d", len(tr.Nodes), tr.Build)
	}
	i := 0
	for li, l := range levels {
		for _, nd := range l {
			g := tr.Nodes[i]
			want := Box{Min: Coord{nd.w * UnitsPerDegree, nd.s * UnitsPerDegree}, Max: Coord{nd.e * UnitsPerDegree, nd.n * UnitsPerDegree}}
			if g.Level != li || g.Box != want || g.Parent != nd.parent || g.First != nd.first || g.Count != nd.count {
				t.Errorf("node %d = %+v", i, g)
			}
			i++
		}
	}
	checkNesting(t, tr)
}

// checkNesting asserts what is established for .hafr: level-1 children lie inside the
// level-0 node that lists them.
func checkNesting(t *testing.T, tr *RouteTree) {
	t.Helper()
	l0 := tr.Levels[0].Count
	for i := range l0 {
		p := tr.Nodes[i]
		for j := int(p.First); j < int(p.First)+int(p.Count); j++ {
			c := tr.Nodes[l0+j].Box
			if c.Min.Lon < p.Box.Min.Lon || c.Min.Lat < p.Box.Min.Lat || c.Max.Lon > p.Box.Max.Lon || c.Max.Lat > p.Box.Max.Lat {
				t.Errorf("level-1 node %d %v outside parent %d %v", j, c, i, p.Box)
			}
		}
	}
}

func openEnv(t *testing.T, env string) *os.File {
	t.Helper()
	path := os.Getenv(env)
	if path == "" {
		t.Skip(env + " not set")
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	return f
}

// TestRealSign checks the SIGN layout claims on VIT_NA_SIGN.hafaip given by HAF_SIGN.
func TestRealSign(t *testing.T) {
	f := openEnv(t, "HAF_SIGN")
	g, err := OpenGrid(f)
	if err != nil {
		t.Fatal(err)
	}
	attrs, err := g.Attrs()
	if err != nil {
		t.Fatal(err)
	}
	sw, sh := g.H.SubcellSize()
	var n uint32
	err = g.Blocks(func(b Block) error {
		if b.Origin != g.CellOrigin(b.Cell) {
			t.Errorf("block %v origin %v != cell origin %v", b.Cell, b.Origin, g.CellOrigin(b.Cell))
		}
		recs, err := g.SignRecords(b)
		if err != nil {
			return err
		}
		for _, r := range recs {
			n++
			if r.Type != 0xc123 || r.Heading >= 360 || r.Pad != [2]uint32{} ||
				r.Pos.Lon-b.Origin.Lon >= sw || r.Pos.Lat-b.Origin.Lat >= sh {
				t.Errorf("block %v record %+v out of the established ranges", b.Cell, r)
			}
			if r.ID == 0 || int(r.ID) > len(attrs) || attrs[r.ID-1].Cell != b.Cell || attrs[r.ID-1].ID != r.ID {
				t.Errorf("record id %d in %v disagrees with the attribute table", r.ID, b.Cell)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if n != g.H.Count {
		t.Errorf("%d records, header says %d", n, g.H.Count)
	}
}

// TestRealPlaces checks the place index of the unnumbered VIT_NA.hafp given by HAF_PLACES.
func TestRealPlaces(t *testing.T) {
	f := openEnv(t, "HAF_PLACES")
	p, err := OpenPlaces(f)
	if err != nil {
		t.Fatal(err)
	}
	var all []Place
	if err := p.Places(func(_ int, e Place) error { all = append(all, e); return nil }); err != nil {
		t.Fatal(err)
	}
	children, typeDiff := 0, 0
	for i, e := range all {
		// Parents (key%1000000 == 0) come first, then all children; each run ascends.
		if i > 0 && e.Key <= all[i-1].Key && (e.Key%1000000 == 0) == (all[i-1].Key%1000000 == 0) {
			t.Errorf("entry %d key %d not above %d", i, e.Key, all[i-1].Key)
		}
		if e.First != NoChild {
			for j := e.First; j < e.First+e.Count; j++ {
				children++
				if all[j].Key/1000000 != e.Key/1000000 || all[j].Key%1000000 == 0 {
					t.Errorf("child %d of %d: key %d", j, e.Key, all[j].Key)
				}
			}
		}
		n, err := p.ReadName(e.Name)
		if err != nil {
			t.Fatal(err)
		}
		if n.Type != e.Type {
			typeDiff++
		}
		if e.Name < p.Names {
			t.Errorf("entry %d name at 0x%x inside the index", i, e.Name)
		}
	}
	parents := 0
	for _, e := range all {
		if e.First != NoChild {
			parents++
		}
	}
	t.Logf("%d entries, %d parents, %d children, name type differs from entry type in %d", len(all), parents, children, typeDiff)
	if parents+children != len(all) {
		t.Errorf("parents %d + children %d != %d entries", parents, children, len(all))
	}
}

// TestRealRoute checks the .hafr tree given by HAF_HAFR.
func TestRealRoute(t *testing.T) {
	f := openEnv(t, "HAF_HAFR")
	tr, err := ReadRouteTree(f)
	if err != nil {
		t.Fatal(err)
	}
	checkNesting(t, tr)
	for i, n := range tr.Nodes {
		if n.Box.Min.Lat > n.Box.Max.Lat || n.Box.Min.Lon > n.Box.Max.Lon {
			t.Errorf("node %d box %v inverted", i, n.Box)
		}
		if n.Level > 0 && int(n.Parent) >= tr.Levels[n.Level-1].Count {
			t.Errorf("node %d parent %d beyond level %d (%d nodes)", i, n.Parent, n.Level-1, tr.Levels[n.Level-1].Count)
		}
	}
}
