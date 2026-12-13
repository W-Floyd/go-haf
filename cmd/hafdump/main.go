// Command hafdump prints what package haf decodes from HKMC map files.
package main

import (
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"sort"

	haf "github.com/W-Floyd/go-haf"
)

const usage = `usage: hafdump [-n N] COMMAND FILE
  header  FILE      text preamble and the binary header words that follow it
  records PART      .hafpNN records: offset, kind, sections, place IDs (first N)
  stats   PART      .hafpNN walk summary: counts, coverage, declared-end agreement
  sign    FILE      VIT_NA_SIGN.hafaip: grid header, first N points with positions
  places  FILE      unnumbered VIT_NA.hafp: header and first N place entries with names
  place   FILE KEY  one place entry by key (e.g. a place ID from records)
  tlt     FILE      .haftlt section table
  route   FILE      .hafr node tree: levels and first N nodes`

func main() {
	flag.Usage = func() { fmt.Fprintln(os.Stderr, usage); os.Exit(2) }
	n := flag.Int("n", 50, "items to print")
	flag.Parse()
	if flag.NArg() < 2 {
		flag.Usage()
	}
	cmd, path := flag.Arg(0), flag.Arg(1)
	f, err := os.Open(path)
	if err != nil {
		fail(err)
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		fail(err)
	}
	switch cmd {
	case "header":
		err = header(f)
	case "records":
		err = records(f, st.Size(), *n)
	case "stats":
		err = stats(f, st.Size())
	case "sign":
		err = sign(f, *n)
	case "places":
		err = places(f, *n, -1)
	case "place":
		var key int64
		if flag.NArg() < 3 {
			flag.Usage()
		}
		if _, err = fmt.Sscan(flag.Arg(2), &key); err == nil {
			err = places(f, 0, key)
		}
	case "tlt":
		err = tlt(f)
	case "route":
		err = route(f, *n)
	default:
		flag.Usage()
	}
	if err != nil {
		fail(err)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}

var errStop = errors.New("stop")

func header(f *os.File) error {
	t, err := haf.ReadTextHeader(f)
	if err != nil {
		return err
	}
	fmt.Printf("FORMAT_VERSION %s  DATA_VERSION %s (at 0x%x)\n", t.FormatVersion, t.DataVersion, t.DataAt)
	b := make([]byte, 0x80)
	k, err := f.ReadAt(b, t.BinaryAt())
	if err != nil && err != io.EOF {
		return err
	}
	fmt.Printf("binary header from 0x%x:\n%s", t.BinaryAt(), hex.Dump(b[:k]))
	return nil
}

func records(f *os.File, size int64, n int) error {
	p, err := haf.OpenPart(f, size)
	if err != nil {
		return err
	}
	i := 0
	err = p.Records(func(r haf.Record) error {
		if i == n {
			return errStop
		}
		i++
		fmt.Printf("%10x kind %d head %2d code %08x body %x style %x/%04x", r.At, r.Kind, r.HeadLen, r.Code, r.BodyEnd, r.StyleEnd, r.StyleTag)
		if r.S1 >= 0 {
			fmt.Printf(" s1 %x", r.S1)
		}
		if r.S2 >= 0 {
			fmt.Printf(" s2 %x", r.S2)
		}
		if r.A >= 0 {
			fmt.Printf(" a %x+%d", r.A, r.ASize)
		}
		if r.CSize > 0 {
			fmt.Printf(" c +%d", r.CSize)
		}
		fmt.Printf(" end %x next %x places", r.End, r.Next)
		for _, id := range r.PlaceIDs {
			fmt.Printf(" %d", id)
		}
		fmt.Println()
		return nil
	})
	if err == errStop {
		err = nil
	}
	return err
}

func stats(f *os.File, size int64) error {
	p, err := haf.OpenPart(f, size)
	if err != nil {
		return err
	}
	var n, declared, after int64
	first := int64(-1)
	kinds := map[[2]int]int{}
	eq, beyond, before := map[uint8]int{}, map[uint8]int{}, map[uint8]int{}
	s1ok, s1n := 0, 0
	codes, tags, places := map[uint32]int{}, map[uint32]int{}, map[uint32]int{}
	err = p.Records(func(r haf.Record) error {
		if first < 0 {
			first = r.At
		}
		n++
		kinds[[2]int{int(r.Kind), r.HeadLen / 2}]++
		codes[r.Code]++
		tags[uint32(r.StyleTag)]++
		places[uint32(len(r.PlaceIDs))]++
		declared += min(r.End, r.Next) - r.At
		switch {
		case r.End == r.Next:
			eq[r.Kind]++
		case r.End < r.Next:
			beyond[r.Kind]++
			after += r.Next - r.End
		default:
			before[r.Kind]++
		}
		if r.S1 >= 0 {
			s1n++
			if r.S1 == r.StyleEnd {
				s1ok++
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	fmt.Printf("size %d records %d first at 0x%x\n", size, n, first)
	fmt.Printf("bytes inside declared extents %d (%.1f%%), after a declared end %d\n",
		declared, 100*float64(declared)/float64(size-first), after)
	fmt.Printf("S1 present %d, at the end of the second block %d\n", s1n, s1ok)
	fmt.Println("kind: next record at declared end / beyond it / before it")
	for _, k := range []uint8{4, 5, 6, 7} {
		fmt.Printf("  %d: %d / %d / %d\n", k, eq[k], beyond[k], before[k])
	}
	var ks [][2]int
	for k := range kinds {
		ks = append(ks, k)
	}
	sort.Slice(ks, func(i, j int) bool { return ks[i][0]*1000+ks[i][1] < ks[j][0]*1000+ks[j][1] })
	fmt.Print("(kind, head words): count")
	for _, k := range ks {
		fmt.Printf(" (%d,%d):%d", k[0], k[1], kinds[k])
	}
	fmt.Printf("\nplace IDs per record:%s\nsecond-block tags %d:%s\ncodes %d:%s\n",
		top(places, 10, "%d"), len(tags), top(tags, 10, "%04x"), len(codes), top(codes, 10, "%08x"))
	return nil
}

func top(m map[uint32]int, k int, kf string) string {
	type kv struct {
		k uint32
		v int
	}
	var s []kv
	for a, b := range m {
		s = append(s, kv{a, b})
	}
	sort.Slice(s, func(i, j int) bool { return s[i].v > s[j].v || s[i].v == s[j].v && s[i].k < s[j].k })
	out := ""
	for i, e := range s {
		if i == k {
			break
		}
		out += fmt.Sprintf(" "+kf+":%d", e.k, e.v)
	}
	return out
}

func sign(f *os.File, n int) error {
	g, err := haf.OpenGrid(f)
	if err != nil {
		return err
	}
	h := g.H
	cw, chh := h.CellSize()
	sw, sh := h.SubcellSize()
	fmt.Printf("box %v\ngrid at 0x%x: %dx%d cells of %.4fx%.4f deg, each %dx%d subcells of %.4fx%.4f deg\nattrs at 0x%x, %d points, flags %08x\n",
		h.Box, h.GridAt, h.L1Cols, h.L1Rows, float64(cw)/haf.UnitsPerDegree, float64(chh)/haf.UnitsPerDegree,
		h.L2Cols, h.L2Rows, float64(sw)/haf.UnitsPerDegree, float64(sh)/haf.UnitsPerDegree, h.AttrAt, h.Count, h.Flags)
	i := 0
	err = g.Blocks(func(b haf.Block) error {
		recs, err := g.SignRecords(b)
		if err != nil {
			return err
		}
		for _, r := range recs {
			if i == n {
				return errStop
			}
			i++
			fmt.Printf("cell %v block 0x%x  id %7d  %v  heading %3d  type %04x ref %08x\n", b.Cell, b.At, r.ID, r.Pos, r.Heading, r.Type, r.Ref)
		}
		return nil
	})
	if err == errStop {
		err = nil
	}
	return err
}

func places(f *os.File, n int, key int64) error {
	p, err := haf.OpenPlaces(f)
	if err != nil {
		return err
	}
	if key < 0 {
		fmt.Printf("FORMAT_VERSION %s DATA_VERSION %s\nbox %v build %08x parts %d\nindex 0x%x: %d entries; names from 0x%x\n",
			p.Text.FormatVersion, p.Text.DataVersion, p.Box, p.Build, p.Parts, p.Index, p.NumPlaces(), p.Names)
	}
	i := 0
	err = p.Places(func(idx int, e haf.Place) error {
		if key >= 0 && int64(e.Key) != key {
			return nil
		}
		if key < 0 && i == n {
			return errStop
		}
		i++
		nm, err := p.ReadName(e.Name)
		if err != nil {
			return err
		}
		fmt.Printf("%6d key %10d type %02x first %7d count %5d flags %03x  %q  /%s/\n", idx, e.Key, e.Type, e.First, e.Count, e.Flags, nm.Text, nm.Phonetic)
		if key >= 0 {
			return errStop
		}
		return nil
	})
	if err == errStop {
		err = nil
	}
	return err
}

func tlt(f *os.File) error {
	s, err := haf.TLTSections(f)
	if err != nil {
		return err
	}
	var total int64
	for _, e := range s {
		fmt.Printf("id %3d at 0x%08x size %d\n", e.ID, e.At, e.Size)
		total += e.Size
	}
	fmt.Printf("%d sections, %d bytes\n", len(s), total)
	return nil
}

func route(f *os.File, n int) error {
	t, err := haf.ReadRouteTree(f)
	if err != nil {
		return err
	}
	fmt.Printf("build %d levels", t.Build)
	for _, l := range t.Levels {
		fmt.Printf(" %04x:%d", l.Tag, l.Count)
	}
	fmt.Println()
	for i, nd := range t.Nodes {
		if i == n {
			break
		}
		fmt.Printf("%5d level %d %v parent %5d first %5d count %3d raw %x\n", i, nd.Level, nd.Box, int16(nd.Parent), nd.First, nd.Count, nd.Raw)
	}
	return nil
}
