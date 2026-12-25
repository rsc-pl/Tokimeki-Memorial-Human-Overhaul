# Dialogue selection and presentation

The scene overlay chooses the dialogue bank, row and branch. Native controls determine how the selected text is presented and when the scene advances. The parser expands placeholders using values prepared from the current game state before the text reaches the glyph renderer.

## Bank selection

A dialogue block in the translation data identifies a game file and the memory base used for its pointers. The original bank contains both strings and tables that select them. A pointer is a PlayStation memory address rather than a byte offset; subtract the bank's load base to locate the string within the file. The bank's own structure determines which base applies. For example, the cultural festival banks in `CDROM/BUNKA/` use `0x801E8000`.

The festival loader separates row pointers from control pointers. A row can point to several strings, with a corresponding control byte for each cell. The controls are part of the selection mechanism, separate from the single-byte controls embedded inside a string. Consequently, two cells that refer to the same string do not necessarily represent equivalent events. Sharing identical English strings during packing must preserve their table references and the original control arrays.

The ordinary dialogue packer updates the original pointers after placing the encoded strings. The festival alignment composer also checks the row and control tables, the original bank identity and all pointers sharing an affected string. Its current selection covers 41 cells in 12 banks, using 19 distinct alignment tags. These tags carry pair-alignment information to the resident renderer for the selected strings. The underlying control tables and event selection remain unchanged. The selected paths have been checked through native CPU queue execution with modeled GPU services. See [Text encoding](TEXT_ENCODING.md) for ordinary string placement.

## Dynamic text

The game supplies certain values at runtime. The script notation represents their controls as tokens, so the English text can place the value in an appropriate sentence without embedding a particular player's name. Several distinct fields are involved:

| Token | Value used by the native parser |
| --- | --- |
| `{p}` | Protagonist's family name |
| `{m}` | Protagonist's given name |
| `{F}` | Combined family and given name |
| `{P}` | Selected form of address, prepared according to the scene and relationship |
| `{G}` | Character name supplied by the relevant scene |

Case is significant. In particular, `{P}` and `{p}` refer to different data. The fields used for display and the stored player information are described in [Player names](PLAYER_NAMES.md).

The resident parser at `0x80081190` expands values into temporary encoded strings. There are also local paths that assemble text before sending it to the resident routines. A telephone greeting that prepares a name locally and an ordinary dialogue that expands a marker inside the shared parser can therefore require different handling, even when the displayed sentence looks similar.

The line buffer in the resident parser occupies 64 bytes beginning at `sp+0x2A4`. It is followed by other stack data. The patched parser uses bounded copying for selected dynamic expansions, preserving the terminator and the pair representation within that extent. The output capacity is checked before copying. The existing controls retain their original meaning, including the newline byte `0x20` and choice separator `0x71`.

## Speaker labels

A speaker label and the body of a dialogue occupy separate queue entries in the native renderer. The original placement was designed around short Japanese names. Latin names can require more cells than their Japanese equivalents, and simply moving the label can clip it against the left edge. Moving only the first line of the body can also interfere with the following lines.

The modified resident speaker routines derive the cell count from the formatted name, then coordinate the label and opening text positions. The six ordinary NPC label paths use the expanded character-name field at `0x800B35A4`. Other presentations, including the telephone and opening scene, have their own layout routines. A label selected by the scene remains the source of the displayed identity. A contextual description is not replaced with the name of a character who has not yet been introduced.

The English name strings come from the translation corpus. Relocating their storage gives the renderer access to longer names. Some scenes copy a literal label directly into the old field at `0x800CA188`, bypassing ordinary field preparation. The contextual-label adapter redirects seven such copies in BUNKAKEN, BUNKASAI, ENDING, OMIMAI and SHUGAKU to `0x800B35A4`, after checking each original caller and source slot. Two DATE callers have a corresponding adapter. The original source literal and selector are preserved, including intentional blank labels. The relocation of the character name tables is described in [Player names](PLAYER_NAMES.md).

## Joining punctuation to a substituted value

The English pair font pads an odd-length run of Latin text to an even number of bytes. When a dynamic value is followed by punctuation, that padding may become visible between the name and the punctuation. It is not necessarily a space authored in the translation.

For example, the encoded pair `E1 A0` represents a lowercase `a` followed by a padding space. A following period can use the second half of that pair instead, yielding `E1 AE` in this illustrative example. The exact character values follow the high-bit ASCII encoding described in [Text encoding](TEXT_ENCODING.md).

The shared parser has separate, bounded handling for these joins. The full-name terminal-period routine recognizes an eligible packed Latin value followed by the corresponding encoded period, then reuses the trailing padding byte. It preserves the other contents of the name and the native terminator. This avoids changing the translation to compensate for an artifact of encoding. A gameplay sample confirmed that the unwanted gap before the period in a full-name introduction was removed.

The shared inner-punctuation helper for `{G}`, `{P}` and `{p}` also moves an encoded trailing padding byte past an attached punctuation mark, hyphen or following space within a complete narrow-letter run. It preserves the encoded run length and prevents both spurious gaps before punctuation and double spaces after odd-length names such as `Asahina-san`. An odd-prefix separator normalizer likewise collapses redundant blanks before dynamic names. The park narrator uses a separate concatenation route: at the authenticated call at `0x80076D30`, a bounded helper moves the single trailing pair pad after the native `-san` suffix before returning to the original concatenation routine. These paths are integrated and verified by native instruction tests.

## Telephone dialogue and line-break alignment

The telephone overlay prepares some dialogue locally, including the selected form of address. Its multiline wrapper at `0x80050E8C` interprets a newline only when the delimiter occurs at an even byte offset in the string being processed. Substitution of an English name can change that offset. Padding at the end of the string does not correct a delimiter that has already become misaligned.

The following synthetic example illustrates the byte-position rule (offsets start at zero):

```text
Misaligned:  [15 bytes of prepared text] 20 [next line]
Corrected:   [15 bytes of prepared text] A0 20 [next line]
                                         ^  ^
                                   pair pad newline
```

The selected local telephone assembler checks each original newline while constructing its bounded output. It inserts an encoded space immediately before a delimiter at an odd position. The original line count, word order and control order are retained within this adapter. The corrected string is passed to the existing multiline wrapper, which can then separate the lines normally. This change has been checked against the actual wrapper instructions and confirmed in sampled calls involving Fujisaki and Kisaragi.

The telephone renderer also distinguishes NPC nameplates from the player-speaker modes and coordinates continuation coordinates for four-or-more-line scrolling messages (such as answering-machine recordings) so scrolled lines clear long speaker labels without altering shorter calls. Its layout adapters are limited to the authenticated call sites rather than changing the resident text geometry for every scene.

## Scrolling in the opening scene

The introduction to Fujisaki Shiori uses a persistent nameplate while successive body entries scroll upward. The native scroll routine at `0x80144C8C` adjusts the vertical positions of queued entries and advances the first visible body index. It does not update their horizontal coordinates when a continuation line becomes the top line.

The English presentation adapter prepares the body entries with sufficient horizontal clearance before scrolling. For the later introductory passage, the label remains at `X=-128`, `Y=50`. The body records use `X=-58`, rather than the original first-line `X=-86` and continuation `X=-72`. The adapter verifies the label identity, native entry positions and prepared glyph counts before changing the coordinates. It updates the whole relevant interval together so that the text does not jump horizontally as the next line moves up.

The original scroll code and dialogue remain intact. This corrected layout has been confirmed during gameplay. See [Name entry](NAME_ENTRY_SYSTEM.md) for the related opening-scene name presenters.

## Implementation references

- [`internal/script/codec.go`](../../internal/script/codec.go) and [`planner.go`](../../internal/script/planner.go): controls, structure and text placement.
- [`internal/fullenglish/dialogue_alignment.go`](../../internal/fullenglish/dialogue_alignment.go): native festival cell selection.
- [`internal/n20arch/parser_copy_semantics.go`](../../internal/n20arch/parser_copy_semantics.go) and [`parser_buffer_guard.go`](../../internal/n20arch/parser_buffer_guard.go): parser copy boundaries.
- [`npc_label_geometry.go`](../../internal/n20arch/npc_label_geometry.go), [`npc_formatted_length.go`](../../internal/n20arch/npc_formatted_length.go) and [`npc_coordinated_geometry.go`](../../internal/n20arch/npc_coordinated_geometry.go): ordinary NPC label positioning.
- [`f_terminal_period.go`](../../internal/n20arch/f_terminal_period.go), [`gp_inner_punctuation.go`](../../internal/n20arch/gp_inner_punctuation.go), [`lowercase_p_join.go`](../../internal/n20arch/lowercase_p_join.go) and [`park_suffix_join.go`](../../internal/n20arch/park_suffix_join.go): scoped name and punctuation joins.
- [`context_speaker.go`](../../internal/n20arch/context_speaker.go) and [`date_activity_surname.go`](../../internal/n20arch/date_activity_surname.go): contextual label destinations.
- [`tel_p_address.go`](../../internal/n20arch/tel_p_address.go), [`tel_inline_dialog_layout.go`](../../internal/n20arch/tel_inline_dialog_layout.go) and [`tel_scroll_line_clearance.go`](../../internal/n20arch/tel_scroll_line_clearance.go): local telephone text, layout and multiline scroll clearance.
- [`protagonist_label_clearance.go`](../../internal/n20arch/protagonist_label_clearance.go): protagonist nameplate-to-body spacing across multiline and formatted routes.
- [`prologue_scroll.go`](../../internal/n20arch/prologue_scroll.go): opening-scene scroll clearance.
