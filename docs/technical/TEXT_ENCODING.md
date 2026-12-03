# Text encoding and storage

The original game stores Japanese text using Shift-JIS and treats a printable glyph as a full-width cell. An English line using the same full-width alphabet would consume considerably more space than necessary. The pair-font mechanism inherited from gothamor's patch fits two narrow Latin letters into one of the original glyph cells. The Go toolchain assembles the renderer hook and generates the narrow font from the public glyph definitions.

## English pair encoding

A contiguous run of supported ASCII characters is encoded two characters at a time. Each byte has its high bit set. An odd-length run is padded with one space before encoding. A pair consisting of two spaces is stored as the native blank glyph `81 40` instead.

The following examples use invented text to illustrate the encoding. The hexadecimal bytes exclude the terminating zero unless shown explicitly.

| Input | Encoded bytes | Glyph cells |
| --- | --- | ---: |
| `AB` | `C1 C2` | 1 |
| `ABC` | `C1 C2 C3 A0` | 2 |
| `A B` | `C1 A0 C2 A0` | 2 |
| Two spaces | `81 40` | 1 |
| `AB` followed by a line break and `CD` | `C1 C2 20 C3 C4` | 2 (one on each line) |

The padding belongs to the encoded run. A marker, a line break or a change between ASCII and Japanese text ends the run; padding is calculated separately for the next run. Thus the byte length cannot always be calculated by rounding the total number of English letters to an even value.

The supported ASCII set includes upper- and lowercase letters, digits, spaces and a defined subset of punctuation. Unsupported characters are rejected rather than substituted with an unrelated glyph. Japanese text that remains in a mixed string is encoded with the original Shift-JIS mapping and must meet the encoder's full-width requirements.

### Rendering pairs

Each narrow letter is five pixels wide and has twelve rows. The renderer combines the two letters with a two-pixel gap, producing a 12 by 12 pixel, one-bit bitmap. The bitmap occupies 18 bytes, matching the native glyph representation. It is generated in a scratch glyph slot and passed to the game's existing glyph-rendering routine.

```text
       12-pixel glyph cell
+----------------------------+
| left 5 | gap 2 | right 5  |
+----------------------------+
```

The hook at `0x8004F2CC` distinguishes the pair representation from the ordinary glyph path. Non-pair character codes resume the original range lookup. The generated pair glyph is rendered through the native routine at `0x8004F364`. This allows English text to use the original layout machinery without doubling the number of glyph cells for every Latin letter.

The font table and renderer assembly are built from `internal/graphics/glyphs.json` and the Go renderer source. The toolchain checks the original code and reserved regions before installation, including the space needed by the scratch glyph.

## Full-width strings

Some game strings use the original full-width glyphs rather than the pair font. The `fullwidth` encoding mode converts ASCII letters and digits to their full-width counterparts and uses the game's supported punctuation forms. A full-width character occupies two bytes. It is useful for data consumed by routines that expect the original character representation.

The consumer of a string determines whether pair or full-width encoding is appropriate. The fixed-slot string planner checks the resulting encoded length, including a terminating zero, before replacing the original data.

## Script controls

Dialogue records in the translation JSON use a textual representation of the native controls. The encoder converts these tokens back to single-byte controls when building the game. A newline in a JSON string is represented by `\n` and encodes to `0x20`; it is not an ordinary printable space. The native choice separator `{q}` encodes to `0x71`. `{n}` is used as a skip control in the script format. Other controls include dynamic data expansions such as `{P}`, `{p}`, `{F}` and `{G}`.

A leading speaker label has a separate prefix and field. The general encoder recognizes the following forms:

| Source notation | Label field length in bytes |
| --- | ---: |
| `{>label}` | 4 |
| `{<label}` | 4 |
| `{-label}` | 6 |
| `{+label}` | 2 |

The long-name composer has additional handling for authenticated name records; the table above describes the base script encoding, rather than a universal limit for every rendered speaker label.

For nonempty replacement dialogue, the base planner compares the original and English structures, including line breaks, choices, control counts and speaker-prefix type. An empty replacement leaves the original record alone. A closing thought bracket is checked separately. It also checks the configured width of each line or choice, accounting for dynamic tokens using a conservative width table. `MaxCells` is 28 by default in the base planner. In that implementation the reported width accumulates encoded bytes and token allowances, so it must not be interpreted as 28 rendered 12-pixel glyphs. Actual placement also depends on the consuming renderer.

## Fixed slots and relocatable dialogue

Text occurs in two principal forms:

- Fixed strings, referenced directly by code or otherwise constrained to a known slot.
- Dialogue blocks, in which pointers can refer to strings within the bank's reserved text storage.

A fixed string entry specifies the game file, offset, exact original text, replacement text, encoding and optionally the slot size. The planner verifies the original bytes and NUL terminator, checks any declared padding, encodes the replacement and writes within the accepted capacity. Without an explicit slot size, only zero padding up to the next four-byte boundary is included. The file does not grow.

The dialogue planner uses the pristine bank to locate aligned little-endian pointers to the original string starts. It also checks for nearby MIPS instruction pairs constructing direct addresses (`LUI` with `ADDIU`, `ORI` or a supported load). A string with no matching pointer or with a detected direct code reference is pinned to its original location. The planner rejects pointer values pointing inside the reclaimed text space rather than at an identified string start.

For relocatable strings, the planner reuses the authenticated original storage spans. It tries first-fit packing in order of original file offset, with a descending-size best-fit alternative when necessary. With `share_identical` enabled, identical encoded movable strings can share one copy. Pinned strings keep their original addresses. Pointer values are updated to the selected locations after successful placement.

The planner uses a scratch copy of the file and commits its result only after all checks succeed. An oversized pinned string, invalid structure or insufficient contiguous space is reported as an error rather than truncated. The original record boundaries and native controls remain intact during ordinary composition.

## Implementation references

- [`internal/script/codec.go`](../../internal/script/codec.go): pair encoding, controls, labels and structural comparison.
- [`internal/script/sjis.go`](../../internal/script/sjis.go): embedded Shift-JIS mapping tables and full-width encoding.
- [`internal/script/inplace.go`](../../internal/script/inplace.go): fixed-size text and byte replacements.
- [`internal/script/planner.go`](../../internal/script/planner.go) and [`pointers.go`](../../internal/script/pointers.go): dialogue packing and pointer discovery.
- [`internal/graphics/renderer.go`](../../internal/graphics/renderer.go) and [`glyph.go`](../../internal/graphics/glyph.go): renderer installation and bitmap generation.
