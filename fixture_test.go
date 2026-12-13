package haf

import (
	"bytes"
	"encoding/binary"
)

// buf builds synthetic files from the layouts in FORMAT.md; offsets are absolute.
type buf struct{ b []byte }

func (f *buf) grow(n int) {
	if len(f.b) < n {
		f.b = append(f.b, make([]byte, n-len(f.b))...)
	}
}

func (f *buf) bytes(off int, p []byte) { f.grow(off + len(p)); copy(f.b[off:], p) }
func (f *buf) u8(off int, v uint8)     { f.grow(off + 1); f.b[off] = v }
func (f *buf) u16(off int, v uint16)   { f.grow(off + 2); binary.LittleEndian.PutUint16(f.b[off:], v) }
func (f *buf) u32(off int, v uint32)   { f.grow(off + 4); binary.LittleEndian.PutUint32(f.b[off:], v) }
func (f *buf) i32(off int, v int32)    { f.u32(off, uint32(v)) }
func (f *buf) fill(off, n int, v byte) { f.bytes(off, bytes.Repeat([]byte{v}, n)) }

func (f *buf) reader() (*bytes.Reader, int64) { return bytes.NewReader(f.b), int64(len(f.b)) }

// textHeader writes FORMAT_VERSION at 0 and DATA_VERSION at dataAt.
func (f *buf) textHeader(format, data string, dataAt int) {
	f.grow(max(0x80, 2*dataAt)) // ReadTextHeader reads 0x80 bytes, as every real file has
	f.bytes(0, []byte(formatTag+format))
	f.bytes(dataAt, []byte(dataTag+data))
}

// The North America box every file of the release carries.
var naBox = Box{Min: Coord{-61920000, 2280000}, Max: Coord{-15840000, 33000000}}

func (f *buf) box(off int, b Box) {
	f.i32(off, b.Min.Lon)
	f.i32(off+4, b.Min.Lat)
	f.i32(off+8, b.Max.Lon)
	f.i32(off+12, b.Max.Lat)
}
