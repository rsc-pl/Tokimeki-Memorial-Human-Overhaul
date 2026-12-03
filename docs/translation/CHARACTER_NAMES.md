# Character names

The English script uses Japanese name order: family name followed by given name. In dialogue, the form of the name depends on what the character actually says. A surname, a given name and a full name are distinct choices, even when they refer to the same person.

## Established spellings

The following names are used in the English script. The full spellings have been checked against occurrences in the dialogue, rather than reconstructed by expanding abbreviated interface labels. The Japanese names are listed without added spaces.

| Japanese | English |
| --- | --- |
| 藤崎詩織 | Fujisaki Shiori |
| 如月未緒 | Kisaragi Mio |
| 紐緒結奈 | Himoo Yuina |
| 片桐彩子 | Katagiri Ayako |
| 虹野沙希 | Nijino Saki |
| 古式ゆかり | Koshiki Yukari |
| 清川望 | Kiyokawa Nozomi |
| 鏡魅羅 | Kagami Mira |
| 朝日奈夕子 | Asahina Yuko |
| 美樹原愛 | Mikihara Megumi |
| 早乙女優美 | Saotome Yumi |
| 館林見晴 | Tatebayashi Miharu |
| 伊集院レイ | Ijuin Rei |
| 早乙女好雄 | Saotome Yoshio |
| 外井雪之丞 | Sotoi Yukinojo |

In 美樹原愛, the given name 愛 is read Megumi, although Ai is another possible reading of the same character. The spellings Himoo, Ijuin, Yuko and Yukinojo are established forms used throughout the script. Romanization generally follows waapuro conventions without macrons, with these established name spellings taking precedence over a uniform treatment of long vowels.

## Names in dialogue

An introduction often gives both names. Saotome Yoshio introduces himself in the opening scene with 俺、早乙女好雄。 The English begins *I'm Saotome Yoshio.* Later, other students may refer to him simply as Yoshio or Yoshio-kun. These shorter forms reflect how the students address him once they know him.

Saotome Yoshio and Saotome Yumi share a family name. The script keeps their individual given names and the source form of address when distinguishing them. For the protagonist, the name selected by the player is supplied through the game's own controls. The English retains those controls, so the protagonist is referred to by the name the player actually entered.

## Interface labels and dialogue names

The compact list in `character_names.json` contains abbreviated forms of some names because it occupies a limited region of the executable. For example, the full names Fujisaki Shiori and Tatebayashi Miharu appear there as `Fujisaki S.` and `Tatebayashi M.`. Kagami Mira fits without abbreviation. The abbreviated table is an interface representation, not a second naming convention for prose.

The game also has shorter name fields for speaker labels. Their contents depend on the scene; a speaker who has not yet been identified may be described without a name. The English label preserves the distinction between an identified character and an anonymous speaker. See [Player names](../technical/PLAYER_NAMES.md) and [Speaker labels](../technical/DIALOGUE_SYSTEM.md) for the distinction between the game's storage fields and its displayed names.

## Consistency

Name consistency concerns the identity and reading of each character, rather than uniform spelling across every kind of reference. A full name in an introduction can coexist with a surname in a speaker label and a given name in a conversation. The interface abbreviations and the honorifics found in dialogue serve their own purposes.

See [Honorifics and forms of address](HONORIFICS_AND_ADDRESS.md) for the conventions that apply when characters refer to one another.
