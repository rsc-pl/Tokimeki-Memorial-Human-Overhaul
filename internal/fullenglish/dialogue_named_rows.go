package fullenglish

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"strings"

	"tokimemo/internal/graphics"
	"tokimemo/internal/n20arch"
	nametables "tokimemo/internal/namepatch"
	"tokimemo/internal/script"
)

// Reservations are encoded width units, not the number of characters in
// the token. G is checked against the final source-authored name tables;
// P and p are bounded by the existing terminated 20/12-byte fields.
const (
	dialogueNameGWidth      = 20
	dialogueNamePWidth      = 18
	dialogueNameSmallPWidth = 10
)

type extendedDialoguePlan struct {
	text           string
	wire           []byte
	widths         []int
	compact, named bool
}

func namedDialogueCodes(s string) (string, bool) {
	codes := dialogueWrapControl.FindAllString(s, -1)
	if strings.ContainsAny(dialogueWrapControl.ReplaceAllString(s, ""), "{}") {
		return "", false
	}
	for _, c := range codes {
		if c != "{G}" && c != "{P}" && c != "{p}" {
			return "", false
		}
	}
	return strings.Join(codes, ""), true
}

// New named rows reserve the maximum allowed packed name, plus the exact
// padded surrounding literal wire. A row containing a name cannot use
// compact alternates; marker-free rows may do so independently.
func encodeNamedBodyRows(text string, limit int) ([]byte, []int, bool, bool) {
	var wire []byte
	var widths []int
	usedCompact := false
	lines := strings.Split(text, "\n")
	for i, row := range lines {
		rowLimit := dialogueRowLimit(limit, i, len(lines))
		if row == "" {
			return nil, nil, false, false
		}
		codes, ok := namedDialogueCodes(row)
		if !ok {
			return nil, nil, false, false
		}
		var raw []byte
		var width int
		if codes == "" {
			var ww []int
			var compact bool
			raw, ww, compact, ok = encodeBodyRows(row, rowLimit)
			if !ok || len(ww) != 1 {
				return nil, nil, false, false
			}
			width = ww[0]
			usedCompact = usedCompact || compact
		} else {
			var e error
			raw, _, e = script.EncodeEnglish(row, nil)
			if e != nil {
				return nil, nil, false, false
			}
			width = len(raw)
			for _, c := range dialogueWrapControl.FindAllString(row, -1) {
				switch c {
				case "{G}":
					width += dialogueNameGWidth - 1
				case "{P}":
					width += dialogueNamePWidth - 1
				case "{p}":
					width += dialogueNameSmallPWidth - 1
				}
			}
			if width > rowLimit {
				return nil, nil, false, false
			}
		}
		if i > 0 {
			wire = append(wire, 0x20)
		}
		wire = append(wire, raw...)
		widths = append(widths, width)
	}
	return wire, widths, usedCompact, true
}

// Only the three name substitutions are eligible to move across ordinary
// line breaks. Their ordered sequence and spelling are invariant across an
// utterance; labels, choices, skip and every other control remain excluded.
// Existing valid authored rows and the fixed-row path keep priority.
func expandNamedDialogueRecord(original, text string, limit int) (extendedDialoguePlan, bool) {
	return expandNamedDialogueRecordTo(original, text, limit, dialogueBodyRows)
}

func expandNamedDialogueRecordTo(original, text string, limit, maxRows int) (extendedDialoguePlan, bool) {
	var empty extendedDialoguePlan
	if len(text) == 0 || len(text) > 512 || limit < 2 || limit > script.MaxCells ||
		strings.ContainsAny(original, "\r\t") || strings.ContainsAny(text, "\r\t") ||
		strings.HasSuffix(strings.TrimRight(original, "\n"), "）") != strings.HasSuffix(strings.TrimRight(text, "\n "), ")") {
		return empty, false
	}
	before, ok := namedDialogueCodes(original)
	after, valid := namedDialogueCodes(text)
	if !ok || !valid || before == "" || before != after {
		return empty, false
	}
	for _, c := range []byte(dialogueWrapControl.ReplaceAllString(text, "")) {
		if c != '\n' && !graphics.Supported(c) {
			return empty, false
		}
	}
	oldRows := strings.Split(original, "\n")
	if len(oldRows) >= maxRows {
		return empty, false
	}
	for _, row := range oldRows {
		if strings.TrimSpace(row) == "" {
			return empty, false
		}
	}
	authored := strings.Split(text, "\n")
	if len(authored) > maxRows {
		return empty, false
	}
	var words []string
	breaks := map[int]bool{}
	for i, row := range authored {
		if row == "" || strings.HasPrefix(row, " ") || strings.HasSuffix(row, " ") || strings.Contains(row, "  ") {
			return empty, false
		}
		words = append(words, strings.Split(row, " ")...)
		if i+1 < len(authored) {
			breaks[len(words)] = true
		}
	}
	if len(words) > 100 {
		return empty, false
	}
	plan := func(adjusted string) (extendedDialoguePlan, bool) {
		wire, widths, compact, ok := encodeNamedBodyRows(adjusted, limit)
		codes, valid := namedDialogueCodes(adjusted)
		if !ok || !valid || codes != before || len(widths) <= len(oldRows) || len(widths) > maxRows ||
			strings.ReplaceAll(adjusted, "\n", " ") != strings.Join(words, " ") {
			return empty, false
		}
		return extendedDialoguePlan{adjusted, wire, widths, compact, true}, true
	}
	if len(authored) > len(oldRows) {
		if p, ok := plan(text); ok {
			return p, true
		}
	} else {
		_, widths, e := script.EncodeEnglish(text, nil)
		if e != nil {
			return empty, false
		}
		fit := script.Structure(text) == script.Structure(original)
		for _, w := range widths {
			if w > limit {
				fit = false
			}
		}
		if fit {
			return empty, false
		}
		if wrapped, changed, e := autoWrapDialogue(original, text, limit); e != nil {
			return empty, false
		} else if changed {
			// A newly wrapped row must have room for the expanded name,
			// not only its legacy estimated width.
			if _, _, _, ok := encodeNamedBodyRows(wrapped, limit); ok {
				return empty, false
			}
		}
	}
	minRows := len(oldRows) + 1
	if len(authored) > minRows {
		minRows = len(authored)
	}
	for _, allowCompact := range []bool{false, true} {
		for rows := minRows; rows <= maxRows; rows++ {
			type state struct {
				cost, next int
				valid      bool
			}
			dp := make([][]state, rows+1)
			for i := range dp {
				dp[i] = make([]state, len(words)+1)
			}
			dp[rows][len(words)] = state{valid: true}
			for row := rows - 1; row >= 0; row-- {
				for start := len(words) - 1; start >= row; start-- {
					for end := start + 1; end <= len(words)-(rows-row-1); end++ {
						if !dp[row+1][end].valid {
							continue
						}
						part := strings.Join(words[start:end], " ")
						if len(part) > limit*2+16 {
							break
						}
						_, ww, compact, ok := encodeNamedBodyRows(part, dialogueRowLimit(limit, row, rows))
						if !ok || len(ww) != 1 || (compact && !allowCompact) {
							continue
						}
						cost := dp[row+1][end].cost + (limit-ww[0])*(limit-ww[0])
						if end < len(words) && !breaks[end] {
							cost += 10000
						}
						if compact {
							cost += 100000
						}
						prev := dp[row][start]
						if !prev.valid || cost < prev.cost || (cost == prev.cost && end > prev.next) {
							dp[row][start] = state{cost, end, true}
						}
					}
				}
			}
			if !dp[0][0].valid {
				continue
			}
			var lines []string
			start := 0
			for row := 0; row < rows; row++ {
				end := dp[row][start].next
				lines = append(lines, strings.Join(words[start:end], " "))
				start = end
			}
			if start == len(words) {
				if p, ok := plan(strings.Join(lines, "\n")); ok {
					return p, true
				}
			}
		}
	}
	return empty, false
}

func planExtendedDialogueRecord(original, text string, limit int) (extendedDialoguePlan, bool) {
	if adjusted, ok := expandDialogueRecord(original, text, limit); ok {
		wire, widths, compact, valid := encodeNamedBodyRows(adjusted, limit)
		if valid {
			return extendedDialoguePlan{adjusted, wire, widths, compact, false}, true
		}
	}
	return expandNamedDialogueRecord(original, text, limit)
}

// The native G producer takes the source-authored short table or the
// special fixed name and appends the suffix stored in the executable. Check the final
// composed table and literal slots before publishing any new named rows.
// The check reads names and suffixes without modifying them.
func verifyNamedDialogueBudget(exe []byte) error {
	if len(exe) != 667648 {
		return fmt.Errorf("named dialogue executable geometry")
	}
	read := func(start, end int) (int, error) {
		if start < 0 || end > len(exe) || start >= end {
			return 0, fmt.Errorf("named dialogue source range")
		}
		n := bytes.IndexByte(exe[start:end], 0)
		if n <= 0 || n%2 != 0 {
			return 0, fmt.Errorf("named dialogue source terminator or pairing at %#x", start)
		}
		for _, c := range exe[start : start+n] {
			if c < 0xa0 || !graphics.Supported(c&0x7f) {
				return 0, fmt.Errorf("named dialogue source alphabet at %#x", start)
			}
		}
		return n, nil
	}
	special, e := read(0x6f37c, 0x6f384)
	if e != nil {
		return e
	}
	suffix1, e := read(0x6f384, 0x6f38c)
	if e != nil {
		return e
	}
	suffix2, e := read(0x6f38c, 0x6f394)
	if e != nil {
		return e
	}
	maxName, maxSuffix := special, suffix1
	if suffix2 > maxSuffix {
		maxSuffix = suffix2
	}
	const startPool = n20arch.ShortHookSpareRAM - nametables.Base
	const endPool = startPool + n20arch.ShortHookSpareBytes
	cursor := int(startPool)
	for i := 0; i < nametables.Entries; i++ {
		p := binary.LittleEndian.Uint32(exe[nametables.PointerTable+4*i:])
		if p != nametables.Base+uint32(cursor) || p >= nametables.Base+endPool {
			return fmt.Errorf("named dialogue short table pointer %d", i)
		}
		n, e := read(int(p-nametables.Base), int(endPool))
		if e != nil {
			return e
		}
		cursor += n + 1
		if n > maxName {
			maxName = n
		}
	}
	if maxName+maxSuffix > dialogueNameGWidth {
		return fmt.Errorf("named dialogue G reservation exceeded: source names and suffix require %d width units, reserved %d", maxName+maxSuffix, dialogueNameGWidth)
	}
	return nil
}
