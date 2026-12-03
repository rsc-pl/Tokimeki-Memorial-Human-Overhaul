# Translation philosophy

The Japanese text is the reference for the English translation. Existing English is useful for comparison, especially where it already expresses the source well. Changes are made to restore meaning, tone, relationships or natural speech. Earlier wording can be retained when it is already faithful and idiomatic.

## Meaning in context

A sentence is part of an exchange. The preceding line may establish who is being discussed, whether an apparently polite answer is a refusal, or why a short reply sounds embarrassed. The English carries those implications through the exchange without spelling out what the characters leave unsaid. In a game with several versions of an encounter, the selected branch and the identity of the speaker are also relevant.

The protagonist's internal thoughts differ from his spoken dialogue. A thought may trail off, contain an unspoken complaint or reveal an attitude that he would not express to the person in front of him. The English retains that distinction, including hesitation, repetition and deliberately unfinished sentences when they carry meaning.

## Natural English

Japanese and English organize information differently. A direct rendering of every clause or idiom can produce an awkward sentence even when all the individual words are correct. English wording follows the intention of the full utterance. Contractions, ordinary English idioms and natural word order are appropriate when they carry the source meaning and suit the character.

For example, the protagonist compares himself with Shiori using the Japanese expression 月とスッポン. The image of the moon and a soft-shelled turtle expresses a considerable disparity between two things. In his opening narration, he is conscious that Shiori seems far beyond his reach. The current English expresses that comparison in everyday speech:

| Japanese excerpt | English excerpt | Record |
| --- | --- | --- |
| 俺と比べて、月とスッポン。 | She's way out of my league. | `prologue.json`, block 0, `0x1b2e4` |

The English conveys his sense that he cannot measure up to Shiori. A joke based on the sounds of a name or a reference to a Japanese tradition may depend on details that cannot be replaced so freely. Substituting an unrelated English joke can change the situation or the information another character responds to.

## Japanese setting

The story takes place in a Japanese high school. The school year, clubs, festivals, relationships between students and familiar forms of address belong to that setting. The English makes these conversations accessible while retaining the customs of the setting.

The project uses Japanese name order and retains meaningful honorifics. An address such as Senpai can be part of a character's identity and relationship with the protagonist. The details are covered in [Character names](CHARACTER_NAMES.md) and [Honorifics and forms of address](HONORIFICS_AND_ADDRESS.md).

## Choices and text constraints

A date conversation can contain multiple responses in one record. Each option has its own meaning, tone and position among the alternatives. Their order and native separators determine how the game associates options with the corresponding reactions. The translation preserves those associations.

The New Year's wish selection is a compact example. The three options remain in their original order, separated by the native `{q}` token:

| Japanese | English | Record |
| --- | --- | --- |
| 学業成就{q}健康祈願{q}恋愛成就 | Grades{q}Health{q}Love | `new_year.json`, block 0, `0x64` |

Dialogue is constrained by the PlayStation text representation. A record can contain dynamic names, explicit line breaks, speaker fields and other controls. The English preserves those controls within the relevant screen and byte limits. The resulting lines are often compact, with the source meaning governing the choice of wording. Punctuation-only pauses and native control records are not ordinary prose requiring an English sentence.

The builder checks native structure and encoded capacity. These checks complement language review, which is concerned with what the text says and how it sounds. See [Text encoding](../technical/TEXT_ENCODING.md) and [Dialogue selection and presentation](../technical/DIALOGUE_SYSTEM.md) for the formats behind these constraints.
