package fullenglish

import (
	"bytes"
	"strings"

	"tokimemo/internal/ps1"
	"tokimemo/internal/script"
)

const (
	// Initial complete wire bound including NUL. Each of the three alternatives
	// may use up to three rows.
	dateReplyWrapEncodedLimit = 255
	dateReplyWrapMaxRowCells  = 24
	dateReplyWrapMaxAltRows   = 3
	dateReplyWrapShortNameMax = 8
)

type dateReplyBankMeta struct {
	resource, source string
	base             uint32
	lba              int64
	count            int
	size             int64
	selector         int
	sha256           string
}

var dateReplyBankMetas = [...]dateReplyBankMeta{
	{"CDROM/SERIFU/DATE_FU.BIN", "shiori_dates.json", dialogueBase, 44329, 23, 47104, 0, "667597bc307eaa52ef3f11d83e6850048f9e94831578527b58f12cb48256c005"},
	{"CDROM/SERIFU/DATE_KI.BIN", "mio_dates.json", dialogueBase, 44418, 24, 49152, 1, "221b58aa6bd996a64dbf61a0c08a5ed300b9003fe1f7f1187f9cc424649cf074"},
	{"CDROM/SERIFU/DATE_HI.BIN", "yuina_dates.json", dialogueBase, 44352, 21, 43008, 2, "7586d0ceb898e484a10c5e49f6b5501ec0eae55d5846ac4cd0f32c99839a5b52"},
	{"CDROM/SERIFU/DATE_KA.BIN", "ayako_dates.json", dialogueBase, 44373, 22, 45056, 3, "f7d3c4a7cf2d1c02c51fc981861bc7f414e1bfd41e9767a9116f9067c263540a"},
	{"CDROM/SERIFU/DATE_NI.BIN", "saki_dates.json", dialogueBase, 44507, 22, 45056, 4, "e34fc63acbbccb109b210a3027dbe65dba1da7331f24419a0271e97e23583097"},
	{"CDROM/SERIFU/DATE_KO.BIN", "yukari_dates.json", dialogueBase, 44442, 23, 47104, 5, "8c37969a2ce464e5467de7941f2a4350b56337bb3f7417a47cedb25a11e7c894"},
	{"CDROM/SERIFU/DATE_KY.BIN", "nozomi_dates.json", dialogueBase, 44465, 21, 43008, 6, "24f09f4921c7a35ade1aaa9fb3a5f068a748129eefffb5f7c25bbd877259e07d"},
	{"CDROM/SERIFU/DATE_KG.BIN", "mira_dates.json", dialogueBase, 44395, 23, 47104, 7, "6ba9533d0c937edb37568646809cf986cfcf8fad3318448a99fc304c7403038e"},
	{"CDROM/SERIFU/DATE_AS.BIN", "yuko_dates.json", dialogueBase, 44309, 20, 40960, 8, "f2d9b1339cf4bd85b0200bf6d73a086d552f7976af2b396546c605d4e0d2afd7"},
	{"CDROM/SERIFU/DATE_MI.BIN", "megumi_dates.json", dialogueBase, 44486, 21, 43008, 9, "8974457edf3c29436b950aeb38d34708cfb0580184d5d7db719dc281b834040d"},
	{"CDROM/SERIFU/DATE_SA.BIN", "yumi_dates.json", dialogueBase, 44529, 22, 45056, 10, "6f0fe0aa594ea1debaa9545247ebd3b68daea9843ab952e3b74c37084929b7d3"},
}

func dateReplyBankMetaFor(path string) (dateReplyBankMeta, bool) {
	for _, meta := range dateReplyBankMetas {
		if meta.resource == path {
			return meta, true
		}
	}
	return dateReplyBankMeta{}, false
}

// For n encoded speaker bytes, the body starts at X = -86 + 4*n.
// At n = 8, 24 encoded units give an endpoint of -54 + 12*16 = 138
// as a CPU-side upper estimate, not a pixel-safety claim.
func dateReplyWrapSpeaker(deferred []longNameDeferredName, selector int) bool {
	text, matches := "", 0
	for _, name := range deferred {
		if name.kind == "short" && name.index == selector {
			matches++
			text = name.entry.Text
		}
	}
	if matches != 1 || text == "" || strings.TrimSpace(text) != text || len(text) > dateReplyWrapShortNameMax {
		return false
	}
	encoded, err := (&script.PairEncoder{}).Encode(text)
	return err == nil && len(encoded) > 0 && len(encoded) <= dateReplyWrapShortNameMax
}

func dateReplyWrapThoughtAllowed(original, text string) bool {
	return strings.HasSuffix(strings.TrimRight(original, "\n"), "）") == strings.HasSuffix(strings.TrimRight(text, "\n "), ")")
}

func dateReplyWrapRowsLiteral(text string, maxRows int) bool {
	if text == "" || strings.ContainsAny(text, "{}") || strings.ContainsAny(text, "\r\t") {
		return false
	}
	rows := strings.Split(text, "\n")
	if len(rows) < 1 || len(rows) > maxRows {
		return false
	}
	for _, row := range rows {
		if row == "" || row != strings.TrimSpace(row) || strings.Contains(row, "  ") {
			return false
		}
		for i := 0; i < len(row); i++ {
			if row[i] < 0x20 || row[i] > 0x7e {
				return false
			}
		}
	}
	return true
}

func dateReplyWrapOriginalGrammar(original string) bool {
	if original == "" || strings.Count(original, "{q}") != 2 || strings.ContainsAny(original, "\r\t") ||
		strings.ContainsAny(strings.ReplaceAll(original, "{q}", ""), "{}") {
		return false
	}
	alts := strings.Split(original, "{q}")
	if len(alts) != 3 {
		return false
	}
	for _, alt := range alts {
		rows := strings.Split(alt, "\n")
		if len(rows) < 1 || len(rows) > dateReplyWrapMaxAltRows {
			return false
		}
		for _, row := range rows {
			if strings.TrimSpace(row) == "" || row != strings.TrimSpace(row) || strings.Contains(row, "  ") {
				return false
			}
			for _, r := range row {
				if r < 0x20 || r == 0x7f {
					return false
				}
			}
		}
	}
	return true
}

func dateReplyWrapEnglishGrammar(text string) bool {
	if text == "" || strings.Count(text, "{q}") != 2 || strings.ContainsAny(strings.ReplaceAll(text, "{q}", ""), "{}") {
		return false
	}
	alts := strings.Split(text, "{q}")
	if len(alts) != 3 {
		return false
	}
	for _, alt := range alts {
		if !dateReplyWrapRowsLiteral(alt, dateReplyWrapMaxAltRows) {
			return false
		}
	}
	return true
}

func dateReplyWrapCompatible(original, text string) bool {
	if !dateReplyWrapThoughtAllowed(original, text) {
		return false
	}
	originalAlts, textAlts := strings.Split(original, "{q}"), strings.Split(text, "{q}")
	if len(originalAlts) != 3 || len(textAlts) != 3 {
		return false
	}
	for i := range originalAlts {
		originalRows := strings.Split(originalAlts[i], "\n")
		textRows := strings.Split(textAlts[i], "\n")
		if len(originalRows) < 1 || len(originalRows) > dateReplyWrapMaxAltRows ||
			len(textRows) < len(originalRows) || len(textRows) > dateReplyWrapMaxAltRows ||
			!dateReplyWrapThoughtAllowed(originalAlts[i], textAlts[i]) {
			return false
		}
	}
	return true
}

func dateReplyWrapGrammar(original, text string) bool {
	return dateReplyWrapOriginalGrammar(original) && dateReplyWrapEnglishGrammar(text) && dateReplyWrapCompatible(original, text)
}

type dateReplyPlan struct {
	text               string
	changed, extraRows bool
}

func dateReplyWrapAlternativeValid(originalAlt, textAlt, wrapped string, rowLimit int) bool {
	if !dateReplyWrapRowsLiteral(wrapped, dateReplyWrapMaxAltRows) {
		return false
	}
	rows := strings.Split(wrapped, "\n")
	if len(rows) < len(strings.Split(originalAlt, "\n")) || len(rows) < len(strings.Split(textAlt, "\n")) || len(rows) > dateReplyWrapMaxAltRows {
		return false
	}
	if !dateReplyWrapThoughtAllowed(originalAlt, wrapped) ||
		strings.ReplaceAll(textAlt, "\n", " ") != strings.ReplaceAll(wrapped, "\n", " ") {
		return false
	}
	_, widths, err := script.EncodeEnglish(wrapped, nil)
	if err != nil || len(widths) != len(rows) {
		return false
	}
	for _, width := range widths {
		if width > rowLimit {
			return false
		}
	}
	return true
}

func planDateReplyAlternative(originalAlt, textAlt string, rowLimit int) (dateReplyPlan, bool) {
	originalRows, textRows := strings.Split(originalAlt, "\n"), strings.Split(textAlt, "\n")
	if len(originalRows) < 1 || len(originalRows) > dateReplyWrapMaxAltRows ||
		len(textRows) < len(originalRows) || len(textRows) > dateReplyWrapMaxAltRows {
		return dateReplyPlan{}, false
	}
	minRows := max(len(originalRows), len(textRows))
	for rows := minRows; rows <= dateReplyWrapMaxAltRows; rows++ {
		proxy := originalAlt
		if rows > len(originalRows) {
			proxy += strings.Repeat("\nx", rows-len(originalRows))
		}
		wrapped, _, err := autoWrapDialogue(proxy, textAlt, rowLimit)
		if err != nil || len(strings.Split(wrapped, "\n")) != rows ||
			!dateReplyWrapAlternativeValid(originalAlt, textAlt, wrapped, rowLimit) {
			continue
		}
		return dateReplyPlan{text: wrapped, changed: wrapped != textAlt, extraRows: rows > len(originalRows)}, true
	}
	return dateReplyPlan{}, false
}

func planDateReplyText(original, text string, limit int) (dateReplyPlan, bool) {
	plan := dateReplyPlan{text: text}
	if limit <= 0 || limit > script.MaxCells || !dateReplyWrapGrammar(original, text) {
		return plan, false
	}
	rowLimit := min(limit, dateReplyWrapMaxRowCells)
	originalAlts, textAlts := strings.Split(original, "{q}"), strings.Split(text, "{q}")
	widthsByAlt := make([][]int, len(textAlts))
	triggered := false
	for i := range textAlts {
		rows := strings.Split(textAlts[i], "\n")
		_, widths, err := script.EncodeEnglish(textAlts[i], nil)
		if err != nil || len(widths) != len(rows) {
			return plan, false
		}
		widthsByAlt[i] = widths
		if len(rows) > len(strings.Split(originalAlts[i], "\n")) {
			triggered = true
		}
		for _, width := range widths {
			if width > limit {
				triggered = true
			}
		}
	}
	if !triggered {
		return plan, false
	}
	outAlts := make([]string, 3)
	extraRows := false
	for i := range originalAlts {
		originalAlt, textAlt := originalAlts[i], textAlts[i]
		widths := widthsByAlt[i]
		overflow := false
		for _, width := range widths {
			if width > limit {
				overflow = true
				break
			}
		}
		textRows := len(strings.Split(textAlt, "\n"))
		if !overflow && textRows == len(strings.Split(originalAlt, "\n")) {
			outAlts[i] = textAlt
			continue
		}
		altPlan, ok := planDateReplyAlternative(originalAlt, textAlt, rowLimit)
		if !ok {
			return plan, false
		}
		outAlts[i] = altPlan.text
		if len(strings.Split(altPlan.text, "\n")) > len(strings.Split(originalAlt, "\n")) {
			extraRows = true
		}
	}
	wrapped := strings.Join(outAlts, "{q}")
	if !dateReplyWrapGrammar(original, wrapped) || !dateReplyWrapThoughtAllowed(original, wrapped) {
		return plan, false
	}
	for i := range outAlts {
		if outAlts[i] != textAlts[i] &&
			strings.ReplaceAll(textAlts[i], "\n", " ") != strings.ReplaceAll(outAlts[i], "\n", " ") {
			return plan, false
		}
		if !dateReplyWrapThoughtAllowed(originalAlts[i], outAlts[i]) {
			return plan, false
		}
	}
	wire, widths, err := script.EncodeEnglish(wrapped, nil)
	if err != nil || len(wire)+1 > dateReplyWrapEncodedLimit {
		return plan, false
	}
	for _, width := range widths {
		if width > limit {
			return plan, false
		}
	}
	plan.text, plan.changed, plan.extraRows = wrapped, wrapped != text, extraRows
	return plan, true
}

func dateReplyWrapSourceWire(original []byte, line script.DialogueLine) bool {
	if line.Offset < 0 || line.Offset >= len(original)-4 {
		return false
	}
	raw, err := script.EncodeOriginal(line.Original)
	if err != nil || len(raw) == 0 || len(raw) >= len(original)-4-line.Offset {
		return false
	}
	end := line.Offset + len(raw)
	return bytes.Equal(original[line.Offset:end], raw) && original[end] == 0
}

func dateReplyWrapModesAuthorized(original []byte, idx *script.WordIndex, modes map[int]byte, offset int) bool {
	if original == nil || idx == nil || modes == nil || offset < 0 || offset >= len(original)-4 {
		return false
	}
	pointers := script.FindPointers(original, dialogueBase, uint32(offset))
	if len(pointers) != 1 || modes[pointers[0]] != 2 {
		return false
	}
	return len(idx.CodeReferences(dialogueBase, uint32(offset), 8)) == 0
}

func dateReplyWrapBankAuthorized(original []byte, bank dialogueBank, block script.DialogueBlock, meta dateReplyBankMeta) bool {
	canonical, known, event := lookupDialogueLayoutBank(meta.resource)
	if !known || event || block.File != meta.resource ||
		canonical.path != meta.resource || canonical.lba != meta.lba ||
		canonical.count != meta.count || canonical.selector != meta.selector ||
		meta.size != int64(meta.count*ps1.DataSize) || meta.base != dialogueBase ||
		bank.path != meta.resource || bank.lba != meta.lba || bank.count != meta.count || bank.selector != meta.selector ||
		block.Base != meta.base || block.Source != meta.source ||
		int64(len(original)) != meta.size || !script.HasChecksum(original) || fullHash(original) != meta.sha256 {
		return false
	}
	return true
}

type dateReplyAuthorization struct {
	resource, source, sha256 string
	base                     uint32
	plans                    map[int]dateReplyPlan
}

func (a *dateReplyAuthorization) matches(original []byte, block script.DialogueBlock) bool {
	if a == nil || len(a.plans) == 0 || original == nil || block.File == "" || block.Source == "" ||
		a.resource != block.File || a.source != block.Source || a.base != block.Base ||
		!script.HasChecksum(original) || a.sha256 != fullHash(original) {
		return false
	}
	meta, ok := dateReplyBankMetaFor(block.File)
	if !ok || meta.resource != a.resource || meta.source != a.source || meta.base != a.base ||
		meta.size != int64(len(original)) || meta.sha256 != a.sha256 {
		return false
	}
	canonical, known, event := lookupDialogueLayoutBank(block.File)
	return known && !event && canonical.path == meta.resource && canonical.lba == meta.lba &&
		canonical.count == meta.count && canonical.selector == meta.selector
}

func planDateReplyBank(original []byte, bank dialogueBank, block script.DialogueBlock, deferred []longNameDeferredName, idx *script.WordIndex, loadModes func() (map[int]byte, error)) (*dateReplyAuthorization, int, int) {
	meta, ok := dateReplyBankMetaFor(block.File)
	if !ok || !dateReplyWrapBankAuthorized(original, bank, block, meta) || !dateReplyWrapSpeaker(deferred, bank.selector) {
		return nil, 0, 0
	}
	limit := block.MaxCells
	if limit == 0 {
		limit = script.MaxCells
	}
	if limit <= 0 || limit > script.MaxCells {
		return nil, 0, 0
	}
	lineCounts := map[int]int{}
	for _, line := range block.Lines {
		lineCounts[line.Offset]++
		if lineCounts[line.Offset] != 1 {
			return nil, 0, 0
		}
	}
	type pending struct {
		offset int
		plan   dateReplyPlan
	}
	var candidates []pending
	for _, line := range block.Lines {
		if line.Text == "" || lineCounts[line.Offset] != 1 || !dateReplyWrapSourceWire(original, line) {
			continue
		}
		textPlan, ok := planDateReplyText(line.Original, line.Text, limit)
		if !ok || (textPlan.text == line.Text && !textPlan.extraRows) {
			continue
		}
		candidates = append(candidates, pending{line.Offset, textPlan})
	}
	if len(candidates) == 0 {
		return nil, 0, 0
	}
	modes, err := loadModes()
	if err != nil || modes == nil {
		return nil, 0, 0
	}
	authorization := &dateReplyAuthorization{resource: block.File, source: block.Source, base: block.Base, sha256: meta.sha256, plans: map[int]dateReplyPlan{}}
	wrapped, extra := 0, 0
	for _, candidate := range candidates {
		if !dateReplyWrapModesAuthorized(original, idx, modes, candidate.offset) {
			continue
		}
		authorization.plans[candidate.offset] = candidate.plan
		if candidate.plan.changed {
			wrapped++
		}
		if candidate.plan.extraRows {
			extra++
		}
	}
	if len(authorization.plans) == 0 {
		return nil, 0, 0
	}
	return authorization, wrapped, extra
}

func authenticateMode2Recoverable(original []byte, bank dialogueBank, block script.DialogueBlock, idx *script.WordIndex, modes map[int]byte) map[int]bool {
	meta, ok := dateReplyBankMetaFor(block.File)
	if !ok || modes == nil || !dateReplyWrapBankAuthorized(original, bank, block, meta) {
		return nil
	}
	lineCounts := map[int]int{}
	for _, line := range block.Lines {
		lineCounts[line.Offset]++
		if lineCounts[line.Offset] != 1 {
			return nil
		}
	}
	eligible := map[int]bool{}
	for _, line := range block.Lines {
		if line.Text == "" || !dateReplyWrapSourceWire(original, line) ||
			!dateReplyWrapModesAuthorized(original, idx, modes, line.Offset) ||
			!dateReplyWrapGrammar(line.Original, line.Text) {
			continue
		}
		eligible[line.Offset] = true
	}
	if len(eligible) == 0 {
		return nil
	}
	return eligible
}

func dateReplyWrapPlanValid(originalText, input string, plan dateReplyPlan, limit int) bool {
	if plan.text == "" || limit <= 0 || limit > script.MaxCells ||
		!dateReplyWrapGrammar(originalText, plan.text) || !dateReplyWrapThoughtAllowed(originalText, plan.text) ||
		(plan.text != input) != plan.changed ||
		!dateReplyWrapGrammar(originalText, input) {
		return false
	}
	originalAlts, inputAlts, planAlts := strings.Split(originalText, "{q}"), strings.Split(input, "{q}"), strings.Split(plan.text, "{q}")
	if len(originalAlts) != 3 || len(inputAlts) != 3 || len(planAlts) != 3 {
		return false
	}
	rowLimit := min(limit, dateReplyWrapMaxRowCells)
	anyExtra := false
	for i := range originalAlts {
		originalRows := strings.Split(originalAlts[i], "\n")
		inputRows := strings.Split(inputAlts[i], "\n")
		planRows := strings.Split(planAlts[i], "\n")
		if len(planRows) < len(originalRows) || len(planRows) > dateReplyWrapMaxAltRows ||
			len(planRows) < len(inputRows) || len(inputRows) < len(originalRows) || len(inputRows) > dateReplyWrapMaxAltRows {
			return false
		}
		if len(planRows) > len(originalRows) {
			anyExtra = true
		}
		_, inputWidths, err := script.EncodeEnglish(inputAlts[i], nil)
		if err != nil {
			return false
		}
		triggered := len(inputRows) > len(originalRows)
		for _, width := range inputWidths {
			if width > limit {
				triggered = true
			}
		}
		if !triggered {
			if planAlts[i] != inputAlts[i] {
				return false
			}
			continue
		}
		if !dateReplyWrapAlternativeValid(originalAlts[i], inputAlts[i], planAlts[i], rowLimit) {
			return false
		}
	}
	if plan.extraRows != anyExtra {
		return false
	}
	wire, widths, err := script.EncodeEnglish(plan.text, nil)
	if err != nil || len(wire)+1 > dateReplyWrapEncodedLimit {
		return false
	}
	for _, width := range widths {
		if width > limit {
			return false
		}
	}
	return true
}
