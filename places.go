package haf

import (
	"io"
)

// PlaceFile is the unnumbered VIT_NA.hafp: a text-headed file holding the place index
// (states, provinces, cities) that .hafpNN records reference by place ID, the place
// names, and further area and name data not decoded here.
type PlaceFile struct {
	r      io.ReaderAt
	Text   TextHeader
	Box    Box    // 0x80
	Build  uint32 // 0x90; the same word sits in every file of one release (see FORMAT.md)
	Parts  int    // u16 at 0xa2: number of .hafpNN parts (10)
	Index  int64  // first 20-byte index entry
	Names  int64  // name records start; the index ends here
	Header []byte // 0x80..0x100 raw, for the words not decoded
}

const (
	placeBase  = 0x23c // index offsets (u32 at 0x240, entry Name) are relative to this
	placeFirst = 0x24a
	placeEntry = 20
)

// OpenPlaces reads the header of the unnumbered .hafp.
func OpenPlaces(r io.ReaderAt) (*PlaceFile, error) {
	t, err := ReadTextHeader(r)
	if err != nil {
		return nil, err
	}
	b, err := readAt(r, 0x80, placeFirst-0x80)
	if err != nil {
		return nil, err
	}
	p := &PlaceFile{
		r:      r,
		Text:   t,
		Box:    parseBox(b[0:]),
		Build:  le.Uint32(b[0x10:]),
		Parts:  int(le.Uint16(b[0x22:])),
		Index:  placeFirst,
		Names:  placeBase + int64(le.Uint32(b[placeBase+4-0x80:])),
		Header: b[:0x80],
	}
	if (p.Names-p.Index)%placeEntry != 0 || p.Names <= p.Index {
		return nil, formatErr("place index 0x%x..0x%x is not whole %d-byte entries", p.Index, p.Names, placeEntry)
	}
	return p, nil
}

// Place is one index entry. Keys: a state or province is s*1000000, its places
// s*1000000 + n*100.
type Place struct {
	Type  uint8  // 0x02 state/province or US/CA city; 0x2f Mexican locality (see FORMAT.md)
	First uint32 // index of the first child entry; NoChild if none
	Flags uint16 // top 12 bits of the word holding First; meaning unknown
	Count uint32 // number of child entries
	Name  int64  // absolute offset of the name record
	Key   uint32
}

// NoChild is Place.First for an entry without children.
const NoChild = 1<<20 - 1

// NumPlaces is the number of index entries.
func (p *PlaceFile) NumPlaces() int { return int((p.Names - p.Index) / placeEntry) }

// Places calls fn with each index entry in file order (ascending key).
func (p *PlaceFile) Places(fn func(int, Place) error) error {
	const chunk = 1 << 16
	n := p.NumPlaces()
	for i := 0; i < n; i += chunk {
		k := min(chunk, n-i)
		d, err := readAt(p.r, p.Index+int64(i)*placeEntry, k*placeEntry)
		if err != nil {
			return err
		}
		for j := range k {
			e := d[j*placeEntry:]
			pl := Place{
				Key:   le.Uint32(e[0:]),
				Type:  e[7],
				First: le.Uint32(e[8:]) & NoChild,
				Flags: uint16(le.Uint32(e[8:]) >> 20),
				Count: le.Uint32(e[12:]),
				Name:  placeBase + 2*int64(le.Uint32(e[16:])),
			}
			if err := fn(i+j, pl); err != nil {
				return err
			}
		}
	}
	return nil
}

// Name is a decoded name record.
type Name struct {
	Type     uint8  // usually equals the entry's Type
	Text     string // Latin-1 decoded
	Phonetic string // X-SAMPA-like pronunciation, '|' between syllables
	Size     int    // bytes, padding to 2 included
}

// ReadName decodes the name record at off.
func (p *PlaceFile) ReadName(off int64) (Name, error) {
	b, err := readAt(p.r, off, 2)
	if err != nil {
		return Name{}, err
	}
	n := int(b[0])
	b, err = readAt(p.r, off, n+3)
	if err != nil {
		return Name{}, err
	}
	m := int(b[n+2])
	ph, err := readAt(p.r, off+int64(n)+3, m)
	if err != nil {
		return Name{}, err
	}
	return Name{Type: b[1], Text: latin1(b[2 : 2+n]), Phonetic: string(ph), Size: (n + m + 3 + 1) &^ 1}, nil
}

func latin1(b []byte) string {
	r := make([]rune, len(b))
	for i, c := range b {
		r[i] = rune(c)
	}
	return string(r)
}
