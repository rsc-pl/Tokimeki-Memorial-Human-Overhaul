# Technical improvements

Human Overhaul began with gothamor's English patch (<https://github.com/gothamor/tokimeki-memorial-english-patch>) for the PlayStation release of *Tokimeki Memorial: Forever with You*. The earlier project provided the English pair font, dialogue and graphics translation, and the reverse engineering needed to insert them into the game. Several of the original game's name and dialogue features still needed additional executable work to be usable in English.

## Restoring surnames and honorifics

The earlier patch's character-name data (<https://raw.githubusercontent.com/gothamor/tokimeki-memorial-english-patch/25c023c960d15269b2b3feda19dd2517d5bba9e2/translation/character_names.json>) explicitly replaced many Japanese surname labels with shorter given names. It also replaced the two native `ちゃん` and `さん` suffix strings with empty text and abbreviated some full names. These changes reduced the space needed for names, but changed the way people are referred to in the English game.

| Original Japanese name field | Earlier patch | Human Overhaul naming |
| --- | --- | --- |
| 藤崎 | Shiori | Fujisaki |
| 如月 | Mio | Kisaragi |
| 館林 | Miharu | Tatebayashi |
| ちゃん | Empty | -chan, where selected by the native name routine |
| さん | Empty | -san, where selected by the native name routine |

The surnames posed a real storage problem. A string field eight bytes wide cannot contain the nine bytes needed for `Fujisaki` or the thirteen needed for `Tatebayashi` in the pair encoding. The original short-name pool has room for 124 bytes; the representative complete surname set requires 132. Moving the strings without fixing the pointers, temporary name buffers and the code that copies them would leave the game with the same limitations in other places.

The expanded storage and updated name producers make the longer surnames available in the ordinary speaker labels and dynamic references. Both sixteen-entry name tables are composed from the translated data, with their pointers and affected consumers updated together. The original form of address can be retained instead of replacing it with a shorter name or dropping its suffix. Compact lists still use abbreviations where their presentation requires them, in Japanese name order. For example, `S. Fujisaki` becomes `Fujisaki S.` in the corresponding list; this is separate from the full spelling Fujisaki Shiori in dialogue.

The native suffix selection also applies to names inserted during play. The game decides when to use a given name, surname or nickname, and whether to append a suffix such as *-san* or *-kun*. Longer display buffers and bounded conversion allow those names to be presented in English without flattening those relationships. The native speaker-label builder's `-san` has also required additional work at individual consumers: Valentine dialogue, telephone ratings, rumors and park narration use different paths for assembling their text. The implemented joins retain the selected suffix rather than remove it to avoid a spacing problem.

## Player name entry

In the earlier patch the player entered kana and those characters appeared untranslated in English dialogue. The name editor now displays Latin syllables on the original kana keyboard. All 162 selectable cells retain their original values, navigation and cursor positions. Even three-letter syllables such as `SHI` and `TSU` fit inside one keyboard cell. Small kana have distinct lowercase labels, and the blank cell is shown as `SP`.

The editable fields use these same compact glyphs, while the confirmation screen displays the complete romanized surname, given name and nickname. The confirmation adapter also handles a nickname containing the original full-width blank, which becomes a space in English. Fujisaki Shiori's fixed name is drawn from the translated name data rather than squeezed into the original short literal fields. The Latin keyboard preview and name confirmation work in gameplay, and the explicit blank conversion is covered by native CPU tests.

The name shown in the opening scene is prepared separately from the input grid. The fixed-name confirmation, the protagonist's opening narration, Shiori's introduction and the subsequent scrolling dialogue have their own presentation adjustments. The existing Japanese profile input and the original selection logic remain intact.

See [Name entry and opening-scene presentation](NAME_ENTRY_SYSTEM.md).

## Player names in dialogue and menus

The player's chosen names are stored as Japanese kana in the original save format. A three-kana name can expand to nine Latin letters, which exceeds the capacity of an original eight-byte working field. Human Overhaul relocates the relevant display fields and converts the selected form of address when preparing the text. The original surname, given name and nickname remain independent.

The original relationship system continues to decide whether a character uses a surname, given name or nickname, and which suffix accompanies it. The English display supports the resulting forms in the implemented consumers, including selected DATE and GEKO paths and Christmas dialogue. The exam ranking and commentary use separate full-name and surname presentations. The surname also has dedicated adapters for post-date activity narration and a third-year school branch. The ranking, exam commentary and sampled post-date display are verified in gameplay, while the Christmas and third-year adapters have native CPU coverage. The ordinary activity screen also displays the romanized surname, and dedicated paths prepare the surname for the answering-machine prompt and festival activity narration.

The save and load interfaces have separate adapters for the longer five-kana nickname field and long saved names, giving them room to expand independently of the three-kana surname and given name. The battle HP/status display in the RPG minigame also has its own surname adapter covering both direct and cached name sources. Both the load-menu presentation and the RPG status row are verified in gameplay.

See [Player names and character-name storage](PLAYER_NAMES.md).

## Dialogue layout and spacing

The original dialogue layout assumes short Japanese speaker names. Longer Latin labels need additional room, particularly when a name and the opening line share the same horizontal area. The ordinary speaker routines now derive their placement from the actual encoded name length. Scene-specific paths that bypass those routines have their own adapters. These include cultural festival dialogue, club activities, visits to a sick character, school trips, endings and selected date dialogue. Some of these scenes copy their labels into a separate native buffer. The adapters connect those scene-local sources to the expanded renderer, including contextual descriptions for characters who have yet to introduce themselves.

The opening scene has an additional scrolling problem: the speaker label stays in place while later lines move upwards. The correction maintains clearance from Fujisaki's label as the dialogue scrolls, and separate adapters handle school-trip protagonist narration and Fujisaki double-date spacing; all three are verified in gameplay.

Telephone dialogue uses separate name preparation and text layout. The local assembler aligns newline controls after substituting dynamic address forms (including saved nicknames), allowing the multiline wrapper to recognize them. Nameplate placement is handled separately from the player-speaker layout, and four-or-more-line scrolling messages on the answering machine coordinate continuation X coordinates to clear long surnames such as Fujisaki and Tatebayashi. Missed-date calls and Valentine dialogue use coordinated nameplate and body coordinates instead of a single global adjustment.

The pair-font joins also remove redundant blanks before punctuation, suffixes or spaces following odd-length dynamic names (such as a gap before a period, before `-kun`, or a double space after `Asahina-san`). Park narration and telephone ratings/rumors have their own local joins for `-san`.

For dialogue storage and line counts, verified ordinary dialogue (`mode 0/1`) supports up to six rows (with scrolling and compact-pair fallback) in the 23 regular event and date banks, 3-option date replies support multi-line wrapping per option, and all 46 cultural festival banks (`CDROM/BUNKA/*.BIN`) plus 26 authenticated auxiliary banks (16 `SERIFU` banks covering group dates, school trips, walk-home, training camp, New Year, meetings, holidays and birthdays; all 8 `CDROM/MASTER/*.BIN` contest banks; `CDROM/SHIAI/SIAI_TX.BIN`; and `CDROM/TAIIKU/F_DANCE.BIN`) support up to three native rows without scrolling, along with whole-word auto-wrap. Banks that exceed their original sector size can use lossless suffix sharing, compact recovery or bounded relocation into the blank Form 1 donor region at the end of Track 1.

The main title screen logo in `CDROM/FUKUTEST/TITLE.NBN` can also be edited as a single `320x240` PNG (`graphics/title_logo.png`) and converted natively by the Go builder into the game's original PlayStation CLUT with white-matte anti-aliasing and sprite-bounds verification, accompanied by a version badge rendered from `version.txt`. Additional PlayStation graphics and minigame resources have also been translated: *Memorial Spot* issue/season headers and stadium sport labels (`CDROM/FUKUTEST/MAINROM.NBN`), all four Karaoke Box songs (`CDROM/TARA_OBJ/KARAKASI.BIN`), Summer Festival Shooting Gallery and Goldfish Scooping instruction and result cards (`CDROM/EN_GAME/SHATEKI.BIN`, `KINGYO.NBN`, `KINGYO.BIN`), and *Force Gear* tutorial and control pages (`CDROM/TACO/TACOTEX.NBN`). See [Graphics and bitmap replacements](GRAPHICS.md).

A targeted alignment correction covers 41 cultural festival cells in 12 banks, and a resident separator normalizer handles odd-prefix blanks before dynamic names. Additional punctuation adjustments handle both resident parser branches and the lowercase surname token in the Yoshio telephone introduction. Native dialogue controls, branch selection and record structure are retained.

See [Dialogue selection and presentation](DIALOGUE_SYSTEM.md) and [Text encoding](TEXT_ENCODING.md).

## Subtitles during the endings

The earlier patch left the voiced confession dialogue without visible English subtitles and the ending song in Japanese, as described in its README (<https://raw.githubusercontent.com/gothamor/tokimeki-memorial-english-patch/25c023c960d15269b2b3feda19dd2517d5bba9e2/README.md>). The game has an existing text queue for voiced confession dialogue, but the original visibility routine can hide that text unless a controller button is held. The modified ending overlay keeps the native text visible without requiring that input. The voice playback, text reveal and scene progression still use the original game routines. Automatic visibility has been observed in Tatebayashi Miharu's ending.

The heroine's pink text also has a configurable black outline. The supplied setting draws four copies around each foreground glyph instead of relying on the original diagonal shadow alone. The extra copies improve contrast against the ending artwork, while the protagonist's white text keeps its original presentation. The renderer checks available packet capacity before adding the extra copies.

The lyrics displayed during the bad ending use a separate fixed-string table. The translated lines fit the original slots and use the native centering and display logic. Automatic confession subtitles, the four-direction outline and the English bad-ending lyrics are verified in gameplay.

See [Ending subtitles](ENDING_SUBTITLES.md) and [Text rendering](TEXT_RENDERING.md).

## Nintendo Switch edition

The toolchain also builds a LayeredFS and ExeFS `.pchtxt` English patch for *Tokimeki Memorial: Forever with You Emotional* (`01005F201D534000`, v1.1.0). Rather than duplicating the script, the Switch builder resolves EVSC4.00 event lines directly from the shared PlayStation `translation/*.json` corpus, supplemented by Switch-only templates, delta entries, karaoke lyrics, legal notices, minigame/magazine splashes and the 12-page in-game manual under `translation/switch/`.

Switch-specific engine and asset adjustments include:

- **Variable-width English typography**: adjusted glyph advances for Classic `PSFont`, halfwidth-remapped Latin glyphs in HD `DF-HeiSeiMaruGothic-W4`, and zeroed `UITextLetterSpacing` on UI prefabs.
- **Speaker labels and dialogue framing**: `CharNameText` is left-aligned with clear padding inside `CharNameMask`, tinted warm gold (`#FFE878`) in both Classic and HD modes, and suffixed with `:` via a runtime hook on `UIMessageWindowUtility.replaceTalkNameDispStr`.
- **8-character name entry and display**: ExeFS patches (`patches/switch/v1.1.0.pchtxt`) expand surname, given name and nickname capacity to `8/8/8`, widen input cursors and text fields, add an ASCII keyboard page alongside kana, speed up typewriter pacing for English text, and format names as `Family First` or `Family F.` across profiles, phone book, exam results and birthday prompts.
- **Classic and HD graphics**: Tegra block-linear texture patching covers both HD and Classic title logos, HUD panels, date/weekday bars, name-entry/save-file UI, RPG battle commands, *Memorial Spot* magazine headers, minigame splashes and the startup warning screen.

## Building the translated game

The earlier patch was built with Python. The normal build now uses Go for the entire composition and disc-writing path, including the text encoder, graphics patching, pointer relocation, MIPS assembly and the name-display routines. A terminal interface provides disc selection, the normal build workflow and progress with a scrollable log, and its launcher recompiles the executable when the public source or compiler environment changes. The build reads the original disc, translation data and display settings as separate inputs.

The builder checks the original file identities and patch boundaries before combining the dialogue, graphic and executable changes. It preserves the original two-track disc layout, including the audio track, regenerates the EDC and ECC fields of modified Form 1 sectors, verifies the written bytes on readback and packages a companion BPS1 patch archive (`.zip`) alongside the completed image. If the build fails, the previous completed output is preserved.

See [Build system](BUILD_SYSTEM.md), [Game architecture](GAME_ARCHITECTURE.md) and [Technical validation](VALIDATION.md).
