# go-haf

Go reader for the HKMC / ThunderBird navigation map files (`.hafp`, `.hafaip`, `.hafr`,
`.haftlt`, `.haftpt`, `.hafls`, `.hafmma`), reverse-engineered from the EV6 North America
map. [FORMAT.md](FORMAT.md) is the format reference: layouts, what each claim rests on, and
what is still unknown.

## What it reads

| API | file | trust |
|---|---|---|
| `ReadTextHeader` | any text-headed file | established |
| `OpenPart`, `Part.Records` | `.hafpNN` parts | record heads, section offsets and place IDs established; block contents opaque; about half of a part's bytes sit outside declared record extents |
| `OpenPlaces`, `Places`, `ReadName` | unnumbered `VIT_NA.hafp` | place index, parent/child structure and names established; the rest of the file not decoded |
| `OpenGrid`, `Blocks`, `SignRecords`, `Attrs` | `VIT_NA_SIGN.hafaip` | fully decoded except one u32 per record; `VIT_NA.hafaip` is rejected (different grid layout) |
| `ReadRouteTree` | `.hafr` | header, levels and node boxes established; node payload fields raw |
| `TLTSections` | `.haftlt` | section table of the first half only |

Coordinates are 1/100 arc-second (`UnitsPerDegree` = 360000). Everything is read through
`io.ReaderAt`, so multi-GB parts are never loaded whole.

`cmd/hafdump` prints what the library decodes; see FORMAT.md, "Tools".

## Tests

`go test ./...` uses synthetic fixtures built in the tests. Real map files are not in the
repository; the `TestReal*` tests take paths from `HAF_PART`, `HAF_SIGN`, `HAF_PLACES` and
`HAF_HAFR` and skip without them.
