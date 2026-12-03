# Ending subtitles

The game already has a native text system for the voiced dialogue in its endings. The patch makes the heroine's text visible without requiring the player to hold a controller button. It also provides a configurable black outline that preserves the original pink foreground and improves its contrast against the scene artwork.

## Dialogue and audio data

`CDROM/SERIFU/ENDING.BIN` contains the ending dialogue and associated tables. The overlay `CDROM/EXEDIR/ENDING.EXN` initializes the text, control and audio table roots. The original initializer at `0x80132000` assigns 51 roots (three for each of 17 sections). The sections contain 27 segments in total. The decoded tables identify 410 distinct text offsets, of which 278 have a nonzero first word in their associated audio descriptor. A descriptor association establishes how the game selects an audio resource; it is not a transcription of the recording.

The native dispatcher selects a text row, reads its control and uses the corresponding audio descriptor. Several voiced controls call the resident text parser at `0x80081190` with mode 1, while the protagonist's text uses mode 0. Both modes create normal text queue records. The rendering style stored in the queue selects the CLUT (colour lookup table) used for the glyph, rather than changing the encoding of the dialogue.

| Mode | Foreground/shadow CLUT pair |
| --- | --- |
| 0 | `0x7E10`, `0x7E11` |
| 1 | `0x7E50`, `0x7E51` |

The renderer draws the active queue using the selected CLUT and the native black shadow. The outline modification checks both scene and text style to leave the ordinary dialogue renderer unchanged.

## Automatic visibility

The original ending overlay calls a per-frame visibility routine at `0x80137730`. After selecting the previous row's control, the routine handles particular control values unconditionally. For the other path, it reads the processed controller word at `0x800E7200` and branches according to whether it is zero.

The branch at `0x80137A04` (file offset `0x5A04`) sends execution to the path that clears visibility flags when no button is held. When a button is held, the alternative path enables the relevant text queue records at the native dialogue position. The index-zero record is not affected by this input-dependent loop.

The patch replaces this single branch instruction with a MIPS `NOP`, retaining the original delay slot. The existing enabled path is then taken without requiring a pressed button. The rest of the routine, including the text parser, audio state checks, reveal cadence and controller processing, is preserved. The overlay trailer checksum is recalculated.

Automatic presentation has been confirmed in an actual ending with Tatebayashi Miharu. The observed behaviour matches the change to the original visibility routine. No separate subtitle interpreter or replacement audio playback system is required.

## Configurable outline

The original one-pixel diagonal shadow leaves part of the glyph boundary exposed. To improve readability, the patch reuses the same glyph texture and draws additional black copies around the foreground. With four directions enabled, each glyph can use up to five sprites in total: four black copies and the pink foreground.

The settings are read when building the game from [`config/ending_subtitles.json`](../../config/ending_subtitles.json). They are not an in-game setting. Edit the file and rebuild through the normal toolchain to see the new result. The supplied version 3 configuration is:

```json
{
  "version": 3,
  "heroine_shadow": {
    "offsets": [
      { "x": -1, "y":  0 },
      { "x":  1, "y":  0 },
      { "x":  0, "y":  1 },
      { "x":  0, "y": -1 }
    ]
  }
}
```

Each offset is relative to the unchanged foreground glyph. Negative X moves a copy left; negative Y moves it up. The units are native GPU pixel coordinates, so a one-pixel change can look larger when the emulator scales the final image.

| Property | Accepted value |
| --- | --- |
| Number of offsets | 1 to 4 |
| `x`, `y` | Integer from -3 to 3 |
| Duplicate offsets | Rejected |
| Offset `(0, 0)` | Rejected |

For example, a single offset of `{"x": 1, "y": 1}` restores the original diagonal shadow. If the settings file is absent, the builder uses that native displacement. Earlier formats remain supported at the same public path: version 1 accepts `heroine_shadow_offset_px` of 1 or 2; version 2 accepts one or two distinct `heroine_shadow_offsets` pairs with components from 0 to 3, excluding `(0, 0)`. The reader rejects unknown or duplicate keys, missing coordinate components, trailing JSON data and files larger than 4096 bytes.

The multi-copy renderer is limited to scene `0x63` and text style 1. It operates within the existing resident block at `0x8004EFE4` to `0x8004F0DC` (exclusive) and reuses the native packet allocator and ordering-table insertion routine. Signed four-bit coordinate components are packed into one byte per offset. Each copy obtains its own coordinates from the foreground sprite, keeping the foreground unchanged. The ordering table prepends packets; the black copies are therefore drawn behind the coloured glyph.

The additional-copy path checks the remaining glyph count and packet reserve before drawing. The counter units and underlying allocation behaviour are described in [Text rendering](TEXT_RENDERING.md). The three- and four-copy variants reserve 128 counter units per remaining glyph, with additional frame headroom. If the reserve is insufficient or the alternate frame mode is active, only the first configured shadow is used. Other scenes and the protagonist's text retain their original rendering path.

The four-direction configuration has been checked in actual voiced dialogue. It preserves the pink lettering while placing a dark edge on the left, right, bottom and top.

## Bad-ending song

The bad ending displays lyrics through a separate path from the voiced confession dialogue. The visible text is embedded directly in `ENDING.EXN` as a table of thirteen fixed 25-byte records, beginning at file offset `0xAC48`. The first twelve records contain the lyrics; the thirteenth is a blank full-width glyph.

The translated lyrics use the existing fixed-string mechanism with `encoding` set to `pairs` and `slot` set to `25`. Each line can contain up to 24 supported ASCII characters, or twelve pair-font cells, with room for its terminating zero. No string relocation is necessary. The native selector at `0x8013BDD8` chooses the row and the drawing path at `0x8013BE44` presents it. The native centring calculation uses the encoded length. The English lyrics have been observed in the game during the bad ending.

| Record | File offset | Record | File offset |
| ---: | --- | ---: | --- |
| 1 | `0xAC48` | 7 | `0xACDE` |
| 2 | `0xAC61` | 8 | `0xACF7` |
| 3 | `0xAC7A` | 9 | `0xAD10` |
| 4 | `0xAC93` | 10 | `0xAD29` |
| 5 | `0xACAC` | 11 | `0xAD42` |
| 6 | `0xACC5` | 12 | `0xAD5B` |

The blank record at `0xAD74` is preserved.

The same original song also appears in `CDROM/TARA_OBJ/KARAKASI.BIN`, but that resource is loaded by the karaoke code in `DATE2.EXN`. It occupies two sectors and is loaded at `0x801E8000`. Four pointer vectors begin at file offsets `0xD0`, `0x2C0`, `0x444` and `0x700`. The third vector contains 39 pointers, arranged as thirteen triples. Concatenating the nonblank fragments of each triple reproduces the corresponding original bad-ending lyric record. This explains the different text segmentation between the two resources. The fixed-slot translation of the bad-ending display does not require a change to the karaoke resource.

## Implementation references

- [`internal/n20arch/ending_subtitles.go`](../../internal/n20arch/ending_subtitles.go): guarded visibility change and scene-specific shadow generation.
- [`internal/fullenglish/ending_style.go`](../../internal/fullenglish/ending_style.go): public configuration reader and validation.
- [`internal/fullenglish/english_name_composition.go`](../../internal/fullenglish/english_name_composition.go): integration into the English build.
- [`internal/script/inplace.go`](../../internal/script/inplace.go): fixed-slot string replacements.
