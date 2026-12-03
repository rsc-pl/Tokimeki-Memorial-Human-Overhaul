# Translation documentation

Tokimeki Memorial: Human Overhaul revises the English script with the Japanese game as its reference. The translation retains the setting, character relationships and speech patterns while aiming for natural English within the game's text system.

## Text limits

Tokimeki Memorial places strict limits on both the length of an individual line and the amount of text that can be stored in a complete dialogue block. The ordinary dialogue planner allows 28 width units per line or choice. For plain Latin text this is roughly 28 characters, including spaces and punctuation. Encoded padding and dynamic names also consume space. For example, the ordinary width check reserves 12 units for the player's selected form of address, leaving about 16 for the rest of that line. The actual space available on screen depends on the text renderer and the type of dialogue.

Ordinary dialogue has to fit the original line and choice structure. If the Japanese record contains a speaker marker, such as `{>label}`, the English must include the corresponding marker type as well. The name inside it can be translated. Dynamic name placeholders such as `{P}` or `{F}` are also required wherever they occur in the Japanese, even if a shorter English sentence would otherwise omit the name. Choice separators are likewise part of the native structure. A two-line speech cannot simply be turned into three lines, and even two lines within the 28-unit allowance may exceed the original storage capacity. Text in a fixed slot must fit its byte capacity, including the terminator. Relocatable dialogue shares the original bank's storage with other records; even a line that fits the screen may make its bank too large. Adding a line or increasing the size of an entire dialogue bank is therefore not a general solution.

These restrictions explain why some English lines are unusually short, particularly where a mandatory name leaves little room for the rest of the sentence. Compact wording and contractions leave room for the original meaning and tone within the available space. See [Text encoding and storage](../technical/TEXT_ENCODING.md) and [Dialogue selection and presentation](../technical/DIALOGUE_SYSTEM.md) for the technical details.

## Contents

- [Translation philosophy](TRANSLATION_PHILOSOPHY.md): meaning, context, natural English and native text constraints.
- [Character names](CHARACTER_NAMES.md): Japanese name order, established spellings and compact interface labels.
- [Honorifics and forms of address](HONORIFICS_AND_ADDRESS.md): relationships, dynamic player names and forms of address used in dialogue.
- [Character voices](CHARACTER_VOICES.md): speech patterns and Katagiri Ayako's use of both English and Japanese.
- [Cultural references](CULTURAL_REFERENCES.md): school life, holidays, clothing, food and customs.
- [Translation examples](TRANSLATION_EXAMPLES.md): comparisons of the Japanese dialogue, the earlier English patch and the Human Overhaul translation.
- [Editorial workflow](EDITORIAL_WORKFLOW.md): source review, language decisions and presentation checks.

Examples in these chapters are excerpts from the translation data. Line breaks are shown as ordinary spaces in comparison tables. The examples identify the JSON filename, zero-based dialogue block and original file offset. The offset belongs to the underlying game file, not to the JSON text.

[Return to the documentation index](../README.md).
