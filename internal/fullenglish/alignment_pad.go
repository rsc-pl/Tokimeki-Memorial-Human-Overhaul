package fullenglish

import (
	"bytes"
	"fmt"
	"strings"
	"tokimemo/internal/script"
)

// A tagged pad distinguishes a single source space plus pair alignment from
// two authored spaces. Only complete packed lines with one name control can
// be shifted by the bounded native consumer.
func alignmentPadOffsets(text string, encoded []byte) []int {
	if strings.HasPrefix(text, "{") {
		return nil
	}
	lines := strings.Split(text, "\n")
	raw := bytes.Split(encoded, []byte{0x20})
	if len(lines) != len(raw) {
		return nil
	}
	var offsets []int
	pos := 0
	for i, line := range lines {
		b := raw[i]
		at := strings.IndexByte(line, '{')
		if at > 0 && at+3 <= len(line) && line[at+2] == '}' && strings.ContainsRune("GPp", rune(line[at+1])) {
			pre, post := line[:at], line[at+3:]
			size := len(pre) + 1
			if len(pre)%2 == 1 && strings.HasSuffix(pre, " ") && !strings.ContainsAny(pre+post, "{}") && size <= 62 && size < len(b) && b[size] == line[at+1] && b[size-2] == 0x81 && b[size-1] == 0x40 {
				packed := true
				for _, c := range pre + post {
					if c < 0x20 || c > 0x7e {
						packed = false
						break
					}
				}
				for _, run := range [][]byte{b[:size-2], b[size+1:]} {
					for _, c := range run {
						if c < 0xa0 || c > 0xfa {
							packed = false
							break
						}
					}
				}
				if packed {
					offsets = append(offsets, pos+size-2)
				}
			}
		}
		pos += len(b) + 1
	}
	return offsets
}

type alignmentJob struct {
	line     script.DialogueLine
	newText  []byte
	pointers []int
	movable  bool
}

// Tag only when every logical alias and every physical pointer to a shared
// placement has the same alignment intent and an authenticated consumer.
// Do not alter deduplication, pointer placement or string size.
func tagAlignmentPads(data []byte, block script.DialogueBlock, jobs []alignmentJob, placed map[int]int, authorized []int) int {
	if len(authorized) == 0 {
		return 0
	}
	allowed := make(map[int]bool, len(authorized))
	for _, p := range authorized {
		allowed[p] = true
	}
	type group struct {
		positions []int
		pointers  map[int]bool
		blocked   bool
	}
	groups := map[int]*group{}
	for _, job := range jobs {
		at := placed[job.line.Offset]
		g := groups[at]
		offsets := alignmentPadOffsets(job.line.Text, job.newText)
		if g == nil {
			g = &group{positions: offsets, pointers: map[int]bool{}}
			groups[at] = g
		}
		if !job.movable || len(offsets) == 0 || len(offsets) != len(g.positions) {
			g.blocked = true
		}
		if !g.blocked {
			for i, off := range offsets {
				if off != g.positions[i] {
					g.blocked = true
					break
				}
			}
		}
		for _, p := range job.pointers {
			g.pointers[p] = true
			if !allowed[p] {
				g.blocked = true
			}
		}
	}
	count := 0
	for at, g := range groups {
		if g.blocked {
			continue
		}
		actual := script.FindPointers(data, block.Base, uint32(at))
		if len(actual) != len(g.pointers) {
			continue
		}
		valid := true
		for _, p := range actual {
			if !g.pointers[p] {
				valid = false
				break
			}
		}
		if !valid {
			continue
		}
		for _, off := range g.positions {
			data[at+off], data[at+off+1] = 0xa0, 0xa0
			count++
		}
	}
	return count
}

// tagDialogueAlignment validates the packed result against source records and
// applies same-size tags to eligible shared destinations only.
func tagDialogueAlignment(data []byte, block script.DialogueBlock, stats script.PlanStats, authorized []int) (int, error) {
	if len(authorized) == 0 {
		return 0, nil
	}
	lines := make(map[int]script.DialogueLine, len(block.Lines))
	for _, line := range block.Lines {
		if line.Text != "" {
			lines[line.Offset] = line
		}
	}
	if len(lines) != len(stats.Placements) {
		return 0, fmt.Errorf("dialogue alignment: placement coverage")
	}
	jobs := make([]alignmentJob, 0, len(stats.Placements))
	placed := make(map[int]int, len(stats.Placements))
	for _, p := range stats.Placements {
		line, ok := lines[p.Offset]
		if !ok {
			return 0, fmt.Errorf("dialogue alignment: placement source")
		}
		if _, ok := placed[p.Offset]; ok {
			return 0, fmt.Errorf("dialogue alignment: duplicate placement")
		}
		b, _, err := script.EncodeEnglish(line.Text, nil)
		if err != nil {
			return 0, err
		}
		if p.At < 0 || p.At >= len(data) || len(b) >= len(data)-p.At || !bytes.Equal(data[p.At:p.At+len(b)], b) || data[p.At+len(b)] != 0 {
			return 0, fmt.Errorf("dialogue alignment: packed bytes")
		}
		jobs = append(jobs, alignmentJob{line: line, newText: b, pointers: p.Pointers, movable: !p.Pinned})
		placed[p.Offset] = p.At
	}
	return tagAlignmentPads(data, block, jobs, placed, authorized), nil
}
