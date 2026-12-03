# Graphics and bitmap replacements

Many interface labels are stored as indexed graphics rather than strings. Translating these labels requires replacing pixels in the relevant game resource. The patch retains the original resource geometry and palette indices, allowing the game's existing drawing code to continue using the same texture coordinates.

## Indexed input images

The translation graphics are supplied as PNG files. The Go loader accepts eight-bit indexed PNGs (colour type 3) without interlacing. It preserves pixel indices in row-major order. It also reads the palette and its alpha values; these are used when representing the image as a PNG, but a bitmap replacement writes indices rather than replacing the game's palette with the PNG palette.

Two images that look identical in an image editor can contain different palette indices. Reordering the palette, converting to RGB and back, or quantizing the image may change which colours the game selects. Keep the existing indexed representation and use the intended palette entries.

The target bitmap can be four or eight bits per pixel. An eight-bit target stores one index per byte. A four-bit target stores two indices per byte, with the left pixel in the low nibble and the right pixel in the high nibble. A four-bit replacement PNG must still use the supported eight-bit indexed PNG format, but its selected pixels must have values from 0 to 15.

For example, the synthetic four-bit pixel sequence `1, 2, 3, 4` occupies the two bytes `21 43` in hexadecimal. If the second pixel is changed to index 5, the first byte becomes `51`, leaving the first pixel unchanged.

## Resource addressing

The image records in the translation JSON identify a bitmap and one or more areas to replace. They describe the raw layout inside a named disc file; the toolchain does not require the entire resource to be a standalone image.

| Field | Meaning |
| --- | --- |
| `file` | Disc-relative resource path |
| `png` | Indexed PNG path relative to the translation JSON |
| `pixels` | Byte offset of the bitmap in the resource |
| `stride` | Bytes occupied by one target row |
| `x`, `y` | Destination origin in pixels |
| `rects` | Rectangles in the PNG, each given as `[x, y, width, height]` |
| `bpp` | Target depth, 4 or 8 (defaults to 8) |
| `original_crc32` | IEEE CRC32 of the selected original pixel indices |

The PNG rectangles retain their relative positions at the destination origin. For a selected PNG pixel at column `c`, row `r`, let `X = x + c` and `Y = y + r`. The target byte offset is calculated as follows:

```text
8 bpp: pixels + Y * stride + X
4 bpp: pixels + Y * stride + floor(X / 2)
```

In four-bit mode, an even `X` selects the low nibble; an odd `X` selects the high nibble. A stride of 64 bytes therefore represents 128 pixels in four-bit mode or 64 pixels in eight-bit mode. Rectangles cannot extend beyond the image, the target row or the resource.

## Examples from the interface

The following entries illustrate how different labels can share the same source artwork while using different resource offsets. These are existing graphic definitions, not a description of every bitmap within the listed files.

| Resource | Bitmap offset | Stride | Depth | Use |
| --- | --- | ---: | ---: | --- |
| `CDROM/FUKUTEST/MAINROM.NBN` | `0x12000` | 64 | 4 | Main-screen stat labels |
| `CDROM/FUKUTEST/EXAMINE.NBN` | `0x2000` | 64 | 4 | Examination stat labels |
| `CDROM/FUKUTEST/OPTION.NBN` | `0xC000` | 128 | 8 | Option labels |
| `CDROM/FUKUTEST/TITLE.NBN` | `0x60000` | 128 | 8 | Title menu |

The first two records use `graphics/main_stat_labels.png`, with the same destination origin `(96, 0)` and the selected rectangle `[0, 0, 32, 120]`. They address different bitmaps but the original indices for that rectangle have the same CRC32, `0xF334EE36`. This allows the same translated artwork to be used in both places without replacing either whole resource.

## Verifying and applying a bitmap edit

Before changing the resource, the patcher walks the rectangles in their declared order, each from top to bottom and left to right. It collects the original indices as individual bytes, including one byte per pixel for four-bit graphics. The CRC is calculated over this sequence of unpacked indices, rather than the packed bitmap or the PNG file. The patcher also collects the proposed writes and checks their bounds and index values.

Only after the checksum matches does the patcher copy the resource and apply the planned pixel changes. For four-bit data, a write changes just the selected nibble. The adjacent pixel is preserved even if the rectangle starts or ends on an odd pixel boundary. Pixels outside the specified rectangles are left unchanged. No file expansion or palette replacement is necessary.

The image definitions participate in the same in-memory composition as the text. If a graphic does not match the expected original indices, composition stops before a disc image is written. The [build system](BUILD_SYSTEM.md) subsequently handles the validated files in the staged disc image.

## Bitmap fonts and name entry

The English pair font and the compact name-entry glyphs are generated separately from these PNG image edits. See [Text rendering](TEXT_RENDERING.md) and [Name entry](NAME_ENTRY_SYSTEM.md) for these mechanisms.

## Implementation references

- [`internal/graphics/indexed.go`](../../internal/graphics/indexed.go): index-preserving PNG input and output.
- [`internal/graphics/patch.go`](../../internal/graphics/patch.go): target geometry, nibble ordering, CRC32 and pixel writes.
- [`internal/patchplan/loader.go`](../../internal/patchplan/loader.go): image record loading and relative paths.
- [`internal/patchplan/plan.go`](../../internal/patchplan/plan.go): composition of image and text replacements.
