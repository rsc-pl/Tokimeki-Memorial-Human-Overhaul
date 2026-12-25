# Player names and character-name storage

The original game stores the player's surname, given name and nickname as three independent Japanese strings. The native game selects different forms of address depending on the character and relationship. The English display adapters retain that selection and convert the chosen value for display. Fixed names of NPCs have a separate source in the translation data.

## Saved data and working fields

The following are runtime addresses in the Japanese PlayStation the Best executable and its corresponding memory layout. Field capacities include the terminating zero.

| Field | Saved CP932 address | Saved capacity | Maximum selectable kana |
| --- | --- | ---: | ---: |
| Family name | `0x800E6354` | 8 bytes | 3 |
| Given name | `0x800E635C` | 8 bytes | 3 |
| Nickname | `0x800E6364` | 16 bytes | 5 |

The patch retains these original saved values. It converts a field for display when the relevant consumer prepares text, rather than replacing the saved representation. The three fields remain independent, so selecting a nickname does not derive a new value from the given or family name. The editor has its own temporary fields, described in [Name entry](NAME_ENTRY_SYSTEM.md).

The resident field-preparation routine at `0x800847B8` copies the saved family and given names into working storage. The original destinations are `0x800CA16C` and `0x800CA174`, each eight bytes wide. The same routine also prepares additional values based on its caller's selector. The native selected form of address is distinct from the separate name fields.

Three kana can expand to nine Latin letters. In the pair encoding that may require ten data bytes and one terminating byte. An eight-byte field cannot accommodate that result. The integrated relocation changes the verified consumers of the family and given working fields to the following addresses:

| Display field | Address | Capacity |
| --- | --- | ---: |
| Family | `0x8012B500` | 12 bytes |
| Given | `0x8012B510` | 12 bytes |
| Selected form of address | `0x8012B520` | 16 bytes |

The family and given destinations have a four-byte gap between their slots. They reside in the region cleared by the original boot routine. The relocation does not enlarge the save fields. The toolchain checks the relevant address-forming instructions and the memory boundaries before redirecting the consumers. It also checks the destination region for pre-existing references instead of treating an arbitrary run of zero bytes as proof of availability.

## Kana conversion

The converter decodes recognized CP932 pairs, maps kana to their Latin syllables, handles supported small kana combinations and vowel-length marks, and prepares the result for the game's pair font. The normal display form uses initial capitalization. The native selection and the original saved input are preserved. The converter works on a bounded destination; it validates the complete encoded result and terminating zero before committing it. Invalid or unsupported input retains the original representation.

As a simple example, the kana `たく` can be displayed as `Taku`. The packed bytes for this Latin spelling are `D4 E1 EB F5`, followed by `00` in a terminated field. The example uses an actual supported kana sequence, not a hardcoded name in the patch. The same conversion rules apply to other supported sequences in the appropriate consumer.

The host implementation in `internal/playername/` supplies the conversion rules and packed lookup data. The emitted MIPS routines implement the bounded conversion on the PlayStation CPU. The output is stored as the game's encoded glyph pairs, so conversion and rendering are separate operations.

## Selecting the form of address

The relationship logic belongs to the original game. A selected form of address can be a family or given name followed by a suffix such as `-kun` or `-san`, or the saved nickname. Display adapters let the original producer finish, then compare the resulting native string with the independently stored fields and recognized suffixes. They convert the form that the game actually selected. This avoids treating the relationship selector alone as a definitive identification of a particular name.

For the installed DATE and GEKO field-preparation adapters, selector three has explicit handling of the saved nickname. The finished native string must match the saved nickname through its terminating zero. Only then is it eligible for the nickname converter with a five-kana input bound and a 16-byte output slot. In the Christmas overlay, the compact variant of the field-preparation adapter has corresponding support for selectors 0, 3, 6 and 8. The native name-and-suffix match has precedence there. These are bounded producer-level implementations, with native execution checks, rather than a global change to the relationship system.

The Christmas implementation shares the existing conversion and validation routines. Its generated code occupies 4032 bytes of the 4056-byte reservation. The family and given paths continue to validate their results as a pair before either working field is replaced. This keeps the two fields consistent when one of the source values cannot be converted.

## Exam results

The exam overlay `ETC.EXN` has two distinct presentation paths. The ranking table uses the protagonist's family and given names, whereas the lower commentary in the relevant failure branch uses the family name alone. Reading the nickname or using a single generic full-name function for both would change the native meaning.

The table adapter at `0x80147BD0` reads the saved family and given fields separately, converts them, joins them with a single encoded space and pads the complete result if necessary. It uses the original caller's 32-byte destination. The caption adapter at `0x80147DB0` retains its family-only selection. Neither adapter changes the saved fields. The ranking and commentary presentation have been checked in gameplay samples.

## Save/load screen and telephone nicknames

The save and load interface in `NAME_ENT.EXN` displays the saved family name, given name and five-kana nickname from memory-card records. A dedicated layout adapter coordinates the horizontal position of the given name and nickname from the actual romanized surname width so longer names remain legible without overflowing the slot summary.

In the telephone overlay (`TEL.EXN`), the local address adapter recognizes both standard family/given honorific forms and exact bare matches against the saved five-kana nickname (`0x800E6364`, up to 14 packed Latin characters), converting the selected form while preserving the native fallback when the input does not match.

## Surname labels outside dialogue expansion

Some narration paths submit a saved surname directly to a label routine without using the dynamic text parser. The post-date activity display uses a guarded resident adapter and a scene-local conversion path; a gameplay sample confirmed the Latin surname after returning from a date. For the third-year school narration in `ETC.EXN`, the call at `0x8014B4F0` instead reuses the guarded surname presenter at `0x8004BA78`. The surrounding branch, delay slot and subsequent dialogue call retain their original semantics. The latter path has been checked through native instruction execution with the queue modeled.

## Fixed character names

NPC names are supplied by the authored entries in `translation/character_names.json`. The executable has two name tables, with sixteen entries each, for short and full names. In the original short-name pool, file offsets `0x72D78` to `0x72DF4` reserve 124 bytes, followed by the pointer table at `0x72DF4`.

English spellings can exceed the original individual slots or the total pool size. The long-name composer recognizes the exact original table entries, encodes the corresponding authored English values, places them in the verified relocated storage and updates the pointer tables. It also updates the authenticated consumers that use fixed name buffers. It does not generate a different spelling or shorten a name to fit an old Japanese slot.

The extended NPC-A presentation field at `0x800B35A4` is separate from the player fields. Native scene-specific producers must fill the field that the renderer actually consumes. The ordinary NPC label formatters then calculate placement from the formatted name. The resulting separation between source names, native selection and display geometry is described in [Dialogue selection and presentation](DIALOGUE_SYSTEM.md).

## Implementation references

- [`internal/playername/playername.go`](../../internal/playername/playername.go) and [`ps1n20_packedtable.go`](../../internal/playername/ps1n20_packedtable.go): kana conversion and packed tables.
- [`internal/n20arch/reloc.go`](../../internal/n20arch/reloc.go), [`fieldprep.go`](../../internal/n20arch/fieldprep.go) and [`givenkun_field.go`](../../internal/n20arch/givenkun_field.go): working field relocation and preparation.
- [`dialogue_nickname.go`](../../internal/n20arch/dialogue_nickname.go), [`shougatu_family_copy.go`](../../internal/n20arch/shougatu_family_copy.go) and [`tel_p_address.go`](../../internal/n20arch/tel_p_address.go): scene-specific and telephone selected-name conversion.
- [`load_screen_name_layout.go`](../../internal/n20arch/load_screen_name_layout.go): save/load slot name layout.
- [`exam_name_hooks.go`](../../internal/n20arch/exam_name_hooks.go): exam presentation.
- [`date_activity_surname.go`](../../internal/n20arch/date_activity_surname.go) and [`year_three_surname.go`](../../internal/n20arch/year_three_surname.go): surname presentation outside ordinary dialogue expansion.
- [`internal/namepatch/audit.go`](../../internal/namepatch/audit.go), [`internal/fullenglish/dialogue_name_pool.go`](../../internal/fullenglish/dialogue_name_pool.go) and [`english_name_composition.go`](../../internal/fullenglish/english_name_composition.go): character-name composition.
