package fullenglish

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"tokimemo/internal/patchplan"
	"tokimemo/internal/ps1"
	"tokimemo/internal/script"
)

// composeTelephoneReflow relocates one telephone string with verified source bytes
// within the already allocated text pool. The shared planner retains its normal
// structure checks; no authored translation data is changed.
func composeTelephoneReflow(source patchplan.Reader, batch patchplan.Batch, english map[string][]byte) (bool, error) {
	const path = "CDROM/EXEDIR/TEL.EXN"
	const base = uint32(0x80132000)
	const offset = 0x10014
	const pointer = 0x10254
	const prior = "Ask me again sometime, okay?"
	const reflow = "Ask me again\nsometime, okay?"
	var blocks []script.DialogueBlock
	targetBlock := -1
	for _, b := range batch.Dialogue {
		if b.File != path {
			continue
		}
		for _, line := range b.Lines {
			if line.Offset == offset && line.Original == "また、今度誘ってね。" && line.Text == prior && b.Source == "phone_calls.json" {
				if targetBlock != -1 {
					return false, fmt.Errorf("telephone reflow: duplicate source")
				}
				targetBlock = len(blocks)
			}
		}
		blocks = append(blocks, b)
	}
	if targetBlock < 0 {
		return false, nil
	}
	if len(blocks) != 2 || blocks[targetBlock].Base != base || !blocks[targetBlock].ShareIdentical {
		return false, fmt.Errorf("telephone reflow: dialogue block identity")
	}
	for _, b := range blocks {
		if b.Base != base || b.Source != "phone_calls.json" {
			return false, fmt.Errorf("telephone reflow: dialogue resource identity")
		}
	}
	for _, p := range batch.Strings {
		if p.File == path {
			return false, fmt.Errorf("telephone reflow: overlapping string edits")
		}
	}
	for _, p := range batch.Bytes {
		if p.File == path {
			return false, fmt.Errorf("telephone reflow: overlapping byte edits")
		}
	}
	for _, p := range batch.Images {
		if p.File == path {
			return false, fmt.Errorf("telephone reflow: overlapping image edits")
		}
	}
	retail, err := source.ReadFile(path)
	if err != nil {
		return false, err
	}
	if fullHash(retail) != "25a0379724a5e364e83e5196af5e59bd3c40eccb139c0bb0e80557138fd7e0e7" || !ps1.TailChecksumValid(retail) || binary.LittleEndian.Uint32(retail[pointer:]) != base+offset {
		return false, fmt.Errorf("telephone reflow: source identity")
	}
	packed := bytes.Clone(retail)
	pool := make([]bool, len(retail))
	used := make([]bool, len(retail))
	type row struct {
		p    script.Placement
		wire []byte
	}
	var rows []row
	target := -1
	for bi, b := range blocks {
		stats, e := script.ApplyDialogue(retail, packed, b, nil)
		if e != nil {
			return false, e
		}
		lines := map[int]script.DialogueLine{}
		for _, l := range b.Lines {
			if l.Text == "" {
				continue
			}
			lines[l.Offset] = l
			if bi != targetBlock {
				continue
			}
			raw, e := script.EncodeOriginal(l.Original)
			if e != nil {
				return false, e
			}
			end := l.Offset + len(raw) + 1
			for end%4 != 0 && end < len(retail) && retail[end] == 0 {
				end++
			}
			if l.Offset < 0 || end > len(retail)-4 {
				return false, fmt.Errorf("telephone reflow: source pool bounds")
			}
			for j := l.Offset; j < end; j++ {
				pool[j] = true
			}
		}
		for _, p := range stats.Placements {
			l, ok := lines[p.Offset]
			if !ok {
				return false, fmt.Errorf("telephone reflow: placement source")
			}
			wire, _, e := script.EncodeEnglish(l.Text, nil)
			if e != nil {
				return false, e
			}
			wire = append(wire, 0)
			if p.At < 0 || p.At+len(wire) > len(retail)-4 {
				return false, fmt.Errorf("telephone reflow: placement bounds")
			}
			for j := p.At; j < p.At+len(wire); j++ {
				used[j] = true
			}
			for _, at := range p.Pointers {
				if at < 0 || at+4 > len(retail)-4 {
					return false, fmt.Errorf("telephone reflow: pointer bounds")
				}
				for j := at; j < at+4; j++ {
					used[j] = true
				}
			}
			if bi == targetBlock && p.Offset == offset {
				target = len(rows)
			}
			rows = append(rows, row{p, wire})
		}
	}
	if err = ps1.FixTailChecksum(packed); err != nil {
		return false, err
	}
	if !bytes.Equal(english[path], packed) || target < 0 {
		return false, fmt.Errorf("telephone reflow: packed resource identity")
	}
	for _, r := range rows {
		if !bytes.Equal(packed[r.p.At:r.p.At+len(r.wire)], r.wire) {
			return false, fmt.Errorf("telephone reflow: packed row mismatch")
		}
		for _, p := range r.p.Pointers {
			if binary.LittleEndian.Uint32(packed[p:]) != base+uint32(r.p.At) {
				return false, fmt.Errorf("telephone reflow: packed pointer mismatch")
			}
		}
	}
	old := rows[target]
	if old.p.Pinned || len(old.p.Pointers) != 1 || old.p.Pointers[0] != pointer {
		return false, fmt.Errorf("telephone reflow: target pointer identity")
	}
	for i, r := range rows {
		for _, ptr := range r.p.Pointers {
			if ptr < old.p.At+len(old.wire) && old.p.At < ptr+4 {
				return false, fmt.Errorf("telephone reflow: target overlaps pointer")
			}
		}
		if i != target && r.p.At < old.p.At+len(old.wire) && old.p.At < r.p.At+len(r.wire) {
			return false, fmt.Errorf("telephone reflow: shared target")
		}
	}
	pointers := script.FindPointers(packed, base, uint32(old.p.At))
	if len(pointers) != 1 || pointers[0] != pointer {
		return false, fmt.Errorf("telephone reflow: unexpected packed pointer")
	}
	newWire, widths, err := script.EncodeEnglish(reflow, nil)
	if err != nil {
		return false, err
	}
	newWire = append(newWire, 0)
	limit := blocks[targetBlock].MaxCells
	if limit == 0 {
		limit = script.MaxCells
	}
	for _, w := range widths {
		if w > limit {
			return false, fmt.Errorf("telephone reflow: display width")
		}
	}
	// Reuse only unoccupied zeroed bytes in the verified text pool. Prefer the current slot
	// when it can grow without touching any other packed string or pointer.
	for j := old.p.At; j < old.p.At+len(old.wire); j++ {
		if !pool[j] {
			return false, fmt.Errorf("telephone reflow: target outside pool")
		}
		used[j] = false
		packed[j] = 0
	}
	fits := func(at int) bool {
		if at < 0 || at+len(newWire) > len(packed)-4 {
			return false
		}
		for j := at; j < at+len(newWire); j++ {
			if !pool[j] || used[j] || packed[j] != 0 {
				return false
			}
		}
		return true
	}
	dest := old.p.At
	if !fits(dest) {
		dest = -1
		for at := 0; at+len(newWire) <= len(packed)-4; at++ {
			if fits(at) {
				dest = at
				break
			}
		}
	}
	if dest < 0 {
		return false, fmt.Errorf("telephone reflow: no authenticated contiguous text slot")
	}
	copy(packed[dest:], newWire)
	binary.LittleEndian.PutUint32(packed[pointer:], base+uint32(dest))
	for i, r := range rows {
		if i == target {
			r.p.At = dest
			r.wire = newWire
		}
		if !bytes.Equal(packed[r.p.At:r.p.At+len(r.wire)], r.wire) {
			return false, fmt.Errorf("telephone reflow: final row mismatch")
		}
		for _, p := range r.p.Pointers {
			if binary.LittleEndian.Uint32(packed[p:]) != base+uint32(r.p.At) {
				return false, fmt.Errorf("telephone reflow: final pointer mismatch")
			}
		}
	}
	if err = ps1.FixTailChecksum(packed); err != nil {
		return false, err
	}
	english[path] = packed
	return true, nil
}
