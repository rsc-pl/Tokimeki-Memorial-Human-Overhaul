package fullenglish

import (
	"fmt"
	"regexp"
	"strings"

	"tokimemo/internal/patchplan"
	"tokimemo/internal/script"
)

// Native dialogue resources, excluding menus, embedded executable text,
// lyrics, the telephone groups, and other specialized presentation paths.
func dialogueAutoWrapResource(file string) bool {
	if _, ok := lookupDialogueBank(file); ok {
		return true
	}
	if isBunkaDialogueBank(file) || isAuxRowGrowthBank(file) {
		return true
	}
	const prefix = "CDROM/SERIFU/"
	if !strings.HasPrefix(file, prefix) {
		return false
	}
	switch strings.TrimPrefix(file, prefix) {
	case "DATE_FU.BIN", "DATE_KI.BIN", "DATE_HI.BIN", "DATE_KA.BIN", "DATE_NI.BIN", "DATE_KO.BIN", "DATE_KY.BIN", "DATE_KG.BIN", "DATE_AS.BIN", "DATE_MI.BIN", "DATE_SA.BIN",
		"GASSHUKU.BIN", "GASSH_FU.BIN", "GEKO.BIN", "SHOGATU.BIN", "SHUGAKU.BIN", "G_BIRTH.BIN", "G_APPEAR.BIN", "G_INVITE.BIN", "XMAS.BIN", "VALEN.BIN", "WHITE.BIN", "HAGEMASI.BIN", "OMIMAI.BIN", "NYUBU.BIN":
		return true
	}
	return false
}

var dialogueWrapControl = regexp.MustCompile(`\{[A-Za-z]\}`)

// Separate only the native leading speaker marker. The translated label is
// copied verbatim and is never part of the word-wrap calculation.
func dialogueWrapLabel(text string) (string, string) {
	if len(text) < 3 || text[0] != '{' || !strings.ContainsRune("><-+", rune(text[1])) {
		return "", text
	}
	end := strings.IndexByte(text, '}')
	if end < 2 || strings.ContainsAny(text[2:end], "{}\n") {
		return "", text
	}
	return text[:end+1], text[end+1:]
}

func dialogueWrapCodes(s string) string {
	return strings.Join(dialogueWrapControl.FindAllString(s, -1), "")
}

// Preserve valid authored geometry byte-for-byte. Only when the normal width
// or row check would fail, distribute words among the existing native rows.
// A choice, skip, nonordinary whitespace, malformed token or empty source
// row is not a paragraph. Those records retain their original validation.
func autoWrapDialogue(original, text string, limit int) (string, bool, error) {
	if text == "" {
		return text, false, nil
	}
	if limit <= 0 {
		return text, false, fmt.Errorf("invalid dialogue width %d", limit)
	}
	_, widths, e := script.EncodeEnglish(text, nil)
	if e != nil {
		return text, false, nil
	}
	fits := script.Structure(original) == script.Structure(text)
	for _, w := range widths {
		if w > limit {
			fits = false
		}
	}
	if fits {
		return text, false, nil
	}
	if len(text) > 4096 || len(original) > 4096 {
		return text, false, nil
	}
	orgLabel, orgBody := dialogueWrapLabel(original)
	enLabel, enBody := dialogueWrapLabel(text)
	if (orgLabel == "") != (enLabel == "") || (orgLabel != "" && orgLabel[1] != enLabel[1]) {
		return text, false, nil
	}
	if strings.ContainsAny(enBody, "\r\t") || strings.ContainsAny(orgBody, "\r\t") ||
		strings.Contains(orgBody, "{q}") || strings.Contains(orgBody, "{n}") ||
		strings.Contains(enBody, "{q}") || strings.Contains(enBody, "{n}") {
		return text, false, nil
	}
	orgRows := strings.Split(orgBody, "\n")
	if len(orgRows) < 2 || len(orgRows) > 32 {
		return text, false, nil
	}
	for _, row := range orgRows {
		if strings.TrimSpace(row) == "" {
			return text, false, nil
		}
	}
	authored := strings.Split(enBody, "\n")
	// Ordinary ASCII spaces between words are the only legal break points.
	// In particular, preserve explicit indentation, padded labels and pauses.
	var words []string
	breaks := map[int]bool{}
	for i, row := range authored {
		if row == "" || strings.HasPrefix(row, " ") || strings.HasSuffix(row, " ") || strings.Contains(row, "  ") {
			return text, false, nil
		}
		for _, w := range strings.Split(row, " ") {
			if strings.ContainsAny(dialogueWrapControl.ReplaceAllString(w, ""), "{}") {
				return text, false, nil
			}
			words = append(words, w)
		}
		if i+1 < len(authored) {
			breaks[len(words)] = true
		}
	}
	if len(words) < len(orgRows) || len(words) > 512 {
		return text, false, nil
	}
	// The sequence is compared without sorting. In addition to the planner's
	// per-row marker inventory, never shift a source marker to another row.
	if dialogueWrapCodes(orgBody) != dialogueWrapCodes(enBody) {
		return text, false, nil
	}
	// Each state contains the minimum-cost legal suffix partition. Encode every
	// candidate with the real pair codec, including dynamic-name reservations.
	// Existing authored break points are preferred over balance. No word split.
	type state struct {
		cost, next int
		ok         bool
	}
	dp := make([][]state, len(orgRows)+1)
	for i := range dp {
		dp[i] = make([]state, len(words)+1)
	}
	dp[len(orgRows)][len(words)] = state{ok: true}
	const breakCost = 1000000
	for row := len(orgRows) - 1; row >= 0; row-- {
		sourceCodes := dialogueWrapCodes(orgRows[row])
		for start := len(words) - 1; start >= row; start-- {
			var segment strings.Builder
			for end := start + 1; end <= len(words)-(len(orgRows)-row-1); end++ {
				if end > start+1 {
					segment.WriteByte(' ')
				}
				segment.WriteString(words[end-1])
				s := segment.String()
				candidate := s
				if row == 0 {
					candidate = enLabel + s
				}
				_, ws, err := script.EncodeEnglish(candidate, nil)
				if err != nil || len(ws) != 1 {
					continue
				}
				if ws[0] > dialogueRowLimit(limit, row, len(orgRows)) {
					break
				}
				if dialogueWrapCodes(s) != sourceCodes || !dp[row+1][end].ok {
					continue
				}
				missing := 0
				if end < len(words) && !breaks[end] {
					missing = breakCost
				}
				unused := limit - ws[0]
				cost := missing + unused*unused + dp[row+1][end].cost
				prev := dp[row][start]
				if !prev.ok || cost < prev.cost || (cost == prev.cost && end > prev.next) {
					dp[row][start] = state{cost, end, true}
				}
			}
		}
	}
	if !dp[0][0].ok {
		return text, false, nil
	}
	lines := make([]string, 0, len(orgRows))
	start := 0
	for row := 0; row < len(orgRows); row++ {
		end := dp[row][start].next
		if end <= start || end > len(words) {
			return text, false, fmt.Errorf("dialogue wrap partition readback")
		}
		lines = append(lines, strings.Join(words[start:end], " "))
		start = end
	}
	wrapped := enLabel + strings.Join(lines, "\n")
	_, ww, e := script.EncodeEnglish(wrapped, nil)
	if e != nil || start != len(words) || len(ww) != len(orgRows) || script.Structure(wrapped) != script.Structure(original) ||
		strings.Join(lines, " ") != strings.Join(words, " ") || dialogueWrapCodes(wrapped) != dialogueWrapCodes(text) {
		return text, false, fmt.Errorf("dialogue wrap readback failed")
	}
	for i, w := range ww {
		if w > dialogueRowLimit(limit, i, len(ww)) {
			return text, false, fmt.Errorf("dialogue wrap width readback")
		}
	}
	return wrapped, wrapped != text, nil
}

// Copy only the blocks that actually change. The input corpus and the
// caller's loaded records remain untouched; normal source/pointer validation
// still executes in the subsequent packing stage.
func autoWrapDialogueBatch(batch patchplan.Batch) (patchplan.Batch, int, error) {
	result := batch
	result.Dialogue = append([]script.DialogueBlock(nil), batch.Dialogue...)
	count := 0
	for i, b := range batch.Dialogue {
		if !dialogueAutoWrapResource(b.File) {
			continue
		}
		max := b.MaxCells
		if max == 0 {
			max = script.MaxCells
		}
		copied := false
		for k, l := range b.Lines {
			// Explicit extra body rows and long literal paragraphs are
			// handled transactionally by the event bank planner.
			if _, known, _ := lookupDialogueLayoutBank(b.File); known {
				if _, extra := planBankDialogueRecord(b.File, l.Original, l.Text, max, true); extra {
					continue
				}
			}
			if isBunkaDialogueBank(b.File) {
				if _, extra := planBunkaDialogueRecord(b.File, l.Original, l.Text, max, true); extra {
					continue
				}
			}
			if isAuxRowGrowthBank(b.File) {
				if _, extra := planAuxDialogueRecord(b.File, l.Original, l.Text, max, true); extra {
					continue
				}
			}
			wrapped, changed, e := autoWrapDialogue(l.Original, l.Text, max)
			if e != nil {
				return batch, 0, fmt.Errorf("%s %s @ %#x: %w", b.Source, b.File, l.Offset, e)
			}
			if !changed {
				continue
			}
			if !copied {
				result.Dialogue[i].Lines = append([]script.DialogueLine(nil), b.Lines...)
				copied = true
			}
			result.Dialogue[i].Lines[k].Text = wrapped
			count++
		}
	}
	return result, count, nil
}
