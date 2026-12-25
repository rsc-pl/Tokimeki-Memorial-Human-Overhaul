package fullenglish

import (
	"strings"

	"tokimemo/internal/script"
)

// Three ordinary body rows use the native 48,64,80 presentation positions.
// An additional row must not extend past that body geometry. Text with
// controls or speaker prefixes remains on the original structural path.
const dialogueBodyRows = 3

// The animated advance hand can cover the right edge of the lower two
// visible rows at the final wait. Keep the upper row and earlier scroll
// history at their full width. Never enlarge a narrower resource.
func dialogueRowLimit(limit, row, count int) int {
	if row > 0 && row >= count-2 && limit > 26 {
		return 26
	}
	return limit
}

// encodeBodyRows validates a literal, nonempty sequence with the ordinary
// encoder first, and the compact font only when necessary.
func encodeBodyRows(text string, limit int) ([]byte, []int, bool, bool) {
	raw, widths, err := script.EncodeEnglish(text, nil)
	if err != nil {
		return nil, nil, false, false
	}
	fit := true
	for _, w := range widths {
		if w == 0 || w > limit {
			fit = false
		}
	}
	if fit {
		return raw, widths, false, true
	}
	raw, widths, _, ok := EncodeCompactDialogue(text, text, limit)
	return raw, widths, ok, ok
}

// expandDialogueRecord uses the existing native body area when a plain
// literal EVENT string outgrows its original one or two rows. Explicitly
// authored extra rows take precedence; otherwise retain the ordinary wrap
// and compact paths whenever they can fit the original row count.
func expandDialogueRecord(original, text string, limit int) (string, bool) {
	return expandDialogueRecordTo(original, text, limit, dialogueBodyRows)
}

func expandDialogueRecordTo(original, text string, limit, maxRows int) (string, bool) {
	if len(text) == 0 || len(text) > 512 || limit < 2 || limit > script.MaxCells ||
		strings.ContainsAny(original, "{}\r\t") || strings.ContainsAny(text, "{}\r\t") ||
		strings.HasSuffix(strings.TrimRight(original, "\n"), "）") != strings.HasSuffix(strings.TrimRight(text, "\n "), ")") {
		return text, false
	}
	oldRows := strings.Split(original, "\n")
	if len(oldRows) >= maxRows {
		return text, false
	}
	for _, s := range oldRows {
		if strings.TrimSpace(s) == "" {
			return text, false
		}
	}
	authored := strings.Split(text, "\n")
	var words []string
	breaks := map[int]bool{}
	for i, row := range authored {
		if row == "" || strings.HasPrefix(row, " ") || strings.HasSuffix(row, " ") || strings.Contains(row, "  ") {
			return text, false
		}
		words = append(words, strings.Split(row, " ")...)
		if i+1 < len(authored) {
			breaks[len(words)] = true
		}
	}
	if len(authored) > maxRows || len(words) > 100 {
		return text, false
	}
	if _, _, e := script.EncodeEnglish(text, nil); e != nil {
		return text, false
	}
	if len(authored) > len(oldRows) {
		if _, _, _, ok := encodeNamedBodyRows(text, limit); ok {
			return text, true
		}
	} else {
		if _, changed, e := autoWrapDialogue(original, text, limit); e != nil || changed {
			return text, false
		}
		if len(authored) == len(oldRows) {
			if _, _, compressed, ok := encodeBodyRows(text, limit); ok {
				if !compressed {
					return text, false
				}
				if _, _, _, safe := compactBankWire(original, text, limit); safe {
					return text, false
				}
			}
		}
	}
	minRows := len(oldRows) + 1
	if len(authored) > minRows {
		minRows = len(authored)
	}
	// Prefer a normal font across the available rows to introducing compact
	// glyphs, then choose the fewest rows and preserve authored word breaks.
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
						s := strings.Join(words[start:end], " ")
						if len(s) > limit*2 {
							break
						}
						_, ww, compact, ok := encodeBodyRows(s, dialogueRowLimit(limit, row, rows))
						if !ok || (compact && !allowCompact) || !dp[row+1][end].valid {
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
			wrapped := strings.Join(lines, "\n")
			if start == len(words) && strings.Join(lines, " ") == strings.Join(words, " ") {
				if _, _, _, ok := encodeNamedBodyRows(wrapped, limit); ok {
					return wrapped, true
				}
			}
		}
	}
	return text, false
}
