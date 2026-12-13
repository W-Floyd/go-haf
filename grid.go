package haf

import (
	"io"
)

// GridHeader is the binary header of the grid-indexed point files (.hafaip family),
// at 0x80.
type GridHeader struct {
	GridAt   int64  // L1 table offset (u32 at 0x84, in 4-byte units)
	AttrAt   int64  // attribute table offset (u32 at 0x88, 4-byte units); -1 if absent
	Count    uint32 // number of point records (u32 at 0x8c)
	Flags    uint32 // u32 at 0x90; 0x20200000 in SIGN, 0x3b040000 in VIT_NA.hafaip; meaning unknown
	Box      Box    // 0x94
	L1Cols   int    // u16 at 0xa4
	L1Rows   int    // u16 at 0xa6
	L2Cols   int    // u16 at 0xa8
	L2Rows   int    // u16 at 0xaa
	Reserved uint32 // u32 at 0x80; 0 in every file seen
}

// CellSize is the size of one L1 cell in coordinate units.
func (h GridHeader) CellSize() (lon, lat int32) {
	return (h.Box.Max.Lon - h.Box.Min.Lon) / int32(h.L1Cols), (h.Box.Max.Lat - h.Box.Min.Lat) / int32(h.L1Rows)
}

// SubcellSize is the size of one L2 cell in coordinate units.
func (h GridHeader) SubcellSize() (lon, lat int32) {
	w, ht := h.CellSize()
	return w / int32(h.L2Cols), ht / int32(h.L2Rows)
}

// ReadGridHeader decodes the header at 0x80 of a grid point file.
func ReadGridHeader(r io.ReaderAt) (GridHeader, error) {
	b, err := readAt(r, 0x80, 0x2c)
	if err != nil {
		return GridHeader{}, err
	}
	h := GridHeader{
		Reserved: le.Uint32(b[0:]),
		GridAt:   4 * int64(le.Uint32(b[4:])),
		AttrAt:   -1,
		Count:    le.Uint32(b[0xc:]),
		Flags:    le.Uint32(b[0x10:]),
		Box:      parseBox(b[0x14:]),
		L1Cols:   int(le.Uint16(b[0x24:])),
		L1Rows:   int(le.Uint16(b[0x26:])),
		L2Cols:   int(le.Uint16(b[0x28:])),
		L2Rows:   int(le.Uint16(b[0x2a:])),
	}
	if v := le.Uint32(b[8:]); v != Absent {
		h.AttrAt = 4 * int64(v)
	}
	if h.L1Cols == 0 || h.L1Rows == 0 || h.L2Cols == 0 || h.L2Rows == 0 {
		return GridHeader{}, formatErr("grid dimensions %dx%d/%dx%d", h.L1Cols, h.L1Rows, h.L2Cols, h.L2Rows)
	}
	return h, nil
}

// Cell addresses one L2 cell.
type Cell struct{ Col, Row, SubCol, SubRow int }

// Block is the run of point records in one L2 cell.
type Block struct {
	Cell   Cell
	At     int64 // block header offset
	Size   int64 // bytes, header included
	Count  uint32
	Origin Coord // south-west corner of the cell, as stored
}

// SignRecord is one 22-byte point record of VIT_NA_SIGN.hafaip.
type SignRecord struct {
	Type    uint16 // 0xc123 in every record seen
	Pos     Coord  // absolute: block origin plus the stored u16 offsets
	Heading uint16 // 0..359
	ID      uint32 // 1-based; indexes the attribute table
	Ref     uint32 // u32 at +14; meaning unknown
	Pad     [2]uint32
}

// SignRecordSize is the size of a SIGN point record.
const SignRecordSize = 22

// Grid reads a grid point file whose L1 table holds 4-byte entries (VIT_NA_SIGN.hafaip).
// VIT_NA.hafaip uses 8-byte L1 entries and relative block offsets that are not decoded;
// OpenGrid rejects it.
type Grid struct {
	r io.ReaderAt
	H GridHeader
}

// OpenGrid reads the header and checks the L1 layout.
func OpenGrid(r io.ReaderAt) (*Grid, error) {
	h, err := ReadGridHeader(r)
	if err != nil {
		return nil, err
	}
	g := &Grid{r: r, H: h}
	l1 := 4 * int64(h.L1Cols*h.L1Rows)
	first, err := g.firstL2()
	if err != nil {
		return nil, err
	}
	if first >= 0 && first != h.GridAt+l1 {
		return nil, formatErr("first L2 table at 0x%x, not after a 4-byte L1 table (0x%x): unsupported grid layout", first, h.GridAt+l1)
	}
	return g, nil
}

func (g *Grid) firstL2() (int64, error) {
	n := g.H.L1Cols * g.H.L1Rows
	b, err := readAt(g.r, g.H.GridAt, 4*n)
	if err != nil {
		return 0, err
	}
	for i := range n {
		if v := le.Uint32(b[4*i:]); v != Absent {
			return 4 * int64(v), nil
		}
	}
	return -1, nil
}

// Blocks calls fn for every non-empty L2 cell, in L1 row-major then L2 row-major order.
func (g *Grid) Blocks(fn func(Block) error) error {
	h := g.H
	n := h.L1Cols * h.L1Rows
	l1, err := readAt(g.r, h.GridAt, 4*n)
	if err != nil {
		return err
	}
	m := h.L2Cols * h.L2Rows
	for i := range n {
		v := le.Uint32(l1[4*i:])
		if v == Absent {
			continue
		}
		l2, err := readAt(g.r, 4*int64(v), 8*m)
		if err != nil {
			return err
		}
		for j := range m {
			off := le.Uint32(l2[8*j:])
			if off == Absent {
				continue
			}
			blk := Block{
				Cell: Cell{Col: i % h.L1Cols, Row: i / h.L1Cols, SubCol: j % h.L2Cols, SubRow: j / h.L2Cols},
				At:   4 * int64(off),
				Size: 2 * int64(le.Uint32(l2[8*j+4:])),
			}
			hb, err := readAt(g.r, blk.At, 16)
			if err != nil {
				return err
			}
			blk.Count = le.Uint32(hb)
			blk.Origin = Coord{int32(le.Uint32(hb[4:])), int32(le.Uint32(hb[8:]))}
			if err := fn(blk); err != nil {
				return err
			}
		}
	}
	return nil
}

// CellOrigin is the south-west corner of a cell computed from the header; Block.Origin
// matches it in every SIGN block.
func (g *Grid) CellOrigin(c Cell) Coord {
	w, ht := g.H.SubcellSize()
	return Coord{
		Lon: g.H.Box.Min.Lon + int32(c.Col*g.H.L2Cols+c.SubCol)*w,
		Lat: g.H.Box.Min.Lat + int32(c.Row*g.H.L2Rows+c.SubRow)*ht,
	}
}

// SignRecords decodes the records of one block of VIT_NA_SIGN.hafaip.
func (g *Grid) SignRecords(b Block) ([]SignRecord, error) {
	if want := 16 + SignRecordSize*int64(b.Count); b.Size < want || b.Size > want+2 {
		return nil, formatErr("block at 0x%x: size %d for %d records of %d bytes", b.At, b.Size, b.Count, SignRecordSize)
	}
	d, err := readAt(g.r, b.At+16, SignRecordSize*int(b.Count))
	if err != nil {
		return nil, err
	}
	out := make([]SignRecord, b.Count)
	for i := range out {
		p := d[SignRecordSize*i:]
		out[i] = SignRecord{
			Type:    le.Uint16(p),
			Pos:     Coord{b.Origin.Lon + int32(le.Uint16(p[2:])), b.Origin.Lat + int32(le.Uint16(p[4:]))},
			Heading: le.Uint16(p[6:]),
			ID:      le.Uint32(p[8:]),
			Ref:     le.Uint32(p[14:]),
			Pad:     [2]uint32{uint32(le.Uint16(p[12:])), le.Uint32(p[18:])},
		}
	}
	return out, nil
}

// Attr is one 12-byte attribute-table row: the cell a point ID lives in.
type Attr struct {
	ID   uint32
	Cell Cell
}

// Attrs reads the attribute table (H.Count rows); nil if the file has none.
func (g *Grid) Attrs() ([]Attr, error) {
	if g.H.AttrAt < 0 {
		return nil, nil
	}
	d, err := readAt(g.r, g.H.AttrAt, 12*int(g.H.Count))
	if err != nil {
		return nil, err
	}
	out := make([]Attr, g.H.Count)
	for i := range out {
		p := d[12*i:]
		out[i] = Attr{
			ID: le.Uint32(p),
			// Stored column-first: L1 col, L1 row, L2 col, L2 row.
			Cell: Cell{Col: int(le.Uint16(p[4:])), Row: int(le.Uint16(p[6:])), SubCol: int(le.Uint16(p[8:])), SubRow: int(le.Uint16(p[10:]))},
		}
	}
	return out, nil
}
