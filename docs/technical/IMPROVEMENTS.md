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

The editable fields use these same compact glyphs, while the confirmation screen displays the complete romanized surname, given name and nickname. The confirmation adapter also handles a nickname containing the original full-width blank, which becomes a space in English. Fujisaki Shiori's fixed name is drawn from the translated name data rather than squeezed into the original short literal fields. The Latin keyboard preview and name confirmation have been observed in gameplay; the explicit blank conversion has been checked through native CPU execution.

The name shown in the opening scene is prepared separately from the input grid. The fixed-name confirmation, the protagonist's opening narration, Shiori's introduction and the subsequent scrolling dialogue have their own presentation adjustments. The existing Japanese profile input and the original selection logic remain intact.

See [Name entry and opening-scene presentation](NAME_ENTRY_SYSTEM.md).

## Player names in dialogue and menus

The player's chosen names are stored as Japanese kana in the original save format. A three-kana name can expand to nine Latin letters, which exceeds the capacity of an original eight-byte working field. Human Overhaul relocates the relevant display fields and converts the selected form of address when preparing the text. The original surname, given name and nickname remain independent.

The original relationship system continues to decide whether a character uses a surname, given name or nickname, and which suffix accompanies it. The English display supports the resulting forms in the implemented consumers, including selected DATE and GEKO paths and Christmas dialogue. The exam ranking and commentary use separate full-name and surname presentations. The surname also has dedicated adapters for post-date activity narration and a third-year school branch. The ranking, exam commentary and sampled post-date display have been checked in gameplay. The Christmas and third-year adapters have native execution coverage. The ordinary activity screen also displays the romanized surname. Additional native paths prepare the surname for the answering-machine prompt and festival activity narration.

The save and load interfaces have separate adapters for the longer five-kana nickname field. This gives the nickname room to expand independently of the three-kana surname and given name. The corrected load-menu nickname has been checked in gameplay. The battle HP/status display in the RPG minigame also has its own surname adapter, covering the direct and cached name sources. A gameplay sample confirmed the Latin surname in the status row.

See [Player names and character-name storage](PLAYER_NAMES.md).

## Dialogue layout and spacing

The original dialogue layout assumes short Japanese speaker names. Longer Latin labels need additional room, particularly when a name and the opening line share the same horizontal area. The ordinary speaker routines now derive their placement from the actual encoded name length. Scene-specific paths that bypass those routines have their own adapters. These include cultural festival dialogue, club activities, visits to a sick character, school trips, endings and selected date dialogue. Some of these scenes copy their labels into a separate native buffer. The adapters connect those scene-local sources to the expanded renderer, including contextual descriptions for characters who have yet to introduce themselves.

The opening scene has an additional scrolling problem: the speaker label stays in place while later lines move upwards. The correction maintains clearance from Fujisaki's label as the dialogue scrolls. This has been confirmed in gameplay. A separate school-trip adapter prepares the protagonist's surname for the narration and fixes its placement, also checked in gameplay. Sampled dialogue during a double date with Fujisaki has likewise shown the corrected spacing.

Telephone dialogue uses separate name preparation and text layout. The local assembler now aligns newline controls after substituting dynamic address forms, allowing the multiline wrapper to recognize them. This has been confirmed in calls involving Fujisaki and Kisaragi. Nameplate placement is handled separately from the player-speaker layout. The answering machine has a separate surname source and recorded-message layout. A missed-date call and Valentine dialogue use coordinated nameplate and body coordinates instead of a single global adjustment.

The pair-font joins also handle selected redundant blanks before punctuation or a suffix, such as a gap between a name and a period or between a surname and *-kun*. A full-name introduction with the corrected period spacing has been observed in gameplay. The park name join has native execution coverage. Telephone ratings and rumors also have a local join for *-san*.

A targeted alignment correction covers 41 cultural festival cells in 12 banks, including cases where a pair-font space before a dynamic name can affect its position. These selected changes have been checked through native CPU execution. Additional punctuation adjustments handle both resident parser branches and the lowercase surname token in the Yoshio telephone introduction. The native dialogue controls, branch selection and record structure are retained.

See [Dialogue selection and presentation](DIALOGUE_SYSTEM.md) and [Text encoding](TEXT_ENCODING.md).

## Subtitles during the endings

The earlier patch left the voiced confession dialogue without visible English subtitles and the ending song in Japanese, as described in its README (<https://raw.githubusercontent.com/gothamor/tokimeki-memorial-english-patch/25c023c960d15269b2b3feda19dd2517d5bba9e2/README.md>). The game has an existing text queue for voiced confession dialogue, but the original visibility routine can hide that text unless a controller button is held. The modified ending overlay keeps the native text visible without requiring that input. The voice playback, text reveal and scene progression still use the original game routines. Automatic visibility has been observed in Tatebayashi Miharu's ending.

The heroine's pink text also has a configurable black outline. The supplied setting draws four copies around each foreground glyph instead of relying on the original diagonal shadow alone. The extra copies improve contrast against the ending artwork, while the protagonist's white text keeps its original presentation. The renderer checks available packet capacity before adding the extra copies. The four-direction outline has been checked in gameplay.

The lyrics displayed during the bad ending use a separate fixed-string table. The translated lines fit the original slots and use the native centring and display logic. English lyrics have been observed during the song.

See [Ending subtitles](ENDING_SUBTITLES.md) and [Text rendering](TEXT_RENDERING.md).

## Building the translated game

The earlier patch was built with Python. The normal build now uses Go for the entire composition and disc-writing path, including the text encoder, graphics patching, pointer relocation, MIPS assembly and the name-display routines. A terminal interface provides disc selection, the normal build workflow and progress with a scrollable log, and its launcher recompiles the executable when the public source or compiler environment changes. The build reads the original disc, translation data and display settings as separate inputs.

The builder checks the original file identities and patch boundaries before combining the dialogue, graphic and executable changes. It preserves the original two-track disc layout, including the audio track, and regenerates the EDC and ECC fields of modified Form 1 sectors. The written bytes are read back and checked before the completed image is published. If the build fails, the previous completed output is preserved.

See [Build system](BUILD_SYSTEM.md), [Game architecture](GAME_ARCHITECTURE.md) and [Technical validation](VALIDATION.md).
