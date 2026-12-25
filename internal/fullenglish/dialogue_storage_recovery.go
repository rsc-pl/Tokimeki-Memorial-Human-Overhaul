package fullenglish

import (
	"bytes"
	"sort"
	"strings"
	"tokimemo/internal/script"
)

// Additional storage strategies never acquire new writable spans. They run
// only after ordinary packing and the authorized extent growth have failed.
type dialogueStorageRecovery struct {
	CompactRecords, SuffixBytes, SavedBytes int
	LosslessOnly                            bool
}

func dialogueStorageEligible(job plannedLine, ordinary map[int]bool) bool {
	if !job.movable || !ordinary[job.line.Offset] {
		return false
	}
	a, ok := namedDialogueCodes(job.line.Original)
	b, valid := namedDialogueCodes(job.line.Text)
	return ok && valid && a == b && len(job.newText) > 0 && strings.Count(job.line.Text, "\n") < dialogueScrollRows
}

func dialogueStorageMode2Eligible(job plannedLine, mode2 map[int]bool) bool {
	if !job.movable || len(mode2) == 0 || !mode2[job.line.Offset] {
		return false
	}
	return len(job.newText) > 0 && len(job.newText)+1 <= dateReplyWrapEncodedLimit &&
		dateReplyWrapGrammar(job.line.Original, job.line.Text)
}

func isPrintableLiteralRows(text string) bool {
	for _, row := range strings.Split(text, "\n") {
		for _, c := range []byte(row) {
			if c < 0x20 || c >= 0x7f {
				return false
			}
		}
	}
	return true
}

// Suffix aliases are exact, NUL-terminated, independently addressed strings.
// Require every reference to the identical wire to be an eligible literal
// utterance. Start only at a paired-character boundary after a line break
// or choice delimiter of the longer wire.
func dialogueStorageSuffixes(jobs []plannedLine, ordinary map[int]bool, share bool) (map[string]string, int) {
	return dialogueStorageSuffixesWithMode2(jobs, ordinary, nil, share)
}

func dialogueStorageSuffixesWithMode2(jobs []plannedLine, ordinary, mode2 map[int]bool, share bool) (map[string]string, int) {
	aliases := map[string]string{}
	if !share {
		return aliases, 0
	}
	childOK := map[string]bool{}
	parentOK := map[string]bool{}
	for _, j := range jobs {
		if !j.movable {
			continue
		}
		key := string(j.newText)
		ordLiteral := dialogueStorageEligible(j, ordinary) &&
			!strings.ContainsAny(j.line.Original+j.line.Text, "{}") &&
			isPrintableLiteralRows(j.line.Text)
		m2Literal := dialogueStorageMode2Eligible(j, mode2)
		isChild := ordLiteral
		isParent := ordLiteral || m2Literal
		if before, ok := childOK[key]; ok {
			isChild = isChild && before
		}
		if before, ok := parentOK[key]; ok {
			isParent = isParent && before
		}
		childOK[key] = isChild
		parentOK[key] = isParent
	}
	var parents, children []string
	for k, ok := range parentOK {
		if ok {
			parents = append(parents, k)
		}
	}
	for k, ok := range childOK {
		if ok {
			children = append(children, k)
		}
	}
	sortDesc := func(list []string) {
		sort.Slice(list, func(i, j int) bool {
			if len(list[i]) != len(list[j]) {
				return len(list[i]) > len(list[j])
			}
			return list[i] < list[j]
		})
	}
	sortDesc(parents)
	sortDesc(children)
	saved := 0
	for _, key := range children {
		for _, parent := range parents {
			if len(parent) <= len(key) {
				break
			}
			if aliases[parent] != "" || !strings.HasSuffix(parent, key) {
				continue
			}
			at := len(parent) - len(key)
			last := strings.LastIndexByte(parent[:at], 0x20)
			if q := strings.LastIndexByte(parent[:at], 'q'); q > last {
				last = q
			}
			if (at-last-1)%2 != 0 {
				continue
			}
			aliases[key] = parent
			saved += len(key) + 1
			break
		}
	}
	return aliases, saved
}

type dialogueStorageGroup struct {
	indices []int
	wire    []byte
	saved   int
	offset  int
}

// Use existing compact glyphs only for literal rows with an exact ordinary
// wire preimage. A dynamic-name row is not re-encoded. The existing compact
// encoder round-trips the visible characters; no new escape or glyph is used.
func dialogueStorageCompact(job plannedLine, ordinary map[int]bool) ([]byte, bool) {
	if !dialogueStorageEligible(job, ordinary) {
		return nil, false
	}
	raw, _, err := script.EncodeEnglish(job.line.Text, nil)
	if err != nil || !bytes.Equal(raw, job.newText) {
		return nil, false
	}
	rows := strings.Split(job.line.Text, "\n")
	parts := bytes.Split(raw, []byte{0x20})
	if len(parts) != len(rows) {
		return nil, false
	}
	changed := false
	for i, row := range rows {
		if row == "" || strings.ContainsAny(row, "{}\r\t") || len(parts[i]) > script.MaxCells {
			continue
		}
		for width := 2; width < len(parts[i]); width += 2 {
			if packed, _, ok := compactLiteralLine(row, width); ok && len(packed) < len(parts[i]) {
				parts[i] = packed
				changed = true
				break
			}
		}
	}
	if !changed {
		return nil, false
	}
	return bytes.Join(parts, []byte{0x20}), true
}

func dialogueStorageCompactMode2(job plannedLine, mode2 map[int]bool) ([]byte, bool) {
	if !dialogueStorageMode2Eligible(job, mode2) {
		return nil, false
	}
	raw, _, err := script.EncodeEnglish(job.line.Text, nil)
	if err != nil || !bytes.Equal(raw, job.newText) {
		return nil, false
	}
	alts := strings.Split(job.line.Text, "{q}")
	altParts := bytes.Split(raw, []byte{'q'})
	if len(alts) != 3 || len(altParts) != 3 {
		return nil, false
	}
	changed := false
	for ai, alt := range alts {
		rows := strings.Split(alt, "\n")
		parts := bytes.Split(altParts[ai], []byte{0x20})
		if len(parts) != len(rows) {
			return nil, false
		}
		for ri, row := range rows {
			if row == "" || strings.ContainsAny(row, "{}\r\t") || len(parts[ri]) > script.MaxCells {
				continue
			}
			for width := 2; width < len(parts[ri]); width += 2 {
				if packed, _, ok := compactLiteralLine(row, width); ok && len(packed) < len(parts[ri]) {
					parts[ri] = packed
					changed = true
					break
				}
			}
		}
		altParts[ai] = bytes.Join(parts, []byte{0x20})
	}
	if !changed {
		return nil, false
	}
	wire := bytes.Join(altParts, []byte{'q'})
	if len(wire) >= len(job.newText) || len(wire)+1 > dateReplyWrapEncodedLimit {
		return nil, false
	}
	return wire, true
}

func dialogueStorageCompactWithMode2(job plannedLine, ordinary, mode2 map[int]bool) ([]byte, bool) {
	if wire, ok := dialogueStorageCompact(job, ordinary); ok {
		return wire, true
	}
	return dialogueStorageCompactMode2(job, mode2)
}

// Under existing identical-sharing semantics every identical movable wire is
// one storage object. Do not duplicate it by compacting just one alias.
func dialogueStorageGroups(jobs []plannedLine, ordinary map[int]bool, share bool) []dialogueStorageGroup {
	return dialogueStorageGroupsWithMode2(jobs, ordinary, nil, share)
}

func dialogueStorageGroupsWithMode2(jobs []plannedLine, ordinary, mode2 map[int]bool, share bool) []dialogueStorageGroup {
	var out []dialogueStorageGroup
	seen := map[string]bool{}
	byWire := map[string][]int{}
	if share {
		for i, j := range jobs {
			if j.movable {
				byWire[string(j.newText)] = append(byWire[string(j.newText)], i)
			}
		}
	}
	for i, j := range jobs {
		if !j.movable {
			continue
		}
		key := string(j.newText)
		indices := []int{i}
		if share {
			if seen[key] {
				continue
			}
			seen[key] = true
			indices = byWire[key]
		}
		wire, ok := dialogueStorageCompactWithMode2(j, ordinary, mode2)
		if !ok {
			continue
		}
		for _, k := range indices[1:] {
			other, valid := dialogueStorageCompactWithMode2(jobs[k], ordinary, mode2)
			if !valid || !bytes.Equal(wire, other) {
				ok = false
				break
			}
		}
		if !ok {
			continue
		}
		out = append(out, dialogueStorageGroup{indices, wire, len(j.newText) - len(wire), j.line.Offset})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].saved != out[j].saved {
			return out[i].saved > out[j].saved
		}
		return out[i].offset < out[j].offset
	})
	return out
}
