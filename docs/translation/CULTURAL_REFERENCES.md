# Cultural references

Tokimeki Memorial takes place in a Japanese high school. Its school calendar and customs give context to many encounters. Familiar English descriptions can make these references understandable, but replacing the actual custom with one from another country can change what the characters are doing.

## The school year

School festivals, sports days and school trips are recurring parts of the setting. The script translates 体育祭 as *sports day*, and 修学旅行 as *school trip*. 文化祭 is the school cultural festival, where students and clubs put on activities and displays. The English uses the surrounding conversation to establish which event is taking place.

| Japanese | English | Record |
| --- | --- | --- |
| こうして、 文化祭は、終了した。 | And so, the festival was over. | `festival_yuina.json`, block 0, `0x0` |
| 今日は体育祭だ。 どの競技に参加しようかな？ | It's sports day. Which event should I enter? | `sports_day.json`, block 0, `0x0` |
| はい、どうぞ。 修学旅行のお土産です。 | Here you go! A school trip souvenir! | `yumi_events.json`, block 0, `0xd50` |

Yumi brings the protagonist a souvenir from her school trip. The English retains both the gift and its connection to the school event. See [Honorifics and forms of address](HONORIFICS_AND_ADDRESS.md) for the school relationships that also shape these scenes.

## New Year and seasonal events

初詣 is the first shrine or temple visit of the new year. In the game's New Year sequence, the English says *visit the shrine*. The date and the visit itself establish the custom without requiring a definition in the dialogue. At the shrine, the player can draw an おみくじ, a fortune slip. The English retains the act of drawing a fortune rather than substituting a different kind of prediction.

| Japanese | English | Record |
| --- | --- | --- |
| それじゃあ、 一人で初詣に行くかな。 | Well then, I'll visit the shrine alone. | `new_year.json`, block 0, `0x0` |
| おみくじでも、 引きにいこうかな。 | Maybe I'll draw a fortune slip. | `new_year.json`, block 0, `0x234` |

The New Year's wishes also preserve their original order and subject matter. The player chooses among wishes concerning studies, health and love. Their concise English labels suit the menu format; see [Translation philosophy](TRANSLATION_PHILOSOPHY.md).

Tanabata and Orihime retain their Japanese names. In a planetarium conversation, Kisaragi discusses a constellation associated with Orihime. The English retains the connection to Tanabata rather than renaming the festival or changing the story behind the star. The first option in `mio_dates.json`, block 0, `0x5f28`, contains *with Orihime's star from Tanabata*. The other options offer different reactions to the same conversation.

A yukata is a light Japanese garment worn on occasions such as summer festivals. The summer date conversation keeps the word *yukata* rather than calling it a dress. The player can choose to compliment it, and the reply at `mio_dates.json`, block 0, `0x2a3c`, starts *That yukata looks great on you.*

## Gifts and food

Valentine's Day has its own conventions in the game. 義理チョコ refers to chocolate given out of social obligation rather than a declaration of romantic interest. The script explicitly calls it *Obligatory chocolate.* in `valentine.json`, block 0, `0x1858`. The distinction is relevant to the relationship with the giver.

An お守り is a charm associated with good fortune or protection. In the sports contest dialogue at `contest_sports.json`, block 0, `0x21b0`, a character offers one with *Um... this is a charm.* The surrounding event gives the gift its significance.

Yumi's lunch scene includes familiar expressions connected to eating. いただきます is said before a meal and ごちそうさま after it. Their English wording varies with the situation. The protagonist's response to a homemade lunch sounds natural as *Then I'll dig right in.*; his hesitant thanks afterward retains both the hesitation and gratitude.

| Japanese | English | Record |
| --- | --- | --- |
| それじゃ、遠慮なく いただきます。 | Then I'll dig right in. | `yumi_events.json`, block 0, `0x144` |
| ご、ごちそうさま。 とても、おいしかったよ。 | Th-thanks for the meal. It was very good. | `yumi_events.json`, block 0, `0x414` |

The English retains the Japanese homemade lunch and its ingredients. Particular dishes are identified according to the source rather than replaced with more familiar Western foods.
