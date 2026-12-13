package haf

import "fmt"

// UnitsPerDegree is the coordinate scale: 1/100 arc-second.
const UnitsPerDegree = 360000

// Coord is a longitude/latitude pair in 1/100 arc-second units.
type Coord struct{ Lon, Lat int32 }

// Degrees returns the coordinate in decimal degrees.
func (c Coord) Degrees() (lon, lat float64) {
	return float64(c.Lon) / UnitsPerDegree, float64(c.Lat) / UnitsPerDegree
}

func (c Coord) String() string {
	lon, lat := c.Degrees()
	return fmt.Sprintf("%.6f,%.6f", lat, lon)
}

// Box is a bounding box in 1/100 arc-second units.
type Box struct{ Min, Max Coord }

func (b Box) String() string { return fmt.Sprintf("[%v .. %v]", b.Min, b.Max) }

// parseBox reads the 16-byte (minLon, minLat, maxLon, maxLat) form shared by .hafls,
// .hafaip and the unnumbered .hafp.
func parseBox(b []byte) Box {
	return Box{
		Min: Coord{int32(le.Uint32(b[0:])), int32(le.Uint32(b[4:]))},
		Max: Coord{int32(le.Uint32(b[8:])), int32(le.Uint32(b[12:]))},
	}
}
