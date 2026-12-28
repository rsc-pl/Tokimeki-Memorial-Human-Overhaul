package switchpatch

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode"
)

// SwitchTemplatesFile represents translation/switch/templates.json.
type SwitchTemplatesFile struct {
	About      string           `json:"_about,omitempty"`
	Dictionary SwitchDictionary `json:"dictionary"`
	Templates  []SwitchTemplate `json:"templates"`
}

// SwitchDictionary holds editable English entity mappings for repeatable
// Switch templates and statically expanded heroine/club lines.
type SwitchDictionary struct {
	Girls  map[string]string         `json:"girls"`
	Places map[string]PlaceDictEntry `json:"places"`
	Clubs  map[string]ClubDictEntry  `json:"clubs"`
	Gifts  map[string]GiftDictEntry  `json:"gifts"`
}

type PlaceDictEntry struct {
	Name  string `json:"name"`
	At    string `json:"at"`
	Front string `json:"front"`
}

type ClubDictEntry struct {
	Name    string `json:"name"`
	WithThe string `json:"with_the"`
}

type GiftDictEntry struct {
	PS1Hint         string `json:"ps1_hint,omitempty"`
	ItemWithArticle string `json:"item_with_article"`
}

type SwitchTemplate struct {
	ID              string   `json:"id"`
	Role            string   `json:"role"`
	PatternJP       string   `json:"pattern_jp"`
	ExpandedLines   int      `json:"expanded_lines"`
	TotalOcc        int      `json:"total_occurrences"`
	SampleEV        string   `json:"sample_ev,omitempty"`
	SampleExpanded  []string `json:"sample_expanded_jp,omitempty"`
	PS1Hint         any      `json:"ps1_hint,omitempty"`
	TextTemplate    string   `json:"text_template"`
}

// SwitchDeltaFile represents translation/switch/delta.json.
type SwitchDeltaFile struct {
	About                         string            `json:"_about,omitempty"`
	UIStringTbl                   []SwitchDeltaItem `json:"ui_string_tbl"`
	UIPrefabs                     []SwitchDeltaItem `json:"ui_prefabs,omitempty"`
	MsgPackTables                 []SwitchDeltaItem `json:"msgpack_tables"`
	GlobalMetadata                []SwitchDeltaItem `json:"global_metadata"`
	EventdataSpeakersAndLocations []SwitchDeltaItem `json:"eventdata_speakers_and_locations"`
	EventdataDelta                []SwitchDeltaItem `json:"eventdata_delta"`
}

type SwitchDeltaItem struct {
	ID                string   `json:"id"`
	Source            string   `json:"source"`
	Role              string   `json:"role,omitempty"`
	Table             string   `json:"table,omitempty"`
	Category          string   `json:"category,omitempty"`
	UIindex           *int     `json:"ui_index,omitempty"`
	LiteralIndex      *int     `json:"literal_index,omitempty"`
	LiteralBackslashN bool     `json:"literal_backslash_n,omitempty"`
	Occurrences       int      `json:"occurrences,omitempty"`
	Folders           []string `json:"folders,omitempty"`
	SampleEV          string   `json:"sample_ev,omitempty"`
	Original          string   `json:"original"`
	PS1Hint           any      `json:"ps1_hint,omitempty"`
	Text              string   `json:"text"`
}

// Engine speaker keys in EVSC4.00 that must NEVER be translated.
// UIMessageWindowUtility.replaceTalkNameDispStr only replaces "主人公" with the
// player's family name; all other speaker names are displayed verbatim.
var engineSpeakerKeys = map[string]bool{
	"主人公": true,
}

var engineMetaKeys = map[string]bool{
	"主人公": true, "藤崎": true, "片桐": true, "如月": true, "清川": true,
	"紐緒": true, "古式": true, "虹野": true, "朝日奈": true, "鏡": true,
	"早乙女": true, "美樹原": true, "伊集院": true, "館林": true,
	"主人公苗字": true, "主人公名前": true, "主人公あだ名": true, "主人公部活": true,
	"呼び名": true, "デート日付": true, "デート場所": true,
	"誕生日": true, "血液型": true,
}

var evsSkipMsgPackTables = map[string]bool{
	"EvsBakeDatas.msgpack":                  true,
	"EvsPresetFamilyNameBakeDatas.msgpack":  true,
	"EvsPresetFirstNameBakeDatas.msgpack":   true,
	"EvsPresetNicknameBakeDatas.msgpack":    true,
	"SoundEvsBakeDatas.msgpack":             true,
	"PlayerTrickNameBakeDatas.msgpack":      true,
}

// Canonical character profile display names and call-name format templates for
// CharacterProfileBakeDatas.msgpack so profile fields are never matched against
// noisy dialogue lines (e.g. "Katagiri-san?" or "Kagamiii!").
var characterProfileCanonical = map[string]string{
	"藤崎": "Fujisaki", "詩織": "Shiori",
	"如月": "Kisaragi", "未緒": "Mio", "如月さん": "Kisaragi-san",
	"紐緒": "Himoo", "結奈": "Yuina", "紐緒さん": "Himoo-san",
	"片桐": "Katagiri", "彩子": "Ayako", "片桐さん": "Katagiri-san",
	"虹野": "Nijino", "沙希": "Saki", "虹野さん": "Nijino-san",
	"古式": "Koshiki", "ゆかり": "Yukari", "古式さん": "Koshiki-san",
	"清川": "Kiyokawa", "望": "Nozomi", "清川さん": "Kiyokawa-san",
	"鏡": "Kagami", "魅羅": "Mira", "鏡さん": "Kagami-san",
	"朝日奈": "Asahina", "夕子": "Yuko", "朝日奈さん": "Asahina-san",
	"美樹原": "Mikihara", "愛": "Megumi", "美樹原さん": "Mikihara-san",
	"早乙女": "Saotome", "優美": "Yumi", "優美ちゃん": "Yumi-chan",
	"館林": "Tatebayashi", "見晴": "Miharu", "館林さん": "Tatebayashi-san",
	"伊集院": "Ijuin", "レイ": "Rei",
	"好雄": "Yoshio",
	"外井": "Sotoi", "雪之丞": "Yukinojo",
	"言迷・言迷・言迷": "??-??-??",
	"{0}さん": "{0}-san",
	"{1}さん": "{1}-san",
	"{0}君":  "{0}-kun",
	"{1}君":  "{1}-kun",
}

// Switch Name Entry & Input Board 17x6 (102-rune) keyboard pages in global-metadata.dat.
// Tab 1 (literal 14859) provides English uppercase, lowercase, digits, and punctuation;
// Tab 2 (literal 15055) preserves Hiragana for Japanese or EVS input.
const (
	switchKeyboardEnglishPage  = "ABCDE\u3000FGHIJ\u3000KLMNOPQRST\u3000UVWXY\u3000Z\u3000\u3000\u3000\u3000abcde\u3000fghij\u3000klmnopqrst\u3000uvwxy\u3000z\u3000\u3000\u3000\u300001234\u300056789\u3000-'!?.,:/&+\u3000()~_*\u3000\u3000\u3000\u3000\u3000\u3000"
	switchKeyboardHiraganaOrig = "あいうえお\u3000かきくけこ\u3000さしすせそたちつてと\u3000なにぬねの\u3000はひふへほまみむめも\u3000やゆよ\u3000\u3000\u3000らりるれろわをん\u3000\u3000\u3000ぁぃぅぇぉ\u3000っゃゅょーがぎぐげご\u3000ざじずぜぞ\u3000だぢづでどばびぶべぼ\u3000ぱぴぷぺぽ\u3000\u3000\u3000\u3000\u3000\u3000"
	switchKeyboardKatakanaOrig = "アイウエオ\u3000カキクケコ\u3000サシスセソタチツテト\u3000ナニヌネノ\u3000ハヒフヘホマミムメモ\u3000ヤユヨ\u3000\u3000\u3000ラリルレロワヲン\u3000\u3000\u3000ァィゥェォ\u3000ッャュョーガギグゲゴ\u3000ザジズゼゾ\u3000ダヂヅデドバビブベボ\u3000パピプペポ\u3000\u3000\u3000\u3000\u3000\u3000"
)

var folderPS1Pref = map[string][]string{
	"10": {"prologue.json", "opening_words.json"},
	"11": {"meetings.json"},
	"15": {"phone_calls.json"},
	"16": {"phone_calls.json"},
	"20": {"date_shared.json", "main_screen.json"},
	"21": {"invitations.json"},
	"23": {"_events.json"},
	"24": {"_dates.json", "date_shared.json"},
	"25": {"_dates.json", "date_shared.json"},
	"29": {"phone_calls.json"},
	"30": {"walk_home.json"},
	"31": {"phone_calls.json", "main_events.json"},
	"32": {"encouragement.json"},
	"33": {"main_events.json"},
	"34": {"sickbed.json"},
	"35": {"etc_words.json"},
	"40": {"club_welcome.json", "main_events.json"},
	"41": {"practice_matches.json"},
	"42": {"training_camp.json"},
	"43": {"contest_sports.json", "contest_"},
	"44": {"contest_sports.json", "contest_"},
	"45": {"contest_art.json", "contest_"},
	"50": {"other_events.json", "_events.json"},
	"60": {"birthday.json"},
	"61": {"girl_birthdays.json"},
	"65": {"group_dates.json"},
	"70": {"folk_dance.json", "sports_day"},
	"71": {"festival_"},
	"72": {"christmas.json"},
	"73": {"new_year.json"},
	"74": {"valentine.json"},
	"75": {"white_day.json"},
	"76": {"etc_words.json"},
	"77": {"school_trip.json"},
	"78": {"etc_words.json"},
	"80": {"ending.json", "ending_words.json"},
	"81": {"ending.json"},
	"82": {"ending.json", "ending_words.json"},
}

var (
	rxSwitchTag    = regexp.MustCompile(`｛[^｝]+｝`)
	rxPS1Tag       = regexp.MustCompile(`\{[^}]+\}`)
	rxPS1PersonTag = regexp.MustCompile(`\{[PLFNGHCDS]\}`)
	rxCSArg        = regexp.MustCompile(`\{[0-9]+\}`)
	rxGiftPattern  = regexp.MustCompile("^『よし、\n\u3000(.+)を、\n\u3000プレゼントしよう。$")
	rxColorOpen    = regexp.MustCompile(`<color=#[0-9A-Fa-f]{6,8}>`)
)

func hasJapanese(s string) bool {
	for _, r := range s {
		if (r >= 0x3040 && r <= 0x309f) || (r >= 0x30a0 && r <= 0x30ff) || (r >= 0x4e00 && r <= 0x9fff) {
			return true
		}
	}
	return false
}

func switchTagType(tag string) string {
	inner := strings.TrimSuffix(strings.TrimPrefix(tag, "｛"), "｝")
	switch {
	case strings.HasPrefix(inner, "呼び名["):
		return "{PERSON}"
	case inner == "主人公", inner == "主人公苗字", inner == "主人公名前", inner == "主人公あだ名":
		return "{PERSON}"
	case inner == "主人公部活":
		return "{CLUB}"
	case inner == "デート日付":
		return "{DATE}"
	case inner == "デート場所":
		return "{PLACE}"
	case strings.HasPrefix(inner, "誕生日["):
		return "{BDAY}"
	case strings.HasPrefix(inner, "血液型["):
		return "{BLOOD}"
	default:
		return "{OTHER:" + inner + "}"
	}
}

func ps1TagType(tag string) string {
	if len(tag) >= 3 && (tag[1] == '>' || tag[1] == '<' || tag[1] == '-' || tag[1] == '+') {
		return ""
	}
	inner := tag[1 : len(tag)-1]
	switch inner {
	case "P", "L", "F", "N", "G", "H":
		return "{PERSON}"
	case "C":
		return "{CLUB}"
	case "D":
		return "{DATE}"
	case "S":
		return "{PLACE}"
	case "n", "w", "p", "c", "r", "e":
		return ""
	default:
		return "{PS1:" + inner + "}"
	}
}

func normTyped(s string, isPS1 bool) string {
	t := strings.ReplaceAll(s, `\n`, "\n")
	if isPS1 {
		t = rxPS1Tag.ReplaceAllStringFunc(t, ps1TagType)
	} else {
		t = rxSwitchTag.ReplaceAllStringFunc(t, switchTagType)
		t = rxCSArg.ReplaceAllStringFunc(t, func(m string) string {
			return "{ARG" + m[1:len(m)-1] + "}"
		})
	}
	var b strings.Builder
	b.Grow(len(t))
	for _, r := range t {
		if r >= 0xff01 && r <= 0xff5e {
			r = r - 0xfee0
		}
		b.WriteRune(r)
	}
	t = b.String()
	t = strings.NewReplacer(
		"・・・", "…", "・・", "…", "...", "…", "‥", "…",
		"―", "ー", "─", "ー", "－", "-", "‐", "-", "～", "〜",
	).Replace(t)
	var out strings.Builder
	out.Grow(len(t))
	for _, r := range t {
		switch r {
		case '\n', '\r', '\u3000', ' ', '「', '」', '『', '』', '（', '）', '(', ')', '"', '\'', '‘', '’', '“', '”', '、', '。', ',', '.', '!', '?', '！', '？', '・', '…', '〜', '~', 'ー', '-':
			continue
		}
		out.WriteRune(r)
	}
	return out.String()
}

type ps1Entry struct {
	file     string
	kind     string
	original string
	text     string
}

// Resolver maps Switch strings deterministically to English translations using:
//  1. translation/switch/delta.json (explicit translations/overrides)
//  2. translation/switch/templates.json (dictionary + repeatable templates)
//  3. translation/*.json (exact typed-tag + folder-context 1:1 link)
type Resolver struct {
	ps1Dial   map[string][]ps1Entry
	ps1Choice map[string][]ps1Entry
	ps1Str    map[string][]ps1Entry
	ps1All    map[string][]ps1Entry

	templates      SwitchTemplatesFile
	delta          SwitchDeltaFile
	girlKeysSorted []string
	placeKeysSort  []string
	clubKeysSorted []string
	tmplByRolePat  map[string]SwitchTemplate // key: role + "\x00" + pattern_jp

	deltaUIByIdx      map[int]string
	deltaUIPrefabOrig map[string]string
	deltaMetaByIdx    map[int]string
	deltaUIOrMetaOrig map[string]string
	deltaMsgPack      map[string]string // table + "\x00" + original -> text
	deltaEVByRoleOrig map[string]string // role + "\x00" + original -> text
	deltaEVByOrig     map[string]string // fallback original -> text
}

// LoadResolver reads translation/*.json and translation/switch/{templates,delta}.json.
func LoadResolver(root string) (*Resolver, error) {
	r := &Resolver{
		ps1Dial:           map[string][]ps1Entry{},
		ps1Choice:         map[string][]ps1Entry{},
		ps1Str:            map[string][]ps1Entry{},
		ps1All:            map[string][]ps1Entry{},
		tmplByRolePat:     map[string]SwitchTemplate{},
		deltaUIByIdx:      map[int]string{},
		deltaUIPrefabOrig: map[string]string{},
		deltaMetaByIdx:    map[int]string{},
		deltaUIOrMetaOrig: map[string]string{},
		deltaMsgPack:      map[string]string{},
		deltaEVByRoleOrig: map[string]string{},
		deltaEVByOrig:     map[string]string{},
	}

	paths, err := filepath.Glob(filepath.Join(root, "translation", "*.json"))
	if err != nil {
		return nil, err
	}
	sort.Strings(paths)
	if len(paths) == 0 {
		return nil, fmt.Errorf("no translation/*.json files found under %s", root)
	}
	for _, p := range paths {
		raw, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		var doc struct {
			Dialogue []struct {
				Lines []struct {
					Original string `json:"original"`
					Text     string `json:"text"`
				} `json:"lines"`
			} `json:"dialogue"`
			Strings []struct {
				Original string `json:"original"`
				Text     string `json:"text"`
			} `json:"strings"`
		}
		if err := json.Unmarshal(raw, &doc); err != nil {
			return nil, fmt.Errorf("%s: %w", filepath.Base(p), err)
		}
		fn := filepath.Base(p)
		for _, b := range doc.Dialogue {
			for _, l := range b.Lines {
				if strings.Contains(l.Original, "{q}") {
					oparts := strings.Split(l.Original, "{q}")
					tparts := strings.Split(l.Text, "{q}")
					if len(oparts) == len(tparts) {
						for i := range oparts {
							k := normTyped(oparts[i], true)
							if k == "" {
								continue
							}
							e := ps1Entry{file: fn, kind: "dialogue_choice_part", original: oparts[i], text: tparts[i]}
							r.ps1Choice[k] = append(r.ps1Choice[k], e)
							r.ps1All[k] = append(r.ps1All[k], e)
						}
					}
					continue
				}
				k := normTyped(l.Original, true)
				if k == "" {
					continue
				}
				e := ps1Entry{file: fn, kind: "dialogue", original: l.Original, text: l.Text}
				r.ps1Dial[k] = append(r.ps1Dial[k], e)
				r.ps1All[k] = append(r.ps1All[k], e)
			}
		}
		for _, s := range doc.Strings {
			k := normTyped(s.Original, true)
			if k == "" {
				continue
			}
			e := ps1Entry{file: fn, kind: "string", original: s.Original, text: s.Text}
			r.ps1Str[k] = append(r.ps1Str[k], e)
			r.ps1All[k] = append(r.ps1All[k], e)
		}
	}

	tmplPath := filepath.Join(root, "translation", "switch", "templates.json")
	if raw, err := os.ReadFile(tmplPath); err == nil {
		if err := json.Unmarshal(raw, &r.templates); err != nil {
			return nil, fmt.Errorf("translation/switch/templates.json: %w", err)
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}

	deltaPath := filepath.Join(root, "translation", "switch", "delta.json")
	if raw, err := os.ReadFile(deltaPath); err == nil {
		if err := json.Unmarshal(raw, &r.delta); err != nil {
			return nil, fmt.Errorf("translation/switch/delta.json: %w", err)
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}

	// Build sorted entity keys (longest first) for deterministic substitution.
	for g := range r.templates.Dictionary.Girls {
		r.girlKeysSorted = append(r.girlKeysSorted, g)
	}
	sort.Slice(r.girlKeysSorted, func(i, j int) bool {
		if len(r.girlKeysSorted[i]) != len(r.girlKeysSorted[j]) {
			return len(r.girlKeysSorted[i]) > len(r.girlKeysSorted[j])
		}
		return r.girlKeysSorted[i] < r.girlKeysSorted[j]
	})
	for p := range r.templates.Dictionary.Places {
		r.placeKeysSort = append(r.placeKeysSort, p)
	}
	sort.Slice(r.placeKeysSort, func(i, j int) bool {
		if len(r.placeKeysSort[i]) != len(r.placeKeysSort[j]) {
			return len(r.placeKeysSort[i]) > len(r.placeKeysSort[j])
		}
		return r.placeKeysSort[i] < r.placeKeysSort[j]
	})
	for c := range r.templates.Dictionary.Clubs {
		r.clubKeysSorted = append(r.clubKeysSorted, c)
	}
	sort.Slice(r.clubKeysSorted, func(i, j int) bool {
		if len(r.clubKeysSorted[i]) != len(r.clubKeysSorted[j]) {
			return len(r.clubKeysSorted[i]) > len(r.clubKeysSorted[j])
		}
		return r.clubKeysSorted[i] < r.clubKeysSorted[j]
	})

	for _, t := range r.templates.Templates {
		r.tmplByRolePat[t.Role+"\x00"+t.PatternJP] = t
	}
	for _, it := range r.delta.UIStringTbl {
		if it.Text != "" {
			if it.UIindex != nil {
				r.deltaUIByIdx[*it.UIindex] = it.Text
			}
			r.deltaUIOrMetaOrig[it.Original] = it.Text
		}
	}
	for _, it := range r.delta.UIPrefabs {
		if it.Text != "" {
			r.deltaUIPrefabOrig[it.Original] = it.Text
		}
	}
	for _, it := range r.delta.GlobalMetadata {
		if it.Text != "" {
			if it.LiteralIndex != nil {
				r.deltaMetaByIdx[*it.LiteralIndex] = it.Text
			}
			if _, exists := r.deltaUIOrMetaOrig[it.Original]; !exists {
				r.deltaUIOrMetaOrig[it.Original] = it.Text
			}
		}
	}
	for _, it := range r.delta.MsgPackTables {
		if it.Text != "" {
			r.deltaMsgPack[it.Table+"\x00"+it.Original] = it.Text
		}
	}
	for _, it := range append(append([]SwitchDeltaItem(nil), r.delta.EventdataSpeakersAndLocations...), r.delta.EventdataDelta...) {
		if it.Text != "" {
			if it.Role != "" {
				r.deltaEVByRoleOrig[it.Role+"\x00"+it.Original] = it.Text
			}
			r.deltaEVByOrig[it.Original] = it.Text
		}
	}
	return r, nil
}

func replaceOutsideSwitchBraces(s, needle, repl string) (string, int) {
	if !strings.Contains(s, needle) {
		return s, 0
	}
	locs := rxSwitchTag.FindAllStringIndex(s, -1)
	if len(locs) == 0 {
		cnt := strings.Count(s, needle)
		return strings.ReplaceAll(s, needle, repl), cnt
	}
	var b strings.Builder
	last := 0
	total := 0
	for _, loc := range locs {
		seg := s[last:loc[0]]
		if c := strings.Count(seg, needle); c > 0 {
			total += c
			seg = strings.ReplaceAll(seg, needle, repl)
		}
		b.WriteString(seg)
		b.WriteString(s[loc[0]:loc[1]])
		last = loc[1]
	}
	seg := s[last:]
	if c := strings.Count(seg, needle); c > 0 {
		total += c
		seg = strings.ReplaceAll(seg, needle, repl)
	}
	b.WriteString(seg)
	return b.String(), total
}

func pickBestPS1(cands []ps1Entry, folder, role string) (ps1Entry, bool) {
	if len(cands) == 0 {
		return ps1Entry{}, false
	}
	prefs := folderPS1Pref[folder]
	score := func(e ps1Entry) int {
		sc := 0
		for _, p := range prefs {
			if e.file == p || strings.HasPrefix(e.file, p) || strings.HasSuffix(e.file, p) {
				sc += 10
				break
			}
		}
		if role == "choice" && e.kind == "dialogue_choice_part" {
			sc += 5
		} else if role == "location" && e.kind == "string" {
			sc += 4
		} else if (role == "dialogue" || role == "ending" || role == "narration") && e.kind == "dialogue" {
			sc += 3
		}
		return sc
	}
	bestScore := -1
	var top []ps1Entry
	for _, c := range cands {
		sc := score(c)
		if sc > bestScore {
			bestScore = sc
			top = top[:0]
			top = append(top, c)
		} else if sc == bestScore {
			top = append(top, c)
		}
	}
	// Deterministic tie-break: most frequent normalized EN text, then file order.
	freq := map[string]int{}
	for _, e := range top {
		k := strings.Join(strings.Fields(e.text), " ")
		freq[k]++
	}
	best := top[0]
	bestCnt := freq[strings.Join(strings.Fields(best.text), " ")]
	for _, e := range top[1:] {
		c := freq[strings.Join(strings.Fields(e.text), " ")]
		if c > bestCnt {
			bestCnt = c
			best = e
		}
	}
	return best, true
}

// formatPS1ToSwitch converts a PS1 English translation string into Switch UTF-8
// format: strips PS1 control directives ({>Speaker}, {-Speaker}, {n}), remaps
// PS1 placeholder tags ({P}/{L}/{F}/{N}/{G}/{C}) to Switch ｛...｝ tags or
// dictionary values, and preserves Switch opening quotation marks when appropriate.
func formatPS1ToSwitch(ps1Text, ps1Orig, swOrig string, entitySubs map[string]string, girls map[string]string, clubs map[string]ClubDictEntry) string {
	out := ps1Text
	// Strip PS1 layout/speaker prefixes like {>Name}, {-Name}, {+...}, {n}.
	out = rxPS1Tag.ReplaceAllStringFunc(out, func(tag string) string {
		if len(tag) >= 3 && (tag[1] == '>' || tag[1] == '<' || tag[1] == '-' || tag[1] == '+') {
			return ""
		}
		if tag == "{n}" || tag == "{w}" || tag == "{p}" || tag == "{c}" || tag == "{r}" || tag == "{e}" {
			return ""
		}
		return tag
	})

	// Substitute concrete girl/club entity tags first (when PS1 had {G}/{C} and Switch expanded it).
	for k, jpVal := range entitySubs {
		if k == "{G}" {
			if en := girls[jpVal]; en != "" {
				out = strings.ReplaceAll(out, "{G}", en)
			}
		} else if k == "{C}" {
			if c, ok := clubs[jpVal]; ok {
				rep := c.WithThe
				if rep == "" {
					rep = c.Name
				}
				if rep != "" {
					out = strings.ReplaceAll(out, "{C}", rep)
				}
			}
		}
	}

	// Remap remaining PS1 dynamic person/club/date/place tags to exact Switch ｛...｝ tags.
	swTags := rxSwitchTag.FindAllString(swOrig, -1)
	psTags := []string{}
	for _, t := range rxPS1PersonTag.FindAllString(ps1Orig, -1) {
		if _, sub := entitySubs[t]; !sub {
			psTags = append(psTags, t)
		}
	}
	if len(swTags) > 0 && len(swTags) == len(psTags) {
		for i := range psTags {
			out = strings.Replace(out, psTags[i], swTags[i], 1)
		}
	}

	// Expand full protagonist name token to Japanese order ("Family First") with a space,
	// because the engine formats ｛主人公｝ with "{0}{1}" (no space between names).
	out = strings.ReplaceAll(out, "｛主人公｝", "｛主人公苗字｝ ｛主人公名前｝")

	out = strings.TrimSpace(out)
	// Preserve Switch narration thought parentheses when Switch wraps the line in （...）,
	// checking opening and closing parentheses independently because some PS1 lines
	// (e.g. main_screen.json) omit the opening '(' while keeping the closing ')'.
	if strings.HasPrefix(swOrig, "（") && strings.HasSuffix(swOrig, "）") {
		if !strings.HasPrefix(out, "(") && !strings.HasPrefix(out, "（") {
			out = "(" + out
		}
		if !strings.HasSuffix(out, ")") && !strings.HasSuffix(out, "）") {
			out = out + ")"
		}
	}
	return out
}

// RewriteSwitchCharaTokens replaces Japanese family-name keys inside Switch
// dynamic tokens (e.g. ｛血液型[藤崎]｝ -> ｛血液型[Fujisaki]｝) so
// CharacterSearchUtility.referenceCharacter matches the translated familyName
// keys loaded from CharacterProfileBakeDatas.msgpack.
func RewriteSwitchCharaTokens(s string) string {
	if !strings.Contains(s, "｛") || !strings.Contains(s, "[") {
		return s
	}
	return rxSwitchTag.ReplaceAllStringFunc(s, func(tag string) string {
		lb := strings.IndexByte(tag, '[')
		rb := strings.IndexByte(tag, ']')
		if lb < 0 || rb <= lb+1 {
			return tag
		}
		key := tag[lb+1 : rb]
		if en, ok := characterProfileCanonical[key]; ok {
			return tag[:lb+1] + en + tag[rb:]
		}
		return tag
	})
}

// ResolveEVSC returns the English translation for one EVSC4.00 string reference.
// Returns (translated, sourceTag, ok). Never translates engine speaker keys or non-JP assets.
func (r *Resolver) ResolveEVSC(folder string, ref EVSCStringRef) (string, string, bool) {
	s := ref.Text
	if !hasJapanese(s) {
		return "", "", false
	}
	if ref.Role == "speaker" && engineSpeakerKeys[s] {
		return "", "engine_key", false
	}
	// 1. Explicit delta override (highest priority).
	if t, ok := r.deltaEVByRoleOrig[ref.Role+"\x00"+s]; ok {
		return strings.ReplaceAll(t, "｛主人公｝", "｛主人公苗字｝ ｛主人公名前｝"), "delta", true
	}
	if t, ok := r.deltaEVByOrig[s]; ok {
		return strings.ReplaceAll(t, "｛主人公｝", "｛主人公苗字｝ ｛主人公名前｝"), "delta", true
	}
	if ref.Role == "speaker" {
		if canon, ok := characterProfileCanonical[s]; ok {
			return canon, "canonical", true
		}
	}

	// 2. Repeatable Switch templates (dictionary expansion).
	if ref.Role != "speaker" && ref.Role != "location" {
		if expanded, ok := r.tryExpandTemplate(ref.Role, s); ok {
			return strings.ReplaceAll(expanded, "｛主人公｝", "｛主人公苗字｝ ｛主人公名前｝"), "template", true
		}
	}

	// 3. Exact typed-tag 1:1 link to PS1 translation/*.json.
	k := normTyped(s, false)
	var cands []ps1Entry
	switch ref.Role {
	case "choice":
		cands = firstNonEmpty(r.ps1Choice[k], r.ps1Dial[k], r.ps1Str[k])
	case "location":
		cands = firstNonEmpty(r.ps1Str[k], r.ps1Dial[k])
	case "speaker":
		cands = r.ps1Str[k]
	default:
		cands = firstNonEmpty(r.ps1Dial[k], r.ps1Choice[k], r.ps1Str[k])
	}
	swTags := rxSwitchTag.FindAllString(s, -1)
	cands = filterByTagCount(cands, len(swTags), "")
	if chosen, ok := pickBestPS1(cands, folder, ref.Role); ok {
		en := formatPS1ToSwitch(chosen.text, chosen.original, s, nil, r.templates.Dictionary.Girls, r.templates.Dictionary.Clubs)
		if en != "" {
			return en, "ps1_1to1", true
		}
	}

	// 4. Exact PS1 link via girl/club dictionary expansion ({G}/{C}).
	if ref.Role != "speaker" && ref.Role != "location" {
		for _, gJP := range r.girlKeysSorted {
			enGirl := r.templates.Dictionary.Girls[gJP]
			if enGirl == "" {
				continue
			}
			sGen, cnt := replaceOutsideSwitchBraces(s, gJP, "｛主人公｝")
			if cnt == 0 {
				continue
			}
			kg := normTyped(sGen, false)
			var gcands []ps1Entry
			if ref.Role == "choice" {
				gcands = r.ps1Choice[kg]
			} else {
				gcands = firstNonEmpty(r.ps1Dial[kg], r.ps1Choice[kg], r.ps1Str[kg])
			}
			gcands = filterByTagCount(gcands, len(swTags)+cnt, "{G}")
			if chosen, ok := pickBestPS1(gcands, folder, ref.Role); ok {
				en := formatPS1ToSwitch(chosen.text, chosen.original, s, map[string]string{"{G}": gJP}, r.templates.Dictionary.Girls, r.templates.Dictionary.Clubs)
				if en != "" {
					return en, "ps1_girl_dict", true
				}
			}
		}
		for _, cJP := range r.clubKeysSorted {
			sGen, cnt := replaceOutsideSwitchBraces(s, cJP, "｛主人公部活｝")
			if cnt == 0 {
				continue
			}
			kc := normTyped(sGen, false)
			ccands := firstNonEmpty(r.ps1Dial[kc], r.ps1Choice[kc], r.ps1Str[kc])
			ccands = filterByTagCount(ccands, len(swTags)+cnt, "{C}")
			if chosen, ok := pickBestPS1(ccands, folder, ref.Role); ok {
				en := formatPS1ToSwitch(chosen.text, chosen.original, s, map[string]string{"{C}": cJP}, r.templates.Dictionary.Girls, r.templates.Dictionary.Clubs)
				if en != "" {
					return en, "ps1_club_dict", true
				}
			}
		}

		// 5. Safe line-by-line PS1 merge fallback: Switch frequently merges 2-3 separate
		// PS1 dialogue strings (e.g. walk-home greetings, phone-call answers) into a single
		// multi-line EVSC entry. Match only when EVERY non-empty line independently matches
		// an exact PS1 dialogue line with >= 2 Japanese runes (avoiding short-particle false hits).
		if strings.Contains(s, "\n") {
			if merged, ok := r.tryResolveLineByLine(folder, ref.Role, s); ok {
				return strings.ReplaceAll(merged, "｛主人公｝", "｛主人公苗字｝ ｛主人公名前｝"), "ps1_multiline", true
			}
		}
	}
	return "", "untranslated", false
}

func countJapaneseRunes(s string) int {
	n := 0
	for _, r := range s {
		if (r >= 0x3041 && r <= 0x3096) || (r >= 0x30A1 && r <= 0x30FA) || (r >= 0x4E00 && r <= 0x9FFF) {
			n++
		}
	}
	return n
}

func (r *Resolver) tryResolveLineByLine(folder, role, swOrig string) (string, bool) {
	rawLines := strings.Split(swOrig, "\n")
	var parts []string
	for _, raw := range rawLines {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		if countJapaneseRunes(line) < 2 {
			return "", false
		}
		k := normTyped(line, false)
		if k == "" {
			return "", false
		}
		cands := firstNonEmpty(r.ps1Dial[k], r.ps1Choice[k])
		lineTags := rxSwitchTag.FindAllString(line, -1)
		cands = filterByTagCount(cands, len(lineTags), "")
		chosen, ok := pickBestPS1(cands, folder, role)
		if !ok {
			return "", false
		}
		en := formatPS1ToSwitch(chosen.text, chosen.original, line, nil, r.templates.Dictionary.Girls, r.templates.Dictionary.Clubs)
		if en == "" {
			return "", false
		}
		parts = append(parts, en)
	}
	if len(parts) < 2 {
		return "", false
	}
	out := strings.Join(parts, "\n")
	if strings.HasPrefix(swOrig, "（") && strings.HasSuffix(swOrig, "）") {
		if !strings.HasPrefix(out, "(") {
			out = "(" + out
		}
		if !strings.HasSuffix(out, ")") {
			out = out + ")"
		}
	}
	return out, true
}

func (r *Resolver) tryExpandTemplate(role, s string) (string, bool) {
	// Gift template
	if m := rxGiftPattern.FindStringSubmatch(s); m != nil {
		pat := "『よし、\n\u3000{GIFT}を、\n\u3000プレゼントしよう。"
		tmpl, ok := r.tmplByRolePat[role+"\x00"+pat]
		if !ok || tmpl.TextTemplate == "" {
			return "", false
		}
		gift, ok := r.templates.Dictionary.Gifts[m[1]]
		if !ok || gift.ItemWithArticle == "" {
			return "", false
		}
		return strings.ReplaceAll(tmpl.TextTemplate, "{GIFT}", gift.ItemWithArticle), true
	}

	t := s
	var placeJP, clubJP, girlJP string
	for _, w := range r.placeKeysSort {
		if t2, c := replaceOutsideSwitchBraces(t, w, "{PLACE}"); c > 0 {
			t = t2
			placeJP = w
			break
		}
	}
	for _, w := range r.clubKeysSorted {
		if t2, c := replaceOutsideSwitchBraces(t, w, "{CLUB}"); c > 0 {
			t = t2
			clubJP = w
			break
		}
	}
	for _, w := range r.girlKeysSorted {
		if t2, c := replaceOutsideSwitchBraces(t, w, "{GIRL}"); c > 0 {
			t = t2
			girlJP = w
			break
		}
	}
	tmpl, ok := r.tmplByRolePat[role+"\x00"+t]
	if !ok || tmpl.TextTemplate == "" {
		return "", false
	}
	out := tmpl.TextTemplate
	if girlJP != "" {
		g := r.templates.Dictionary.Girls[girlJP]
		if g == "" {
			return "", false
		}
		out = strings.ReplaceAll(out, "{GIRL}", g)
	}
	if placeJP != "" {
		p := r.templates.Dictionary.Places[placeJP]
		if strings.Contains(out, "{PLACE_AT}") {
			if p.At == "" {
				return "", false
			}
			out = strings.ReplaceAll(out, "{PLACE_AT}", p.At)
		}
		if strings.Contains(out, "{PLACE_FRONT}") {
			if p.Front == "" {
				return "", false
			}
			out = strings.ReplaceAll(out, "{PLACE_FRONT}", p.Front)
		}
		if strings.Contains(out, "{PLACE}") {
			if p.Name == "" {
				return "", false
			}
			out = strings.ReplaceAll(out, "{PLACE}", p.Name)
		}
	}
	if clubJP != "" {
		c := r.templates.Dictionary.Clubs[clubJP]
		if strings.Contains(out, "{CLUB_THE}") {
			rep := c.WithThe
			if rep == "" {
				rep = c.Name
			}
			if rep == "" {
				return "", false
			}
			out = strings.ReplaceAll(out, "{CLUB_THE}", rep)
		}
		if strings.Contains(out, "{CLUB}") {
			if c.Name == "" {
				return "", false
			}
			out = strings.ReplaceAll(out, "{CLUB}", c.Name)
		}
	}
	return out, true
}

// ResolveUIString resolves one entry of UIStringTbl.strd.
func (r *Resolver) ResolveUIString(index int, orig string) (string, string, bool) {
	if index == 49 || !hasJapanese(orig) || isKanjiPickerPage(orig) {
		return "", "ignored", false
	}
	if t, ok := r.deltaUIByIdx[index]; ok {
		return t, "delta", true
	}
	if rxCSArg.MatchString(orig) {
		return "", "untranslated", false
	}
	k := normTyped(orig, false)
	if chosen, ok := pickBestPS1(r.ps1All[k], "", "ui"); ok {
		en := formatPS1ToSwitch(chosen.text, chosen.original, orig, nil, r.templates.Dictionary.Girls, r.templates.Dictionary.Clubs)
		if en != "" {
			if strings.Contains(orig, `\n`) {
				en = strings.ReplaceAll(en, "\n", `\n`)
			}
			return en, "ps1_1to1", true
		}
	}
	return "", "untranslated", false
}

// ResolveMsgPackString resolves one string inside a non-EVS master .msgpack table.
func (r *Resolver) ResolveMsgPackString(table, orig string) (string, string, bool) {
	if evsSkipMsgPackTables[table] || !hasJapanese(orig) {
		return "", "ignored", false
	}
	if t, ok := r.deltaMsgPack[table+"\x00"+orig]; ok {
		return t, "delta", true
	}
	if table == "DatePlaceProfileBakeDatas.msgpack" {
		if place, ok := r.templates.Dictionary.Places[orig]; ok && place.Name != "" {
			return place.Name, "place_dict", true
		}
	}
	if table == "CharacterProfileBakeDatas.msgpack" {
		if canon, ok := characterProfileCanonical[orig]; ok {
			return canon, "canonical", true
		}
		// Match multi-line heroine profile memos (split by \r\n or \n) line-by-line
		// against PS1 info_card.json entries when all lines resolve cleanly.
		if strings.Contains(orig, "\n") {
			normNL := strings.ReplaceAll(orig, "\r\n", "\n")
			parts := strings.Split(normNL, "\n")
			var translated []string
			allOK := true
			for _, part := range parts {
				part = strings.TrimSpace(part)
				if part == "" {
					continue
				}
				pk := normTyped(part, false)
				if chosen, ok := pickBestPS1(r.ps1All[pk], "", "master_table"); ok {
					en := formatPS1ToSwitch(chosen.text, chosen.original, part, nil, r.templates.Dictionary.Girls, r.templates.Dictionary.Clubs)
					if en != "" {
						translated = append(translated, en)
						continue
					}
				}
				allOK = false
				break
			}
			if allOK && len(translated) > 0 {
				return strings.Join(translated, "\n"), "ps1_multiline", true
			}
		}
		// Avoid matching short profile fields against arbitrary dialogue lines.
		if len([]rune(orig)) <= 8 {
			return "", "untranslated", false
		}
	}
	if rxCSArg.MatchString(orig) {
		return "", "untranslated", false
	}
	k := normTyped(orig, false)
	if chosen, ok := pickBestPS1(r.ps1All[k], "", "master_table"); ok {
		en := formatPS1ToSwitch(chosen.text, chosen.original, orig, nil, r.templates.Dictionary.Girls, r.templates.Dictionary.Clubs)
		if en != "" {
			return en, "ps1_1to1", true
		}
	}
	return "", "untranslated", false
}

// ResolveMetadataString resolves one IL2CPP string literal in global-metadata.dat.
func (r *Resolver) ResolveMetadataString(index int, orig string) (string, string, bool) {
	// Replace Switch Name Entry / Input Board Tab 1 with English alphabet/digits
	// and move Hiragana to Tab 2 (102 runes each, matching the 17x6 grid).
	if orig == switchKeyboardHiraganaOrig {
		return switchKeyboardEnglishPage, "keyboard", true
	}
	if orig == switchKeyboardKatakanaOrig {
		return switchKeyboardHiraganaOrig, "keyboard", true
	}
	// Deterministic Switch system format & EVS literals in global-metadata.dat.
	switch orig {
	case "{0}月{1}日":
		return "{0}/{1}", "system_fmt", true
	case "{0}番":
		return "No. {0}", "system_fmt", true
	case "ＥＶＳを使用しますか？":
		return "Use EVS?", "system_ui", true
	case "次のページへ":
		return "Next Page", "system_ui", true
	case "前のページへ":
		return "Prev Page", "system_ui", true
	}
	// Exam day kanji numerals (Day 1..5 in global-metadata.dat; only 1..5 exist as standalone literals).
	switch index {
	case 15202:
		if orig == "一" {
			return "1", "system_ui", true
		}
	case 15239:
		if orig == "二" {
			return "2", "system_ui", true
		}
	case 15205:
		if orig == "三" {
			return "3", "system_ui", true
		}
	case 15299:
		if orig == "四" {
			return "4", "system_ui", true
		}
	case 15241:
		if orig == "五" {
			return "5", "system_ui", true
		}
	}
	if !hasJapanese(orig) || engineMetaKeys[orig] || isInternalKanaTable(orig) {
		return "", "ignored", false
	}
	if t, ok := r.deltaMetaByIdx[index]; ok {
		return t, "delta", true
	}
	if rxCSArg.MatchString(orig) || strings.Contains(orig, "<color=") {
		return "", "untranslated", false
	}
	k := normTyped(orig, false)
	if chosen, ok := pickBestPS1(r.ps1All[k], "", "metadata"); ok {
		en := formatPS1ToSwitch(chosen.text, chosen.original, orig, nil, r.templates.Dictionary.Girls, r.templates.Dictionary.Clubs)
		if en != "" {
			return en, "ps1_1to1", true
		}
	}
	return "", "untranslated", false
}

// ResolveUIPrefabText resolves a hardcoded UIText string embedded inside a
// Switch UI AssetBundle prefab (such as Options dummy menus, software keyboard
// prompt, EVS buttons, Extra menu, and Telephone labels).
func (r *Resolver) ResolveUIPrefabText(orig string) (string, string, bool) {
	if !hasJapanese(orig) {
		return "", "ignored", false
	}
	// Skip single-character placeholders and template sample text inside prefabs.
	if len([]rune(orig)) <= 1 || orig == "あいうえお" || orig == "ああああああああああああああ" || orig == "テキスト" || orig == "藤崎" {
		return "", "ignored", false
	}
	// Deterministic standard UI button labels (prevent noisy dialogue matches like "N-no...").
	switch orig {
	case "はい":
		return "Yes", "system_ui", true
	case "いいえ":
		return "No", "system_ui", true
	case "ＥＶＳとは", "EVSとは":
		return "About EVS", "system_ui", true
	case "次のページへ":
		return "Next Page", "system_ui", true
	case "前のページへ":
		return "Prev Page", "system_ui", true
	}
	if t, ok := r.deltaUIPrefabOrig[orig]; ok {
		return t, "delta", true
	}
	if t, ok := r.deltaUIOrMetaOrig[orig]; ok {
		return t, "delta_shared", true
	}
	if rxCSArg.MatchString(orig) || strings.Contains(orig, "<color=") {
		return "", "untranslated", false
	}
	k := normTyped(orig, false)
	if chosen, ok := pickBestPS1(r.ps1All[k], "", "ui"); ok {
		en := formatPS1ToSwitch(chosen.text, chosen.original, orig, nil, r.templates.Dictionary.Girls, r.templates.Dictionary.Clubs)
		if en != "" {
			return en, "ps1_1to1", true
		}
	}
	return "", "untranslated", false
}

func isKanjiPickerPage(s string) bool {
	runes := []rune(s)
	if len(runes) < 5 {
		return false
	}
	for _, r := range runes {
		if r < 0x4e00 || r > 0x9fff {
			return false
		}
	}
	return true
}

func isInternalKanaTable(s string) bool {
	runes := []rune(s)
	if len(runes) <= 1 {
		return true
	}
	for _, r := range runes {
		if r < 0x20 && r != '\n' && r != '\r' && r != '\t' {
			return true
		}
		if r == 0x3040 || r == 0x30a0 || r == 0x3100 {
			return true
		}
	}
	if len(runes) <= 8 {
		for i := 0; i < len(runes)-1; i++ {
			if runes[i] >= 0x3041 && runes[i] <= 0x3096 && runes[i+1] >= 0x30a1 && runes[i+1] <= 0x30f6 {
				return true
			}
		}
	}
	if len(runes) <= 3 {
		allKana := true
		hasSmall := false
		for _, r := range runes {
			if r < 0x3040 || r > 0x30ff {
				allKana = false
				break
			}
			if strings.ContainsRune("ぁぃぅぇぉゃゅょァィゥェォャュョ", r) {
				hasSmall = true
			}
		}
		if allKana && hasSmall {
			return true
		}
	}
	if len(runes) > 100 && !strings.ContainsAny(s, "。、\n") {
		return true
	}
	return false
}

func firstNonEmpty(lists ...[]ps1Entry) []ps1Entry {
	for _, l := range lists {
		if len(l) > 0 {
			return l
		}
	}
	return nil
}

func filterByTagCount(cands []ps1Entry, expected int, mustContain string) []ps1Entry {
	if len(cands) == 0 {
		return nil
	}
	var out []ps1Entry
	for _, e := range cands {
		if mustContain != "" && !strings.Contains(e.original, mustContain) {
			continue
		}
		if len(rxPS1PersonTag.FindAllString(e.original, -1)) == expected {
			out = append(out, e)
		}
	}
	return out
}

// ValidationSummary reports completeness and safety checks on translation/switch/.
type ValidationSummary struct {
	TemplatesTotal      int
	TemplatesTranslated int
	DeltaTotal          int
	DeltaTranslated     int
	Errors              []string
}

// ValidateSwitchCorpus checks translation/switch/{templates,delta}.json for
// schema integrity, preserved placeholders ({0}, {1}, ｛...｝, <color=...>),
// literal \n discipline on epilogue strings, and protection of engine keys.
func ValidateSwitchCorpus(root string) (ValidationSummary, error) {
	var sum ValidationSummary
	r, err := LoadResolver(root)
	if err != nil {
		return sum, err
	}

	sum.TemplatesTotal = len(r.templates.Templates)
	for _, t := range r.templates.Templates {
		if strings.TrimSpace(t.TextTemplate) == "" {
			continue
		}
		sum.TemplatesTranslated++
		for _, tag := range rxSwitchTag.FindAllString(t.PatternJP, -1) {
			if !strings.Contains(t.TextTemplate, tag) {
				sum.Errors = append(sum.Errors, fmt.Sprintf("templates.json %s: missing Switch tag %s", t.ID, tag))
			}
		}
		for _, slot := range []string{"{GIRL}", "{GIFT}"} {
			if strings.Contains(t.PatternJP, slot) && !strings.Contains(t.TextTemplate, slot) {
				sum.Errors = append(sum.Errors, fmt.Sprintf("templates.json %s: missing template slot %s", t.ID, slot))
			}
		}
		if strings.Contains(t.PatternJP, "{PLACE}") &&
			!strings.Contains(t.TextTemplate, "{PLACE}") &&
			!strings.Contains(t.TextTemplate, "{PLACE_AT}") &&
			!strings.Contains(t.TextTemplate, "{PLACE_FRONT}") {
			sum.Errors = append(sum.Errors, fmt.Sprintf("templates.json %s: missing {PLACE}/{PLACE_AT}/{PLACE_FRONT}", t.ID))
		}
		if strings.Contains(t.PatternJP, "{CLUB}") &&
			!strings.Contains(t.TextTemplate, "{CLUB}") &&
			!strings.Contains(t.TextTemplate, "{CLUB_THE}") {
			sum.Errors = append(sum.Errors, fmt.Sprintf("templates.json %s: missing {CLUB}/{CLUB_THE}", t.ID))
		}
	}

	allDelta := [][]SwitchDeltaItem{
		r.delta.UIStringTbl,
		r.delta.UIPrefabs,
		r.delta.MsgPackTables,
		r.delta.GlobalMetadata,
		r.delta.EventdataSpeakersAndLocations,
		r.delta.EventdataDelta,
	}
	for _, list := range allDelta {
		for _, it := range list {
			sum.DeltaTotal++
			if strings.TrimSpace(it.Text) == "" {
				continue
			}
			sum.DeltaTranslated++
			if it.Role == "speaker" && engineSpeakerKeys[it.Original] {
				sum.Errors = append(sum.Errors, fmt.Sprintf("delta.json %s: must not translate engine speaker key %q", it.ID, it.Original))
			}
			if it.Source == "global_metadata" && engineMetaKeys[it.Original] {
				sum.Errors = append(sum.Errors, fmt.Sprintf("delta.json %s: must not translate engine metadata key %q", it.ID, it.Original))
			}
			for _, tag := range rxSwitchTag.FindAllString(it.Original, -1) {
				if !strings.Contains(it.Text, tag) {
					sum.Errors = append(sum.Errors, fmt.Sprintf("delta.json %s: missing Switch tag %s", it.ID, tag))
				}
			}
			for _, arg := range rxCSArg.FindAllString(it.Original, -1) {
				if !strings.Contains(it.Text, arg) {
					sum.Errors = append(sum.Errors, fmt.Sprintf("delta.json %s: missing format placeholder %s", it.ID, arg))
				}
			}
			if rxColorOpen.MatchString(it.Original) {
				if strings.Count(it.Text, "<color=") != strings.Count(it.Original, "<color=") ||
					strings.Count(it.Text, "</color>") != strings.Count(it.Original, "</color>") {
					sum.Errors = append(sum.Errors, fmt.Sprintf("delta.json %s: unbalanced Unity <color> tags", it.ID))
				}
			}
			if it.LiteralBackslashN && strings.Contains(it.Text, "\n") {
				sum.Errors = append(sum.Errors, fmt.Sprintf("delta.json %s: must use literal \\\\n instead of raw newline", it.ID))
			}
			for _, r := range it.Text {
				if r == 0 || (unicode.IsControl(r) && r != '\n' && r != '\r' && r != '\t') {
					sum.Errors = append(sum.Errors, fmt.Sprintf("delta.json %s: invalid control character U+%04X", it.ID, r))
					break
				}
			}
		}
	}

	if len(sum.Errors) > 0 {
		return sum, fmt.Errorf("switch translation validation failed with %d error(s)", len(sum.Errors))
	}
	return sum, nil
}
