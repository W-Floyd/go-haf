package haf

import "io"

// RouteLevel is one level of the .hafr node tree, from the header at 0x94.
type RouteLevel struct {
	Tag   uint16 // 0x0c83, 0x0883, 0x0483, 0x0083: meaning unknown
	Count int
}

// RouteNode is one 36-byte .hafr node.
type RouteNode struct {
	Level  int
	Box    Box       // stored north, south, west, east
	Parent uint16    // 0xffff on level 0; else an index into the previous level (see FORMAT.md)
	First  uint16    // first child, as an index into the next level
	Count  uint16    // children
	Raw    [4]uint32 // u16 at +22, u32s at +24, +28, +32: meaning unknown
}

// RouteTree is the node tree at the start of VIT_NA.hafr.
type RouteTree struct {
	Build  uint32
	Levels []RouteLevel
	Nodes  []RouteNode
}

const hafrNodes = 0x94

// ReadRouteTree reads the .hafr header levels and nodes.
func ReadRouteTree(r io.ReaderAt) (*RouteTree, error) {
	h, err := readAt(r, 0x80, hafrNodes-0x80)
	if err != nil {
		return nil, err
	}
	t := &RouteTree{Build: le.Uint32(h)}
	nlev, total := int(le.Uint16(h[8:])), int(le.Uint16(h[10:]))
	if nlev == 0 || nlev > 16 {
		return nil, formatErr("hafr level count %d", nlev)
	}
	lv, err := readAt(r, hafrNodes, 4*nlev)
	if err != nil {
		return nil, err
	}
	sum := 0
	for i := range nlev {
		l := RouteLevel{Tag: le.Uint16(lv[4*i:]), Count: int(le.Uint16(lv[4*i+2:]))}
		t.Levels = append(t.Levels, l)
		sum += l.Count
	}
	if sum != total {
		return nil, formatErr("hafr levels sum to %d nodes, header says %d", sum, total)
	}
	at := int64(hafrNodes + 4*nlev)
	d, err := readAt(r, at, 36*total)
	if err != nil {
		return nil, err
	}
	level, left := 0, t.Levels[0].Count
	for i := range total {
		for left == 0 {
			level++
			left = t.Levels[level].Count
		}
		left--
		p := d[36*i:]
		n := RouteNode{
			Level: level,
			Box: Box{
				Min: Coord{Lon: int32(le.Uint32(p[8:])), Lat: int32(le.Uint32(p[4:]))},
				Max: Coord{Lon: int32(le.Uint32(p[12:])), Lat: int32(le.Uint32(p[0:]))},
			},
			Parent: le.Uint16(p[16:]),
			First:  le.Uint16(p[18:]),
			Count:  le.Uint16(p[20:]),
		}
		n.Raw[0] = uint32(le.Uint16(p[22:]))
		for k := range 3 {
			n.Raw[1+k] = le.Uint32(p[24+4*k:])
		}
		t.Nodes = append(t.Nodes, n)
	}
	return t, nil
}
