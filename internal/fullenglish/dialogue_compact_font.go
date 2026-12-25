package fullenglish

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"strings"

	"tokimemo/internal/graphics"
	"tokimemo/internal/script"
)

// Each alternate half glyph is a deliberately narrow two-letter design.
// These exact byte values are absent from the existing supported alphabet.
// The ordinary font, native pair renderer and its slot advance are unchanged.
type dialogueLigature struct {
	code byte
	pair string
}

var dialogueLigatures = []dialogueLigature{
	{0xa4, "in"}, {0xaa, "ll"}, {0xbc, "it"}, {0xbd, "al"}, {0xbe, "hi"}, {0xc0, "is"},
	{0xdb, "el"}, {0xdc, "le"}, {0xdd, "ri"}, {0xde, "ti"}, {0xdf, "li"}, {0xe0, "ly"},
}

// Seven pixel body height, including ascenders; i and l are one
// pixel stems, separated from their three-pixel partner by a clear column.
// Rows sit at the existing font's body baseline. No ordinary glyph is replaced.
var dialogueMiniLetters = map[byte][]string{
	'i': {" ", "#", " ", "#", "#", "#", "#", "#", "#", " "},
	'l': {"#", "#", "#", "#", "#", "#", "#", "#", "#", " "},
	'n': {"   ", "   ", "   ", "## ", "# #", "# #", "# #", "# #", "# #", "   "},
	't': {"   ", " # ", " # ", "###", " # ", " # ", " # ", " # ", " ##", "   "},
	'a': {"   ", "   ", "   ", " ##", "  #", " ##", "# #", "# #", " ##", "   "},
	'h': {"#  ", "#  ", "#  ", "## ", "# #", "# #", "# #", "# #", "# #", "   "},
	's': {"   ", "   ", "   ", " ##", "#  ", "#  ", " # ", "  #", "## ", "   "},
	'e': {"   ", "   ", "   ", " # ", "# #", "###", "#  ", "#  ", " ##", "   "},
	'r': {"   ", "   ", "   ", "# #", "## ", "#  ", "#  ", "#  ", "#  ", "   "},
	'y': {"   ", "   ", "   ", "# #", "# #", "# #", " ##", "  #", "# #", " # "},
}

func dialogueLigatureRows(pair string) ([12]byte, error) {
	var out [12]byte
	if len(pair) != 2 {
		return out, fmt.Errorf("invalid compact letter pair")
	}
	a, b := dialogueMiniLetters[pair[0]], dialogueMiniLetters[pair[1]]
	if len(a) != 10 || len(b) != 10 {
		return out, fmt.Errorf("invalid compact letter")
	}
	w0, w1 := len(a[0]), len(b[0])
	if w0+w1+1 > 5 {
		return out, fmt.Errorf("compact letter pair exceeds half glyph")
	}
	// Keep the digram centered in the five-pixel half slot.
	start := (5 - w0 - w1 - 1) / 2
	for y := 0; y < 10; y++ {
		if len(a[y]) != w0 || len(b[y]) != w1 {
			return out, fmt.Errorf("inconsistent compact letter width")
		}
		for _, l := range []struct {
			s string
			x int
		}{{a[y], start}, {b[y], start + w0 + 1}} {
			for x, c := range []byte(l.s) {
				if c != ' ' && c != '#' {
					return out, fmt.Errorf("invalid compact letter pixel")
				}
				if c == '#' {
					out[y+1] |= 1 << uint(4-l.x-x)
				}
			}
		}
	}
	return out, nil
}

// InstallDialogueCompactFont changes only previously empty, unsupported
// entries of the installed narrow font. It does not allocate new RAM,
// overwrite the name tail or modify a renderer instruction.
func InstallDialogueCompactFont(exe []byte) ([]byte, error) {
	site, hook, font, scratch, e := graphics.RendererBuild()
	const base = 0x80040800
	const fontAt = 0x8004b778 - base
	const hookAt = 0x8004443c - base
	const siteAt = 0x8004f2cc - base
	if e != nil || scratch != 0x8004451c || len(exe) < siteAt+len(site) || len(exe) < fontAt+len(font) ||
		len(exe) < hookAt+len(hook) || !bytes.Equal(exe[siteAt:siteAt+len(site)], site) ||
		!bytes.Equal(exe[hookAt:hookAt+len(hook)], hook) || !bytes.Equal(exe[fontAt:fontAt+len(font)], font) {
		return nil, fmt.Errorf("compact dialogue font preimage mismatch")
	}
	out := bytes.Clone(exe)
	seen := map[byte]bool{}
	for _, l := range dialogueLigatures {
		if l.code < 0xa0 || l.code > 0xfa || l.code == 0xa3 || seen[l.code] || graphics.Supported(l.code&0x7f) {
			return nil, fmt.Errorf("compact dialogue font code collision")
		}
		seen[l.code] = true
		at := fontAt + int(l.code-0xa0)*8
		if !allZeroGrowth(out[at : at+8]) {
			return nil, fmt.Errorf("compact dialogue font slot occupied")
		}
		rows, e := dialogueLigatureRows(l.pair)
		if e != nil {
			return nil, e
		}
		var words [2]uint32
		for y, v := range rows {
			words[y/6] |= uint32(v) << uint(5*(y%6))
		}
		binary.LittleEndian.PutUint32(out[at:], words[0])
		binary.LittleEndian.PutUint32(out[at+4:], words[1])
	}
	return out, nil
}

// compactLiteralLine chooses the minimum number of nonoverlapping digrams
// needed to satisfy the native encoded width. Pair padding is still counted.
func compactLiteralLine(text string, limit int) ([]byte, int, bool) {
	if len(text) > 256 || limit < 2 || limit > script.MaxCells {
		return nil, 0, false
	}
	for _, c := range []byte(text) {
		if c < 0x20 || c >= 0x7f || !graphics.Supported(c) {
			return nil, 0, false
		}
	}
	need := len(text) - (limit/2)*2
	if need <= 0 {
		return nil, 0, false
	}
	codes := map[string]byte{}
	reverse := map[byte]string{}
	for _, d := range dialogueLigatures {
		codes[d.pair] = d.code
		reverse[d.code] = d.pair
	}
	// Maximum independent digrams in each remaining suffix.
	best := make([]int, len(text)+2)
	for i := len(text) - 1; i >= 0; i-- {
		best[i] = best[i+1]
		if i+1 < len(text) && codes[text[i:i+2]] != 0 && best[i+2]+1 > best[i] {
			best[i] = best[i+2] + 1
		}
	}
	if best[0] < need {
		return nil, 0, false
	}
	var halves []byte
	left := need
	for i := 0; i < len(text); {
		if left > 0 && i+1 < len(text) && codes[text[i:i+2]] != 0 && best[i+2] >= left-1 {
			halves = append(halves, codes[text[i:i+2]])
			left--
			i += 2
		} else {
			halves = append(halves, text[i]|0x80)
			i++
		}
	}
	if left != 0 {
		return nil, 0, false
	}
	var decoded strings.Builder
	for _, c := range halves {
		if s, ok := reverse[c]; ok {
			decoded.WriteString(s)
		} else {
			decoded.WriteByte(c & 0x7f)
		}
	}
	if decoded.String() != text {
		return nil, 0, false
	}
	if len(halves)%2 != 0 {
		halves = append(halves, 0xa0)
	}
	if len(halves) > limit {
		return nil, 0, false
	}
	for i := 0; i < len(halves); i += 2 {
		if halves[i] == 0xa0 && halves[i+1] == 0xa0 {
			halves[i], halves[i+1] = 0x81, 0x40
		}
	}
	return halves, need, true
}

// EncodeCompactDialogue applies compact alternates only to over-width
// ordinary literal lines with the original native row structure. Dynamic
// names, choices, labels, mixed script and already valid lines are excluded.
func EncodeCompactDialogue(original, text string, limit int) ([]byte, []int, int, bool) {
	if strings.ContainsAny(original, "{}") || strings.ContainsAny(text, "{}") ||
		script.Structure(original) != script.Structure(text) {
		return nil, nil, 0, false
	}
	lines := strings.Split(text, "\n")
	var out []byte
	widths := make([]int, 0, len(lines))
	count := 0
	for i, line := range lines {
		for _, c := range []byte(line) {
			if c < 0x20 || c >= 0x7f || !graphics.Supported(c) {
				return nil, nil, 0, false
			}
		}
		raw, ww, e := script.EncodeEnglish(line, nil)
		if e != nil || len(ww) != 1 {
			return nil, nil, 0, false
		}
		if ww[0] > limit {
			var n int
			var ok bool
			raw, n, ok = compactLiteralLine(line, limit)
			if !ok {
				return nil, nil, 0, false
			}
			count += n
		}
		if i > 0 {
			out = append(out, 0x20)
		}
		out = append(out, raw...)
		widths = append(widths, len(raw))
	}
	return out, widths, count, count > 0
}
