# Technical documentation

This section describes the structure of the PlayStation release of Tokimeki Memorial: Forever with You, the changes made to support the English translation, and the shared Go build system that also packages the Nintendo Switch LayeredFS patch for Tokimeki Memorial: Forever with You Emotional. Unless noted otherwise, executable addresses, file offsets and disc layouts refer to the Japanese PlayStation the Best edition (`SLPM_86.053`). The project builds on gothamor's original English patch, including its text encoding, graphics work and reverse engineering.

Technical development is ongoing, and not all game systems have been fully adapted yet.

## Contents

| Document | Subject |
| --- | --- |
| [Technical improvements](IMPROVEMENTS.md) | Player-facing fixes for PlayStation and Switch, plus the rewritten build tools |
| [Game architecture](GAME_ARCHITECTURE.md) | Disc organization, resident executable, scene overlays and integrity checks |
| [Text encoding](TEXT_ENCODING.md) | Shift-JIS, English pair glyphs, script controls and string placement |
| [Dialogue selection and presentation](DIALOGUE_SYSTEM.md) | Bank selection, dynamic fields, speaker placement and multiline text |
| [Player names](PLAYER_NAMES.md) | Saved kana, relocated fields, name conversion and character-name tables |
| [Name entry](NAME_ENTRY_SYSTEM.md) | Keyboard, editable fields, confirmation and opening-scene presentation |
| [Text rendering](TEXT_RENDERING.md) | Glyph lookup, sprite placement, palettes and packet allocation |
| [Graphics](GRAPHICS.md) | Indexed bitmap resources, pixel addressing and replacement |
| [Ending subtitles](ENDING_SUBTITLES.md) | Voiced dialogue, automatic visibility, configurable outlines and the bad-ending song |
| [Build system](BUILD_SYSTEM.md) | Go implementation, PlayStation disc writing and Switch LayeredFS/ExeFS packaging |
| [Technical validation](VALIDATION.md) | Source identity, code checks, file checksums and sector verification |

[Return to the documentation index](../README.md).
