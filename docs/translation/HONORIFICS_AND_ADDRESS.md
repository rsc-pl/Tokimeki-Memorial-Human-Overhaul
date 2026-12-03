# Honorifics and forms of address

Japanese forms of address communicate familiarity, politeness, hierarchy and the distance between people. These relationships are important to Tokimeki Memorial because the player meets the same characters in different situations. The English script retains the relevant Japanese suffixes and school forms of address instead of treating them as interchangeable English titles.

## Honorifics attached to names

The usual spellings attach the suffix to the name with a hyphen: `-san`, `-chan`, `-kun` and `-sama`. The suffix follows the Japanese form of address, including occasions when a character uses a name without one. Familiarity and distance can change over the course of the story.

The following excerpts show several distinct forms in the current text:

| Japanese | English | Record |
| --- | --- | --- |
| 片桐さん | Katagiri-san | `ayako_events.json`, block 0, `0x1ca8` |
| 藤崎詩織ちゃん | Fujisaki Shiori-chan | `prologue.json`, block 0, `0x1b5d4` |
| 好雄君 | Yoshio-kun | `christmas.json`, block 0, `0x1ec` |
| レイ様 | Rei-sama | `ending.json`, block 0, `0x78f0` |

These suffixes have different functions. `-san` is a common respectful address, `-chan` can express familiarity or affection, `-kun` has its own conventions among classmates and acquaintances, and `-sama` expresses a heightened degree of respect or deference. The scene determines the precise nuance. A suffix alone does not establish a romantic relationship or an exact level of intimacy.

## School relationships

Senpai refers to someone senior within a school, club or comparable relationship. In direct address it is capitalized as `Senpai` in the English script. In a general reference it can be lowercase. Replacing it with an invented nickname or an English title can erase the school relationship being expressed.

| Japanese | English | Record |
| --- | --- | --- |
| これから、よろしくね。 先輩。 | Nice to meet you, Senpai. | `meetings.json`, block 0, `0x7a80` |

Yumi calls her older brother Yoshio *Onii-chan* (お兄ちゃん), as in the festival conversation at `festival_yumi.json`, block 0, `0x37bc`, when she asks what he is whispering about.

When talking about Yoshio rather than addressing him, Yumi may instead say *my older brother*. In `yumi_events.json`, block 0, `0xac`, she tells the protagonist to forget about her brother and suggests going to the roof.

## Names selected during play

The script uses placeholders for values supplied by the game. `{p}` is the family name, `{m}` the given name, `{F}` the combined name, `{P}` a selected form of address and `{G}` a character name supplied by the scene. The distinction between upper- and lowercase letters is significant.

A placeholder may already represent a form of address prepared by the game. The English retains the native token and distinguishes a suffix already supplied by the game from one present in the surrounding Japanese text. Otherwise a single honorific could appear twice. The exact expansions and how the renderer joins them are covered in [Dialogue selection and presentation](../technical/DIALOGUE_SYSTEM.md).

The same applies to a known person's name in a speaker label. The source may select a contextual description instead, and using the full name there could reveal an identity prematurely.

## Translation and presentation

A space that appears between an encoded name and its suffix is a presentation issue when it comes from the game's pair padding. The intended form of address remains the same in the translation data. The renderer and bounded name-joining paths handle that distinction separately from the English text. See [Text encoding](../technical/TEXT_ENCODING.md) for the pair representation.
