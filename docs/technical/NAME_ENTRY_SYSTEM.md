# Name entry and opening-scene presentation

The name editor is implemented in the `NAME_ENT.EXN` scene overlay. The original editor selects kana, stores the corresponding CP932 values and later presents the selected information for confirmation. The English display uses Latin syllables on the existing keyboard and in its editable fields, while retaining the original input representation and cursor behavior.

## Keyboard data

The original keyboard data occupy the file range `0x19150` to `0x192D8` (exclusive) in `NAME_ENT.EXN`. The row parser identifies 34 rows and 162 selectable cells. The selected character is a native CP932 value, distinct from its displayed label.

A normal kana cell uses a compact uppercase Latin syllable, for example `KA`, `SHI` or `TSU`. Small composing kana use lowercase labels to distinguish them from their full-size counterparts. The full-width blank is represented by `SP` on the keyboard. These labels describe the native choices; the selection still stores the original kana or blank.

The Latin labels use compact bitmap masks that occupy one native cell, including syllables containing three Latin letters. The regular English pair font is intended for continuous text and would require more than one cell to display a three-letter syllable. Keeping one keyboard cell per native character preserves the original selection grid.

### Glyph caching

The keyboard presentation assigns display aliases from valid native font codes to the individual cells. A scene-local font-source adapter supplies the compact Latin masks when the keyboard's display path requests those aliases. The game's own glyph cache chooses the texture location. The input values, navigation and cursor positions are preserved.

The planner checks all 162 source cells, alias identities, glyph locations and mask data before composing the modified overlay. The keyboard and text font use the original cache and transfer machinery. The alias mechanism is scoped to the name-entry presentation, so a native glyph needed elsewhere retains its ordinary meaning. The compact masks and ordinary glyphs have been compared at the native upload boundary in CPU tests, where GPU transfer is modeled.

## Editable name fields

The editor has three separate buffers:

| Field | Overlay memory address | Capacity including NUL | Editable cells |
| --- | --- | ---: | ---: |
| Family name | `0x8014CC74` | 8 bytes | 3 |
| Given name | `0x8014CC7C` | 8 bytes | 3 |
| Nickname | `0x8014CC84` | 12 bytes | 5 |

The native initializer copies the corresponding input fields separately. Each cell represents one original kana or blank. These addresses belong to the editor overlay's working data, distinct from the saved fields described in [Player names](PLAYER_NAMES.md).

The original refresh procedure runs from `0x80134B18` to `0x80134B94`. It resets the text queue to its saved baseline, submits one entry for each of the three name fields and finalizes the entries. The refresh calls are at `0x80134B3C`, `0x80134B58` and `0x80134B74`. Their starting coordinates are `(-104,-88)`, `(-48,-88)` and `(72,-88)` in the native coordinate space.

Rendering complete joined names directly in these small input boxes would break the correspondence between a selected kana and its cursor position. Instead, the patched refresh adapter maps each input pair to the same compact glyph used by the keyboard. A full-width blank occupies exactly one editable cell. The temporary alias sequence is passed to the text queue; the original buffer is not rewritten. If an input cannot be represented by the authenticated keyboard table, the adapter uses the original field presentation.

The lookup table occupies 648 bytes (162 entries of four bytes each), containing a source pair and a display alias per entry. It resides at overlay file offset `0x24D00`. The refresh adapter begins at `0x24C10` and uses a 12-byte temporary buffer on the stack. The three native call sites are redirected individually while keeping their argument layout and original entry positions. The Latin preview of the three editable fields has been observed in gameplay.

## Confirmation screen

The confirmation screen has a different purpose: it presents the complete selected names rather than individual editable kana cells. Its three dynamic name calls at `0x8013800C`, `0x80138028` and `0x80138044` therefore use the packed Latin converter. The family and given name inputs have a three-kana bound and the nickname has a five-kana bound. The given-name entry is placed at `X=24` to give the preceding family name room to expand.

The nickname confirmation adapter also supports the original full-width blank (`81 40`) in the five-cell input. It converts the blank to an ASCII space in the packed output. This option is restricted to that call site; the general converter retains its original validation rules. The name buffers and input limits remain unchanged. Gameplay checks verified the three-field confirmation with a nonblank nickname. Bounded native execution tests also verified the explicit blank conversion.

### Fixed Fujisaki names

The opening scene also has a confirmation screen for Fujisaki Shiori. Its two original queue calls at `0x80138834` and `0x80138850` use fixed literals at `0x8014B56C` and `0x8014B574`. These are eight-byte-spaced fields. A Latin spelling such as `Fujisaki` requires nine bytes including the terminator, so a direct replacement would overlap the following field.

The installed adapter redirects the two pointer producers to the names already supplied by the translated resident name table and fixed given-name entry. The original literals are kept intact. The calls and their native queue arguments are preserved, apart from the given-name position being set to `X=24`. The builder verifies the source identity, actual name bounds, packed encoding and termination before changing the pointers. No duplicate hardcoded English spelling is added to the overlay.

This confirmation screen has been checked in gameplay with the Latin spelling Fujisaki Shiori.

## Opening-scene dialogue

After the name and date selections, the opening dialogue uses both dynamic player data and the fixed name of Fujisaki. The opening-scene adapter prepares the appropriate source string for the native dialogue queue. The player's stored data remain in the original representation. When the introduction scrolls, the corrected body coordinates maintain clearance from the persistent speaker label. The scroll mechanism is described in [Dialogue selection and presentation](DIALOGUE_SYSTEM.md).

## Implementation references

- [`internal/playername/nameentrygrid.go`](../../internal/playername/nameentrygrid.go) and [`nameentryatlas.go`](../../internal/playername/nameentryatlas.go): native grid and compact syllable masks.
- [`internal/n20arch/name_entry_cache_alias.go`](../../internal/n20arch/name_entry_cache_alias.go) and [`name_entry_native_chain.go`](../../internal/n20arch/name_entry_native_chain.go): local display aliases and glyph routing.
- [`name_entry_typed_preview.go`](../../internal/n20arch/name_entry_typed_preview.go): editor refresh adapter.
- [`name_entry_summary.go`](../../internal/n20arch/name_entry_summary.go) and [`name_entry_fixed_summary.go`](../../internal/n20arch/name_entry_fixed_summary.go): dynamic and fixed confirmation names.
- [`prologue_presentation.go`](../../internal/n20arch/prologue_presentation.go) and [`prologue_scroll.go`](../../internal/n20arch/prologue_scroll.go): opening-scene display.
