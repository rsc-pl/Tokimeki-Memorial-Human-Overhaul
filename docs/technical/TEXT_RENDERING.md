# Text rendering

The resident renderer accepts prepared text records from scene code. It resolves character codes, prepares glyph textures and produces drawing packets. The English patch adapts these routines to draw narrow Latin letter pairs using the native glyph representation.

## From character codes to glyphs

The original font uses 12 by 12 pixel bitmaps with one bit per pixel. Each glyph occupies 18 bytes. The native glyph storage begins at `0x800B6D50`. A character code is resolved to a glyph index, which the drawing routine uses to obtain the bitmap.

The pair-font hook introduced by the original English patch intercepts the character lookup at `0x8004F2CC`. The Go implementation assembles that hook and produces the narrow-letter table at build time. The table stores 96 ASCII positions, beginning with ASCII 32, at eight bytes per entry. Each entry holds twelve five-bit rows in two little-endian words, six rows per word. Unsupported entries are empty; the text encoder checks the supported character set before emitting a pair.

For an English pair, the hook combines the corresponding rows into twelve-bit rows. It writes each pair of rows as three bytes, most significant bits first, and passes the index of the resulting scratch glyph to the original routine at `0x8004F364`. The scratch address is aligned relative to the native font base, rather than simply rounded to a word boundary. Normal Japanese character codes return to the native lookup at `0x8004F2D8`.

| Part of the resident executable | Virtual address | Reserved size |
| --- | --- | ---: |
| Pair-font entry hook | `0x8004F2CC` | 8 bytes |
| Hook body and scratch space | `0x8004443C` | 708 bytes |
| Narrow-letter table region | `0x8004B778` | 948 bytes |
| Scratch glyph | `0x8004451C` | 18 bytes |

The narrow-letter table itself takes 768 bytes. The larger reserved region is checked against the original executable before it is used. See [Text encoding](TEXT_ENCODING.md) for the corresponding on-disc character representation.

## Queue and screen position

Text preparation supplies records to the resident drawing code. The queue retains the information needed to display each line, including its position and visibility. The renderer works with encoded glyph cells, not individual English letters. Two narrow letters inside a pair cell are drawn together. Consequently, a character count alone cannot describe the position of a following sprite.

The native renderer uses different cell advances, including 14 and 16 screen units. The width of the bitmap is independent of the advance: a twelve-pixel glyph can be followed by extra space before the next glyph. A speaker label and the body of the dialogue are also positioned separately. Changing the encoded length of a label without accounting for the body position can change the gap between the two.

See [Dialogue selection and presentation](DIALOGUE_SYSTEM.md) for the nameplate geometry and the correction to horizontal clearance when a line scrolls upward.

## Drawing commands and colour

The native text drawing block at `0x8004EE10` uses textured sprites. A foreground sprite carries the position and texture coordinates for the selected glyph. The original shadow is a second sprite using the same glyph, black colour modulation and a one-pixel displacement in both axes. The colour lookup table (CLUT) selects the palette used by the texture. Colour modulation and the CLUT are separate parts of the drawing operation.

The ending scene uses different CLUT identifiers for protagonist and heroine dialogue. The mode-to-palette mapping and visibility routine are described in [Ending subtitles](ENDING_SUBTITLES.md).

Sprite coordinates are signed 16-bit values in the packet. Offsets in the public subtitle settings are expressed in native screen pixels. They are added separately to X and Y, so a negative horizontal displacement does not affect the vertical position. Scaling the game image in an emulator scales the visible size of these offsets as well.

## Ordering and packet storage

The renderer links packets into an ordering table. The insertion routine at `0x8009EED0` prepends an entry. When several copies of a glyph are inserted after the foreground, the copies are drawn behind it. The resulting appearance depends on the draw order as well as the positions of the individual copies.

The normal frame setup partitions packet storage into two areas of `0x10C00` bytes. A sprite packet occupies 16 bytes, but a call to the native allocator at `0x800490F0` with a request of 16 advances the physical packet pointer by 64 bytes. The allocation counter is expressed in four-byte units. Extra drawing commands must account for the allocator's actual behaviour rather than simply multiplying the number of sprites by sixteen.

The subtitle outline uses up to four black copies per foreground glyph, including the original shadow slot. The modified block checks the active scene, text style, frame mode and remaining packet reserve. If there is insufficient reserve, the renderer draws only the first configured shadow. It does not allocate another font texture or enlarge the resident code region. The ordinary text path and the protagonist's ending text keep the native appearance. See [Ending subtitles](ENDING_SUBTITLES.md) for the configuration and the exact scope of this change.

## Implementation references

- [`internal/graphics/renderer.go`](../../internal/graphics/renderer.go): hook installation, table placement and original-code checks.
- [`internal/graphics/renderer_source.go`](../../internal/graphics/renderer_source.go): pair-glyph assembly and native lookup continuation.
- [`internal/graphics/glyph.go`](../../internal/graphics/glyph.go): packed bitmap generation and the narrow-letter table.
- [`internal/n20arch/prologue_scroll.go`](../../internal/n20arch/prologue_scroll.go): continuation positioning in the opening scene.
- [`internal/n20arch/ending_subtitles.go`](../../internal/n20arch/ending_subtitles.go): scene-specific shadow rendering and packet reserve checks.
