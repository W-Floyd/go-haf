# HKMC / ThunderBird `haf*` map files: format reference

Reverse-engineered from the EV6 North America map (`Data/Nation/NA/Map/VIT_NA.*`), releases
V015 (DATA 2025.12) and V016 (DATA 2026.04/05). No vendor documentation was used. The
nearby `.cad` file credits "ThunderBird Combined Area Data format, Designed by Choi
Taeyon"; the same vendor is assumed.

Confidence labels:

- **E** established: the check named beside it holds on every instance in the files
  examined. The `TestReal*` tests re-run most of these checks (see "Tools").
- **L** likely: holds on the samples looked at, not checked exhaustively.
- **G** guess.

All integers are little-endian. Offsets are hex. "u16 words" means a count of 2-byte units.

## Files examined

| file | release | size | notes |
|---|---|---|---|
| `VIT_NA.hafp` (unnumbered) | V016 | 1,719,347,892 | place index, names, area data |
| `VIT_NA.hafp05` | V016 | 2,077,760,564 | Montana, Ontario, northern tier |
| `VIT_NA.hafp07` | V016 | 939,862,972 | Texas to Wyoming, northern Mexico |
| `VIT_NA_SIGN.hafaip` | V015, V016 | 42.9 MB, 44.3 MB | |
| `VIT_NA.hafaip` | V016 | 763,824,984 | header and L1 only |
| `VIT_NA.hafr` | V016 | 233,023,348 | node tree only |
| `VIT_NA.haftlt` | V015, V016 | 115 MB, 117 MB | section table only |
| `VIT_NA.haftpt` | V016 | 1,687,072,466 | header only |
| `VIT_NA.hafls` | V015, V016 | 25 MB | header only |
| `VIT_NA_SYMBOL_48.hafmma` | V015, V016 | 47 MB | preamble only |

Not examined: `hafp01-04,06,08-10`, `haftpt01/02`, `hafaip01/02`, `.hafbc`, `.hafcc`,
`.hafwmd`, other `.hafmma`.

## Common conventions

### Coordinates (E)

Signed 32-bit, **1/100 arc-second** (360,000 units per degree), longitude and latitude
separately.

- Check: every one of the 10,421 SIGN blocks stores an origin equal to its grid cell's
  corner computed from the header box at this scale; all 1,279,998 SIGN points fall in
  lat 14.68..64.88, lon -159.59..-52.70 (Hawaii, Mexico, Alaska, Newfoundland), with
  54k signs within 0.25 deg of New York and none in sea boxes off the coast.
- The release box is `(-61920000, 2280000, -15840000, 33000000)` =
  lon -172..-44, lat 6.3333..91.6667 (128 x 85.33 deg). Stored as `minLon, minLat,
  maxLon, maxLat` in `.hafls` 0x48, `.hafaip` 0x94, unnumbered `.hafp` 0x80; `.hafr`
  stores boxes as `north, south, west, east`.

### Text preamble (E)

Every file except the `.hafpNN` parts and `.haftptNN` parts:

| offset | size | content |
|---|---|---|
| 0x00 | 0x20 | `FORMAT_VERSION_xx.yy.zz`, NUL-padded |
| 0x20 or 0x40 | | `DATA_VERSION_yyyy.mm.dd.nn`, NUL-padded |
| 2 x that | | binary header (0x40 or 0x80) |

`.hafls`, `.haftlt`, `.haftpt` put DATA_VERSION at 0x20; `.hafaip`, `.hafr`, `.hafp`,
`.hafmma` at 0x40. Some `.hafmma` use UTF-16 (not handled).

### Release words (E)

- **Build**: a u32 that reads as decimal `YYYYMMDDHH`. V016: 2026042919 (`27 f6 c2 78`)
  in `.hafls` 0x44, `.hafr` 0x80, `VIT_NA.hafaip` 0xac, `.haftpt` 0x7c, unnumbered `.hafp`
  0x90. V015 `.hafls`: 2025120320. `.haftpt` 0x78 holds a second one, 2026043013.
  Not in `VIT_NA_SIGN.hafaip`.
- **Map version**: u32 at 0x40 of `.haftlt` and `.haftpt`, decimal `YYYYMM`: 202602 in
  V016, 202504 in V015 `.haftlt`.

## `.hafpNN` parts: feature records

### Part header (L)

| offset | size | value | meaning |
|---|---|---|---|
| 0 | 4 | 0x00002002 | unknown (G: format/version) |
| 4 | 4 | 0x00004002 | unknown |
| 8 | | | first record |

Same 8 bytes in both parts examined. No index, no count, no trailer: records start at 8.

### Record (E unless marked)

Records are 4-byte aligned and follow each other, with undeclared payload in between in
places (below). Walking hafp07 finds 102,877 records, hafp05 313,134.

```
    8: 0b 04 01 00 ff ff ff 0b ff ff ff ff 0a 8c 03 89 01 00 d0 7a 63 06 1b 60 91 00 00 00 ...
  2dc: 10 06 01 00 b8 01 00 10 ff ff ff ff 0a 8c 03 89 d4 01 00 00 5e 00 02 00 d0 7a 63 06
       64 04 18 07 1b 60 5a 01 00 00 ...
  e5c: 12 07 01 00 fa 0d 00 12 c1 0e 00 00 09 8c 03 89 c4 0f 00 00 fe 05 c2 15 00 00 81 01
       01 00 64 04 18 07 00 00 1b 60 ad 0a 00 00 ...
```

Head (offsets relative to the record; section offsets are u16 words from the record start):

| off | size | field | notes |
|---|---|---|---|
| 0 | 1 | HL | head length in u16 words; the body block starts at 2*HL (E) |
| 1 | 1 | Kind | 4, 5, 6 or 7: selects the fields below (E); 5 vs 6 differ in something else (unknown) |
| 2 | 2 | 1 | constant (E) |
| 4 | 3 | S1 | u24 offset of section S1, `ffffff` absent |
| 7 | 1 | HL | repeated (E) |
| 8 | 4 | S2 | offset of section S2, `ffffffff` absent |
| 12 | 4 | Code | see below |
| 16 | 4 | A | Kind >= 5: offset of section A |
| 20 | 2 | ASize | Kind >= 5: size of A in words |
| 22 | 4 | A+ASize | Kind 7 only: equals the two before (E, checked on every head) |
| 26 | 2 | CSize | Kind 7 only: size of section C, which follows A |
| | 2 | n | number of place IDs |
| | 4n | place IDs | keys of the place index in the unnumbered `.hafp` (E) |
| | | pad | to 2*HL |

Observed (Kind, HL): Kind 4 with HL 11-16, Kind 5/6 with 14-21, Kind 7 with 17-29.
`n` ranges 1..7 (mostly 1-2).

Body, at 2*HL:

| block | layout | E/L |
|---|---|---|
| first | u16 tag `0x601b`, u32 length in words including this 6-byte header | E (every record) |
| second | u16 length in words including itself, u16 tag | E (length chains to S1) |
| S1 | starts where the second block ends: 47,717 of 48,627 heads with S1 in hafp07, 181,810 of 183,733 in hafp05 | L |
| S2, A, C | at their declared offsets, in that order | L |

Record extent: Kind 5/6 end at A+ASize, Kind 7 at A+ASize+CSize, rounded up to 4 (E: in
neither part does a declared end pass the next record; 93-96% of Kind 5-7 records end
exactly where the next starts). Kind 4 declares no end: S1, when present, runs to the next record.
Bytes past a declared end (Kind 4's open S1 included) are 47% of hafp07 and 39% of
hafp05; samples show u16 triangle-index lists and other dense data that no head describes.

The second block's tag varies (88 distinct in hafp07, 187 in hafp05: `13da`, `140a`,
`192a`, `1dfa`, `054a` ...). Its content is a u16 instruction-like stream (`02f0 3f4c 00e0
0210 ...`), G: drawing style or attribute codes.

Inside the first block: lists of `ffff ffff 0000` (6-byte null references), `1b 00 00 00
NN 00`, then dense data (L: geometry). Not decoded.

Inside A (Kind >= 5): a chain of sub-blocks `[u16 length in words incl.][u16 tag]`
(e.g. `0e 00 00 20`, `13 00 00 20`) whose lengths sum exactly to ASize (E on the
records traced by hand: 0x2dc, 0x740, 0xa38; L in general).

### Code word (L)

Top byte `0x89` in every record of both parts. Byte 2 grows northward: in hafp07 rows
3-6 carry Texas/Louisiana place IDs, 7-9 Colorado/Kansas, 10-11 Nebraska/South Dakota/
Wyoming; hafp05 rows 7-13 carry Montana, North Dakota, Minnesota, Ontario. The low u16
steps by +-1 between consecutive records of a chain while byte 2 alternates between two
neighbours (a feature crossing tiles), so (byte 2, low u16) behaves like a tile
(row, column). The tile size and origin are not established: the column ranges do not fit
a uniform longitude grid.

## Unnumbered `VIT_NA.hafp`: place index and names

FORMAT_VERSION 03.09.09.

| offset | size | field | conf. |
|---|---|---|---|
| 0x80 | 16 | release box | E |
| 0x90 | 4 | build | E |
| 0x94 | 4 | 0x6662918b | unknown |
| 0xa0 | 2 | 0 | |
| 0xa2 | 2 | 10 = number of `.hafpNN` parts | L (10 parts exist) |
| 0xa4 | 0x5c | `e4 04 3b a2 34 fe de 34 e8 00 ...` | unknown |
| 0x100 | | `0200 0801 8000 8001 ... f007 0102 0007` | unknown |
| 0x200 | | a record of `ffff ffff 0000` lists | unknown |
| 0x23c | 4 | `61 4f 85 25` | unknown |
| 0x240 | 4 | name area offset, relative to 0x23c | E |
| 0x24a | 20n | index entries, up to the name area | E |

Index entry (20 bytes, E unless marked):

| off | size | field |
|---|---|---|
| 0 | 4 | key |
| 4 | 3 | 0 |
| 7 | 1 | type: 0x02 US/Canadian state, province or place; 0x2f Mexican state or locality (L) |
| 8 | 4 | bits 0-19 first child index (`fffff` none); bits 20-31 flags (unknown: 0x801 states, 0x980/0x9c1/0x981... places) |
| 12 | 4 | child count |
| 16 | 4 | name offset in u16 words from 0x23c |

- V016 has 154,340 entries: 97 parents (states, provinces, Mexican states) first, then
  154,243 places; each run ascends by key. Every parent's children are the contiguous run
  `first..first+count-1`, every child carries the parent's `key / 1000000`, and parents
  plus children are exactly all entries (E).
- Keys: parent `s * 1000000` (AL = 1, AK = 2, AZ = 4, ... TX = 48, WY = 56, ON = 88,
  Mexican states 107..132), place `s * 1000000 + n * 100` (E for the sample; G that the
  step is always 100).
- Every place ID in hafp05 (6,835 distinct) and hafp07 (1,694) is a key here, and none is
  a parent (E). Example: hafp07's first records carry 48082700 = "Laredo" (TX) and
  119014500 = "Anáhuac" (Nuevo León).

Name record (E): `u8 n, u8 type, n bytes name (Latin-1), u8 m, m bytes phonetic`, padded
to an even length. The type byte equals the entry's type for 152,872 of 154,340 entries.
The phonetic string is X-SAMPA-like with `|` between syllables, `*"` before the stressed
one, `%` secondary stress (`AL` -> `%{|l@|*"b{|m@`).

The rest of the file (sampled every 16 MiB) mixes u16 coordinate pairs (polygons),
triangle-index lists and more names with phonetics (street names such as "Reiser Ave
SE"). Not decoded.

## `VIT_NA_SIGN.hafaip`: road signs on a two-level grid (E, V015 and V016)

FORMAT_VERSION 02.02.02. Binary header at 0x80:

| offset | size | field | SIGN V016 |
|---|---|---|---|
| 0x80 | 4 | 0 | |
| 0x84 | 4 | L1 table offset / 4 | 0x40 -> 0x100 |
| 0x88 | 4 | attribute table offset / 4 (`ffffffff` none) | 0x006e9168 -> 0x1ba45a0 |
| 0x8c | 4 | point count | 1,279,998 (V015: 1,237,254) |
| 0x90 | 4 | flags | 0x20200000 (unknown) |
| 0x94 | 16 | release box | |
| 0xa4 | 2+2 | L1 columns, rows | 64, 32 -> 2 x 2.6667 deg cells |
| 0xa8 | 2+2 | L2 columns, rows | 16, 16 -> 7.5' x 10' subcells |

- **L1 table** at 0x100: columns x rows u32, row-major from the south-west; value =
  L2 table offset / 4, `ffffffff` empty.
- **L2 table**: columns x rows entries of `(u32 block offset / 4, u32 block size / 2)`,
  row-major; `ffffffff` offset = empty.
- **Block**: `u32 count, i32 lon, i32 lat, u32 0`, then count records. Origin equals the
  subcell's south-west corner. Blocks are contiguous, each padded to 4 (E); their order
  follows L1-then-L2 row-major (L).
- **Record**, 22 bytes:

| off | size | field |
|---|---|---|
| 0 | 2 | 0xc123 (every record) |
| 2 | 2 | lon offset from the block origin (< 45,000 = 7.5') |
| 4 | 2 | lat offset (< 60,000 = 10') |
| 6 | 2 | heading, degrees 0..359 (L: meaning; E: range) |
| 8 | 4 | point ID, 1-based |
| 12 | 2 | 0 |
| 14 | 4 | reference (unknown; values spread widely) |
| 18 | 4 | 0 |

- **Attribute table**: count rows of `u32 ID (= row + 1), u16 L1 col, L1 row, L2 col,
  L2 row`: the cell each ID lives in. IDs are not in block order (30,367 runs), so the
  table is the ID -> cell index. It ends exactly at EOF.

Across releases the same sign gets a different ID after insertions upstream (the earlier
spike's "IDs shift by one").

## `VIT_NA.hafaip`: point grid, wider entries (L)

FORMAT_VERSION 01.07.01. Same header layout as SIGN: L1 at 0x100, no attribute table,
294,390 points, flags 0x3b040000, L1 128 x 64 (1 x 1.3333 deg), L2 32 x 64. L1 entries
are 8 bytes `(u32 table offset / 4, u32 kind 0/1/2)` (kind is set on empty cells too).
L2 offsets do not resolve as in SIGN (they start at 0 per table: relative to an
unidentified base). `OpenGrid` rejects this layout.

## `.hafr`: route node tree (E for the header and boxes)

FORMAT_VERSION 02.02.47. At 0x70 a 16-byte ascending table `00 03 06 09 0e 13 18 21 2a 3b
4f 6d 8e af d0 f1` (unknown).

| offset | size | field |
|---|---|---|
| 0x80 | 4 | build |
| 0x84 | 4 | 0x600004e4 (unknown) |
| 0x88 | 2 | levels (4) |
| 0x8a | 2 | nodes (1,430) |
| 0x8c | 4 | 8 (G: = level-0 count) |
| 0x90 | 4 | 0x648c (unknown) |
| 0x94 | 4 x levels | `(u16 tag, u16 count)`: `0c83:8 0883:71 0483:313 0083:1038`, summing to the node count |
| 0x94 + 4 x levels | 36 x nodes | nodes, level by level |

Node (36 bytes): `i32 north, south, west, east`, `u16 parent` (`ffff` on level 0),
`u16 first child`, `u16 child count` (`ffff`/0 on leaves), u16 0, u32 X, u32 0, u32 Y.

- Level 0 splits the release box into 8 boxes; the 71 level-1 nodes listed by level-0
  `first/count` all lie inside their parent (E). Parent values never exceed the previous
  level's count (E); that `parent` is that index is L.
- X grows with node order but has `ffffffff` entries; Y is not a size of the X gaps
  (ratio ~0.65). Both unknown (G: offsets and lengths of per-node route data in the rest of
  the file).

## `.haftlt`: section table (E)

FORMAT_VERSION 01.04.00, DATA_VERSION at 0x20. u32 0x40 = map version, u32 0x44 = section
count (36). From 0x80, count entries `(u32 id << 24 | size, u32 offset in words)`; ids
1..count; a section starts at `table end + 2 * (offset - first offset)`. Sections tile the
first half of the bytes after the table exactly; the second half (same length) is not
covered by this table (unknown). Sections hold nested `(offset, size)` tables and runs of
4-byte records (previous spike).

## `.haftpt` (G except the header words)

FORMAT_VERSION 02.03.02, DATA_VERSION at 0x20.

| offset | field |
|---|---|
| 0x40 | map version 202602 (E; same as `.haftlt`) |
| 0x44 | 0x80 (G: data start) |
| 0x48 | 0xad1397d4 (unknown) |
| 0x4e | u32 1,481,662 = length of the byte table at 0x80 (E) |
| 0x70 | u32 0x169c3e = 0x80 + that length (E) |
| 0x74 | 17 |
| 0x78 | 2026043013 (a build-like word) |
| 0x7c | build |

The byte table at 0x80 runs `00, 97 x 01, 00, 97 x 02, ...` at first; values 0..255.
After it: `0f 0f 07 03 1f 3f` (the same 6 bytes as the last `.hafls` level entry), then
`(u32 size, u32 offset)`-looking pairs (`c0 00 00 00 60 00 00 00`, ...). `.haftpt01`
starts without a preamble (`ae 5f c1 3b 33 00 33 00 ...`).

## `.hafls` (header only)

FORMAT_VERSION 01.00.00, DATA_VERSION at 0x20.

| offset | field | conf. |
|---|---|---|
| 0x40 | 0 | |
| 0x44 | build | E |
| 0x48 | release box | E |
| 0x58 | 643,034 | unknown |
| 0x5c | 53,328,808 | unknown |
| 0x60 | 1 | |
| 0x80 | u16s `0x08ad, 7, 4, 3, 8, 0x158` | G: 7 = level count |
| 0x8e | 7 x 14 bytes: 6 mask bytes (`00 00 00 00 01 01` .. `0f 0f 07 03 1f 3f`), u32 0x1d4c2bf2, u16 0x3e/0x42/.../0x9e, u16 0x0800..0x3800 | L: one entry per level |

## `.hafmma` (preamble only)

`VIT_NA_SYMBOL_48.hafmma`: FORMAT_VERSION 01.04.00 at 0, DATA_VERSION at 0x40; u32s at
0x70 `1, 0x15, 0x55`; from 0x104 an ascending u32 offset table (`001e71b2 004a75e7
00743f8c ...`). G: an image/symbol container indexed by that table.

## Cross-file relations

| from | to | conf. |
|---|---|---|
| `.hafpNN` record place IDs | unnumbered `.hafp` index keys | E (100% resolve) |
| unnumbered `.hafp` 0xa2 | number of `.hafpNN` parts | L |
| SIGN record ID | SIGN attribute table row | E |
| build word | same in every file of a release that has one | E (V016) |
| map version | `.haftlt` = `.haftpt` | E |
| release box | `.hafls`, `.hafaip`, `.hafp`; `.hafr` level-0 boxes share its edges | E |

Not found: an index of `.hafpNN` records by tile or offset. The unnumbered `.hafp` index
maps places to names, not to record offsets. `.haftpt` (1.7 GB, "tile pointer"?) and the
uncovered half of `.haftlt` remain the candidates.

## Open questions

1. `.hafpNN` code word: tile grid size and origin; what byte 2 / low u16 map to.
2. `.hafpNN` body: contents of the 0x601b block (geometry encoding), meaning of the
   second block's tag and stream, sections S1, S2, A, C; Kind 5 vs 6.
3. The undeclared payload after records (39-47% of a part): which record owns it, and
   what indexes it.
4. `VIT_NA.hafaip`: base of the L2 block offsets; record layout.
5. `.hafr` node X/Y; data after the node table.
6. `.haftlt` second half; `.haftpt` byte table and pairs; `.haftptNN` layout.
7. SIGN record `ref` at +14 (G: a sign-image or text ID in another file).
8. Index entry flags (bits 20-31) and the name type byte where it differs (1,468 cases).

## Tools

`go run ./cmd/hafdump [-n N] COMMAND FILE`:

| command | file | prints |
|---|---|---|
| `header` | any text-headed file | preamble and the 0x80 bytes of binary header |
| `records` | `.hafpNN` | first N records: offset, kind, head length, code, block ends, sections, declared end, next record, place IDs |
| `stats` | `.hafpNN` | record count, share of bytes inside declared extents, declared-end agreement per kind, (kind, HL) histogram, second-block tags, codes |
| `sign` | `VIT_NA_SIGN.hafaip` | grid geometry, first N points with lat,lon, heading, ID |
| `places` | unnumbered `.hafp` | header and first N index entries with names and phonetics |
| `place KEY` | unnumbered `.hafp` | one entry by key (resolve a record's place ID) |
| `tlt` | `.haftlt` | section table |
| `route` | `.hafr` | levels and first N nodes |

Tests: `go test ./...` runs table tests on synthetic fixtures built from these layouts.
With real files, the `TestReal*` tests re-check the E claims above:

```sh
HAF_PART=VIT_NA.hafp07 HAF_SIGN=VIT_NA_SIGN.hafaip HAF_PLACES=VIT_NA.hafp \
HAF_HAFR=VIT_NA.hafr go test -run Real -v .
```
