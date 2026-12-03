# Editorial workflow

Translation and technical composition have separate roles. The English text lives in `translation/`; the build tools read those records and construct the modified game files. Language changes are made in the translation data, while native pointer placement, name expansion and text presentation belong to the technical implementation.

## Reading the Japanese

The Japanese dialogue provides the basis for revisions to the English script. The meaning of a line often depends on the preceding conversation, the relationship between the characters and the particular version of an encounter. In a choice record, the other responses and the characters' replies provide additional context.

Earlier English is useful for comparison. Where it already conveys the source accurately and naturally, there is no benefit in changing it for its own sake. Other passages call for a different expression, a restoration of omitted information or a correction of the speaker's tone. [Translation examples](TRANSLATION_EXAMPLES.md) illustrates several such cases.

The surrounding exchange also matters when judging English fluency. A deliberately unfinished sentence can convey hesitation more accurately than a complete statement, while a literal rendering of a Japanese idiom can give an English reader the wrong impression. Reading the dialogue as an exchange helps distinguish these cases.

## Working with the translation records

Dialogue records identify the original game file, the block's address base, and the original offset of each string. The `original` field retains the Japanese text; the `text` field supplies the English replacement. This makes it possible to review the two versions together and associate an editorial decision with the correct native string. Identical English text at different offsets can have different Japanese sources or scene contexts.

The records also contain native controls in readable notation, including line breaks, speaker markers, dynamic names and choice separators. Ordinary English replacements preserve the original control structure and the order of choices. Changes to the native layout require separate technical evidence. See [Dialogue selection and presentation](../technical/DIALOGUE_SYSTEM.md).

## Length and presentation

The available space affects English phrasing. Dynamic names may leave little room for the rest of a line. Fixed fields have a specific encoded byte capacity, and movable dialogue shares space with the other strings in its bank. The emphasis is on compact wording that retains the substance of the original. A correctly translated string that displays incorrectly, on the other hand, may require a renderer fix.

The builder verifies original bytes, native structure, line and choice width, storage capacity and pointer placement. It rejects a record or block that cannot be safely composed rather than silently truncating the English. Language review covers matters the builder cannot judge, such as the meaning of an idiom, an honorific or a character's emotional response. See [Text encoding and storage](../technical/TEXT_ENCODING.md) and [Validation](../technical/VALIDATION.md).

## Consistency across scenes

Names and terms are considered in their individual contexts. A character can use a surname in one scene and a given name in another, and a short label may have less space than spoken dialogue. See [Character names](CHARACTER_NAMES.md) and [Honorifics and forms of address](HONORIFICS_AND_ADDRESS.md).

The offsets in the translation files identify the particular records involved in an editorial change. Gameplay checks complement this record-level review by revealing presentation issues that are not apparent in the text files. A defect in the renderer is treated separately from the wording of the translation.
