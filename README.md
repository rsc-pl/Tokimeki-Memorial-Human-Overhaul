![Tokimeki Memorial gameplay screenshot](internal/screens/Tokimeki-Memorial-004.jpg)
# Tokimeki Memorial: Human Overhaul

An English fan translation and technical restoration of **Tokimeki Memorial: Forever with You** for PlayStation and **Tokimeki Memorial: Forever with You Emotional** for Nintendo Switch.

| | |
|-|-|
|![Tokimeki Memorial gameplay screenshot](internal/screens/Tokimeki-Memorial-033.jpg)|![Tokimeki Memorial gameplay screenshot](internal/screens/Tokimeki-Memorial-027.jpg)|



## About Tokimeki Memorial

Konami released the first *Tokimeki Memorial* for the PC Engine on May 27, 1994. The PlayStation version, subtitled *Forever with You*, followed on October 13, 1995. It became one of the best-known dating simulations of the 1990s and the starting point of a series that grew to include sequels, spin-offs, character songs and anime. In 2025, more than thirty years after the original game, Konami released *Tokimeki Memorial: Forever with You Emotional* for Nintendo Switch.

The game takes place at Kirameki High School from April 1995 to March 1998. You begin by entering your name, nickname, birthday and blood type, and then start your first year of high school. Fujisaki Shiori, your childhood friend and next-door neighbor, is attending the same school. She is popular, intelligent and good at sports, and quite a few of the boys at school have their eyes on her.

There is an old tree on the school grounds. According to the school's legend, a couple brought together by a girl's confession beneath that tree on graduation day will be happy forever.

Part of the fun of Tokimeki Memorial is seeing how differently those three years can turn out. You plan your weeks, study, train, join a club, arrange dates over the phone and try to keep up with the girls you meet. The school calendar takes you through exams, sports days, cultural festivals, summer holidays and school trips. Meeting somebody new can depend on the activities you have been doing, and neglecting a relationship can eventually affect how other girls feel about you as well.

Among the more amusing surprises are playable festival and sports-day minigames and even an RPG battle sequence. Saotome Yoshio, whom you meet at the entrance ceremony, can give you information about the girls and help you decide where to take them on a date. The cast has its own interests, habits and ways of speaking. A playthrough spent at the sports club can turn out quite differently from one spent studying or going out on dates.

For more about the original game and the series, see Konami's Tokimeki Memorial portal (<https://www.konami.com/games/tokimeki/about/index.html>). The Switch edition has its own official site (<https://www.konami.com/games/tokimeki/1r/>).

| | |
|-|-|
|![Tokimeki Memorial gameplay screenshot](internal/screens/Tokimeki-Memorial-034.jpg)|![Tokimeki Memorial gameplay screenshot](internal/screens/Tokimeki-Memorial-028.jpg)|
|![Tokimeki Memorial gameplay screenshot](internal/screens/Tokimeki-Memorial-026.jpg)|![Tokimeki Memorial gameplay screenshot](internal/screens/Tokimeki-Memorial-024.jpg)|

## About Human Overhaul

This project grew out of gothamor's English patch (<https://github.com/gothamor/tokimeki-memorial-english-patch>). That patch laid the groundwork for playing the PlayStation game in English, including an English font, repacked dialogue and translated graphics. It also provided a starting point for the translation itself.

There was still a great deal of work left on both the English script and the game code. Some text was overly literal, some lines needed to be translated again, and the original game's name system had been simplified to fit the available space. The player still entered Japanese kana, those names remained Japanese in the English dialogue, and many character surnames were replaced with given names. The native *-chan* and *-san* suffixes were removed from the relevant character-name strings. The voiced confessions, karaoke lyrics and several minigame screens also needed attention.

This translation brings the English script closer to the Japanese while extending both the PlayStation and Nintendo Switch editions to accommodate the English text cleanly. Both editions share the same English script, naming conventions, character voices and editorial guidelines, with platform-specific technical work tailored to each engine.

| | |
|-|-|
|![Tokimeki Memorial gameplay screenshot](internal/screens/Tokimeki-Memorial-025.jpg)|![Tokimeki Memorial gameplay screenshot](internal/screens/Tokimeki-Memorial-022.jpg)|
|![Tokimeki Memorial gameplay screenshot](internal/screens/Tokimeki-Memorial-021.jpg)|![Tokimeki Memorial gameplay screenshot](internal/screens/Tokimeki-Memorial-020.jpg)|

## The English translation (shared across PlayStation and Switch)

The Japanese script is the basis for the translation on both platforms. Because *Tokimeki Memorial: Forever with You Emotional* preserves nearly the entire PlayStation script verbatim, almost all dialogue, narration, event text, karaoke lyrics, minigame rules and character profiles are shared directly between the PlayStation and Nintendo Switch builds. A small Switch-specific layer adds only the lines, menus and documentation unique to the 2025 release.

A great deal of the earlier English needed revision, from stiff literal phrasing to lines that changed the meaning of the original. Existing lines that already read naturally and convey the Japanese have been retained. Names follow Japanese order, with the surname before the given name (such as Fujisaki Shiori and Saotome Yoshio), and the English keeps the cultural references and forms of address used in the original.

Tokimeki Memorial is particularly dependent on the way people address one another. A surname, a given name and a nickname can have quite different implications. The game itself selects different forms according to the character and the relationship, and the English text retains those distinctions. Yumi, for example, has her own familiar way of addressing her older brother.

On PlayStation, English dialogue still has tight screen limits to work with. An ordinary line fits about 28 Latin characters, including spaces, punctuation and room for names inserted by the game at runtime. Although the patch adds extra lines and storage room for many event, date, festival, holiday, school-trip and club scenes, a long name can still take up almost half a line, which is why some English lines stay deliberately concise.

A few examples from the earlier English patch show the kinds of changes made during the review:

| Earlier patch | Human Overhaul |
| --- | --- |
| A true genius must have a heart that can enjoy art. | A true genius must know how to appreciate art. |
| What are you made of? | What's wrong with you? |

Himoo is talking about appreciating art in the first example. In the second, she is reproaching the protagonist for being frightened by a ride she considers dull.

The [translation documentation](docs/translation/README.md) covers character voices, names, cultural references and the restrictions imposed by the game. The [translation examples](docs/translation/TRANSLATION_EXAMPLES.md) include the corresponding Japanese lines and further comparisons.

| | |
|-|-|
|![Tokimeki Memorial gameplay screenshot](internal/screens/Tokimeki-Memorial-031.jpg)|![Tokimeki Memorial gameplay screenshot](internal/screens/Tokimeki-Memorial-012.jpg)|
|![Tokimeki Memorial gameplay screenshot](internal/screens/Tokimeki-Memorial-029.jpg)|![Tokimeki Memorial gameplay screenshot](internal/screens/Tokimeki-Memorial-030.jpg)|

## PlayStation technical improvements

### Restored character names and honorifics

The earlier patch used short given names in place of Japanese surnames, abbreviated full names in the game's lists, and blanked the native `ちゃん` and `さん` strings. For example, Shiori and Mio appeared in places where the Japanese used Fujisaki and Kisaragi.

The game now has expanded storage for character names, updated name pointers and larger presentation buffers. Surnames such as Fujisaki and Tatebayashi can appear where the Japanese uses them, and the native name routines can append honorifics according to the relationship. Speaker placement has been adjusted to accommodate longer labels without replacing them with shorter given names. Compact interface lists still use abbreviations where needed.

| | |
|-|-|
|![Tokimeki Memorial gameplay screenshot](internal/screens/Tokimeki-Memorial-015.jpg)|![Tokimeki Memorial gameplay screenshot](internal/screens/Tokimeki-Memorial-018.jpg)|
|![Tokimeki Memorial gameplay screenshot](internal/screens/Tokimeki-Memorial-016.jpg)|![Tokimeki Memorial gameplay screenshot](internal/screens/Tokimeki-Memorial-017.jpg)|

### Latin name entry and dynamic player names

The original Japanese name-entry grid has been given Latin syllable labels. All 162 selectable kana cells remain available, including small kana and the blank cell. Longer syllables such as SHI and TSU fit into the existing layout. The game continues to store the original input in its save format, while the preview, confirmation screen and supported dialogue and menu paths display the romanized names.

The name system now has dedicated handling for the player's surname, given name and nickname. Three kana can expand to nine Latin letters, so the corresponding working fields have been enlarged rather than limiting the names to a few characters. Name-display work also covers exam rankings, activity narration, telephone dialogue, the save/load interface and the RPG battle status display.

| | |
|-|-|
|![Tokimeki Memorial gameplay screenshot](internal/screens/Tokimeki-Memorial-006.jpg)|![Tokimeki Memorial gameplay screenshot](internal/screens/Tokimeki-Memorial-007.jpg)|
|![Tokimeki Memorial gameplay screenshot](internal/screens/Tokimeki-Memorial-005.jpg)|![Tokimeki Memorial gameplay screenshot](internal/screens/Tokimeki-Memorial-001.jpg)|

### Dialogue, graphics, minigames and karaoke

Longer speaker names and English letter pairs created problems in a number of places that needed their own fixes. These include the scrolling introduction of Fujisaki Shiori, ordinary speaker labels, phone calls, the school trip, double dates, cultural festival dialogue and selected holiday scenes. There are separate corrections for spaces that appeared before a name's honorific or punctuation and for line breaks that were not recognized after a name was inserted.

Additional PlayStation graphics and minigame resources have also been translated:

- **Title screen**: the main logo has been redrawn in English (*Tokimeki Memorial*) and converted natively to the game's PlayStation palette during the build, with a small version badge rendered from `version.txt`.
- **Town News (*Memorial Spot*)**: issue headers (`Debut`, `Mar-May`, `Jun-Aug`, `Sep-Nov`, `Dec-Feb`), date separators and stadium sport labels (`Wrstl`, `Bsbl`) complement the translated headline banners.
- **Summer Festival & *Force Gear* minigames**: translated Shooting Gallery instructions and `FINISH!` banner, Goldfish Scooping instructions and results card, and *Force Gear* tutorial and control screens with PlayStation button terminology.
- **Karaoke Box lyrics**: all four timed songs (*Futari no Toki*, *Love in Moderation*, *Ballad of Wimpy Men* and *Tokimeki*) are translated using the native pair font.

### Ending subtitles and song lyrics

The heroines' voiced confessions have automatic English subtitles. These use the game's existing text and voice progression, so there is no need to hold a controller button to see the text. The pink heroine text also has a configurable black outline for better contrast against the ending artwork. The protagonist's white text keeps its original appearance. The lyrics displayed in the bad ending have been translated as well.

A more detailed account of these changes, including their verification, is available in [Technical improvements](docs/technical/IMPROVEMENTS.md).

| | |
|-|-|
|![Tokimeki Memorial gameplay screenshot](internal/screens/Tokimeki-Memorial-002.jpg)|![Tokimeki Memorial gameplay screenshot](internal/screens/Tokimeki-Memorial-003.jpg)|

## Nintendo Switch: Forever with You Emotional

This mod also supports the 2025 Nintendo Switch remaster, **Tokimeki Memorial: Forever with You Emotional** (Title ID `01005F201D534000`, update **v1.1.0**), built as a non-destructive **LayeredFS** RomFS and **ExeFS `.pchtxt`** patch.

| | |
|-|-|
|![Tokimeki Memorial Emotional Switch gameplay screenshot](internal/screens/Tokimeki-Memorial-Emotional-Switch-001.jpg)|![Tokimeki Memorial Emotional Switch gameplay screenshot](internal/screens/Tokimeki-Memorial-Emotional-Switch-002.jpg)|
|![Tokimeki Memorial Emotional Switch gameplay screenshot](internal/screens/Tokimeki-Memorial-Emotional-Switch-003.jpg)|![Tokimeki Memorial Emotional Switch gameplay screenshot](internal/screens/Tokimeki-Memorial-Emotional-Switch-004.jpg)|
|![Tokimeki Memorial Emotional Switch gameplay screenshot](internal/screens/Tokimeki-Memorial-Emotional-Switch-005.jpg)|![Tokimeki Memorial Emotional Switch gameplay screenshot](internal/screens/Tokimeki-Memorial-Emotional-Switch-006.jpg)|
|![Tokimeki Memorial Emotional Switch gameplay screenshot](internal/screens/Tokimeki-Memorial-Emotional-Switch-007.jpg)|![Tokimeki Memorial Emotional Switch gameplay screenshot](internal/screens/Tokimeki-Memorial-Emotional-Switch-008.jpg)|

### What is shared with PlayStation

- **Script and dialogue**: over 60,500 event lines are resolved directly from the PlayStation English translation corpus, keeping both versions synchronized as the script improves.
- **Names, honorifics and tone**: the same Japanese name order (`Family Given`), restored surnames and honorifics (`-san`, `-chan`, `-kun`), character voices and cultural references apply throughout.
- **Karaoke and minigames**: the four Karaoke Box songs, Sports Day cards, Summer Festival cards, *Force Gear* screens and *Memorial Spot* magazine headers match the PlayStation translation while adapting button prompts to Nintendo Switch controls (`A`, `B`, `L`, `ZL`, `R`, `ZR`).

### What is specific to the Switch edition

- **Dual Classic and HD modes**: both visual styles are translated, including HD and Classic title logos (with a version badge rendered from `version.txt`), HUD stat panels, weekday labels, save/load cards, name-entry UI and RPG battle labels.
- **Proportional English fonts**: the Classic bitmap font (`PSFont`) uses adjusted variable-width glyph advances, and the HD TrueType font (`DF-HeiSeiMaruGothic-W4`) remaps fullwidth Latin glyphs to crisp halfwidth metrics so English dialogue reads cleanly without wide gaps.
- **Switch-exclusive text and in-game manual**: Switch-only event lines, templates, system menus, option descriptions, Deluxe Edition bonus labels, legal notices, the startup warning screen and all 12 pages of the in-game digital manual are translated from editable JSON files under `translation/switch/`.
- **Native 8-character Latin name entry**: an ExeFS `.pchtxt` patch expands player surname, given name and nickname limits from `3/3/5` to `8/8/8` characters, adds an English ASCII keyboard page alongside Kana, and works with the Switch software keyboard.
- **Dialogue presentation and pacing**: speaker names are styled in warm gold (`#FFE878`) with an automatic `:` separator (`Fujisaki:`, `Tatebayashi:` and dynamic player surnames) so speaker labels stand out cleanly from dialogue text, typewriter speeds are tuned for English text length, and profile/phone/exam names use proper `Family First` or `Family F.` spacing.
- **EVS (Emotional Voice System)**: the Japanese EVS pronunciation tables are left untouched so the voice synthesis system remains intact for Japanese input, while Latin player names display cleanly across dialogue and menus.

| | |
|-|-|
|![Tokimeki Memorial Emotional Switch gameplay screenshot](internal/screens/Tokimeki-Memorial-Emotional-Switch-009.jpg)|![Tokimeki Memorial Emotional Switch gameplay screenshot](internal/screens/Tokimeki-Memorial-Emotional-Switch-010.jpg)|
|![Tokimeki Memorial Emotional Switch gameplay screenshot](internal/screens/Tokimeki-Memorial-Emotional-Switch-011.jpg)|![Tokimeki Memorial Emotional Switch gameplay screenshot](internal/screens/Tokimeki-Memorial-Emotional-Switch-012.jpg)|
|![Tokimeki Memorial Emotional Switch gameplay screenshot](internal/screens/Tokimeki-Memorial-Emotional-Switch-013.jpg)|![Tokimeki Memorial Emotional Switch gameplay screenshot](internal/screens/Tokimeki-Memorial-Emotional-Switch-014.jpg)|
|![Tokimeki Memorial Emotional Switch gameplay screenshot](internal/screens/Tokimeki-Memorial-Emotional-Switch-015.jpg)|![Tokimeki Memorial Emotional Switch gameplay screenshot](internal/screens/Tokimeki-Memorial-Emotional-Switch-016.jpg)|

## Current state

The project is still in active development, and both the PlayStation and Nintendo Switch patches are playable for testing. The translation continues to be refined and improved alongside ongoing technical work. Core gameplay paths, name entry, exam results, telephone and date dialogue, minigames, karaoke lyrics and endings have been verified in gameplay. Because Tokimeki Memorial is large and contains many random and conditional events, some less common scenes, name combinations or screen elements may still show occasional Japanese text or layout issues. If you run into one, a screenshot with the platform, in-game date and event is particularly useful.

## Building the game

### PlayStation (`SLPM-86053`)

The supported input is the Japanese **PlayStation the Best** release of *Tokimeki Memorial: Forever with You*, serial **SLPM-86053**, in two-track BIN/CUE format. This patch targets that disc only; it is not compatible with the original 1995 PlayStation pressing.

The builder is written in Go. It reads the original disc and the English translation, integrates the executable changes and produces a separate English disc image alongside a distributable BPS patch archive (`.zip` with `README.txt` and SHA-256 checksums for applying the patch to Track 1). The original image is left untouched, and the audio track is carried over unchanged. Changes to the data track are checked before the completed image is published.

From the project directory on Linux, open the terminal interface with:

```bash
./tokimemo
```

The launcher requires Go and recompiles the builder when the source changes. Select your original CUE file in the interface and build an English copy, then open the resulting CUE in your PlayStation emulator. The original Japanese-style controls use Circle to confirm and Cross to cancel.

### Nintendo Switch (`01005F201D534000`, v1.1.0)

The Switch builder targets an extracted RomFS of *Tokimeki Memorial: Forever with You Emotional* updated to **v1.1.0** (matching NSO build ID `C6F93A0524E9705C2C26612A4B743064`). It combines the shared PlayStation script with `translation/switch/`, `graphics/switch/` and `patches/switch/v1.1.0.pchtxt` to output a ready-to-use LayeredFS `romfs/` and `exefs/` directory tree:

```bash
./tokimemo switch-validate
./tokimemo switch-build --verify=true
```

See the [build system documentation](docs/technical/BUILD_SYSTEM.md) for input paths, composition, verification and packaging options for both platforms.

## Documentation

- [Translation documentation](docs/translation/README.md)
- [Translation examples](docs/translation/TRANSLATION_EXAMPLES.md)
- [Technical improvements](docs/technical/IMPROVEMENTS.md)
- [Technical documentation](docs/technical/README.md)
- [Build system](docs/technical/BUILD_SYSTEM.md)

## Credits

- **gothamor**: the earlier English patch (<https://github.com/gothamor/tokimeki-memorial-english-patch>), including its English font, translation data and technical foundation.
- **tetracorp**: Exploring Tokimeki Memorial (<https://tetracorp.github.io/tokimeki-memorial/>), a reverse-engineering reference for the PlayStation game.
- **Konami**: the original game and the Tokimeki Memorial series.

**Translation:** kyuubo, rsc-pl
**Check, toolchain, hacking, graphics editing:** rsc-pl
**Additional TL check:** Mblack

This is an unofficial fan project and is not affiliated with Konami. The repository provides translation data and tools; a copy of the supported original game is required to build either English version.
