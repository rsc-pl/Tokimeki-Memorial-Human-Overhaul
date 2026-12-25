package n20arch

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

const (
	surnameRow       = 27
	surnameEntry     = startupNameRAM + 0xf74
	surnameEntryEnd  = startupNameRAM + 0x1000
	surnameHelper    = startupNameRAM + 0xe84
	surnameHelperEnd = startupCloneQueue
	surnameText      = startupNameRAM + 0x6c0
	surnameTextEnd   = startupScrollEntry
)

// Keep every word in the source row. The wider nameplate needs a shorter
// first line; the native wrapper supplies the opening quote itself.
func prologueSurnameWrap(src []byte) []byte {
	lines := bytes.Split(src, []byte{0x20})
	if len(lines) != 2 {
		return nil
	}
	var joined []byte
	for i, line := range lines {
		if len(line) == 0 || len(line)%2 != 0 {
			return nil
		}
		for _, c := range line {
			if c < 0xa0 || c > 0xfa {
				return nil
			}
		}
		for len(line) > 0 && line[len(line)-1] == 0xa0 {
			line = line[:len(line)-1]
		}
		if len(line) == 0 || line[0] == 0xa0 {
			return nil
		}
		if i != 0 {
			joined = append(joined, 0xa0)
		}
		joined = append(joined, line...)
	}
	for n := 18; n > 0; n-- {
		if n >= len(joined)-1 || joined[n] != 0xa0 || joined[n-1] == 0xa0 || joined[n+1] == 0xa0 {
			continue
		}
		if len(joined)-n-1 > 28 {
			continue
		}
		first := bytes.Clone(joined[:n])
		second := bytes.Clone(joined[n+1:])
		if len(first)%2 != 0 {
			first = append(first, 0xa0)
		}
		if len(second)%2 != 0 {
			second = append(second, 0xa0)
		}
		out := append(append(append(first, 0x20), second...), 0)
		if len(out) <= int(surnameTextEnd-surnameText) {
			return out
		}
	}
	return nil
}

func buildPrologueSurname(ptr uint32) ([]byte, []byte, error) {
	a := &miniAsm{labels: map[string]int{}}
	w := func(v ...uint32) {
		for _, x := range v {
			a.w(x)
		}
	}
	add := func(d, s uint32, i int16) { w(olADDIU(d, s, i)) }
	addr := func(d, v uint32) { w(olLUI(d, v), olORI(d, d, v)) }
	ne := func(x, y uint32, l string) { a.b(5, x, y, l); w(0) }
	lh := func(d, s uint32, i int16) { w(olIType(33, s, d, uint16(i)), 0) }
	lb := func(d, s uint32, i int16) { w(olLBU(d, s, i), 0) }
	ne(5, 0, "native")
	add(8, 0, 15)
	ne(6, 8, "native")
	add(8, 0, surnameRow)
	ne(7, 8, "native")
	addr(8, ptr)
	ne(4, 8, "native")
	addr(8, 0x800b3dc0)
	w(olIType(33, 8, 9, 0x1a0))
	add(10, 0, 1)
	ne(9, 10, "native")
	lb(9, 8, 7)
	ne(9, 10, "native")
	lh(9, 8, 0)
	add(10, 0, -128)
	ne(9, 10, "native")
	w(olIType(33, 8, 9, 2))
	add(10, 0, 50)
	ne(9, 10, "native")
	w(jWord(surnameHelper), 0)
	a.label("native")
	w(jWord(startupNameRAM), 0)
	a.resolve()
	entry := words(a.words...)
	a = &miniAsm{labels: map[string]int{}}
	lb(9, 8, 5)
	add(10, 9, -3)
	w(olSLTIU(10, 10, 4))
	ne(10, 0, "valid")
	w(jWord(startupNameRAM), 0)
	a.label("valid")
	add(10, 0, 5)
	w(olRType(9, 10, 10, 0x2b))
	ne(10, 0, "call")
	addr(4, surnameText)
	a.label("call")
	w(olRType(0, 9, 9, 0) | (4 << 6))
	add(29, 29, -0x20)
	w(olSW(31, 29, 0x18), olSW(23, 29, 0x14))
	add(23, 9, -122)
	w(jalWord(startupCloneWrapper), 0, olLW(31, 29, 0x18), olLW(23, 29, 0x14), 0, olJR(31), olADDIU(29, 29, 0x20))
	a.resolve()
	helper := words(a.words...)
	if len(entry) > int(surnameEntryEnd-surnameEntry) || len(helper) > int(surnameHelperEnd-surnameHelper) {
		return nil, nil, fmt.Errorf("prologue surname code extent exceeded: %d/%d", len(entry), len(helper))
	}
	return entry, helper, nil
}

// PlanPrologueSurnamePresentation extends only the later protagonist row,
// after the earlier prologue presentation and scroll adapters are installed.
func PlanPrologueSurnamePresentation(exe, finalEXE, original, current []byte) ([]byte, error) {
	if len(exe) != len(finalEXE) || sha(exe) != OriginalEXESHA || len(original) != OverlayLoadSectors*2048 || len(current) != len(original) || sha(original) != OverlaySHA["NAME_ENT.EXN"] {
		return nil, fmt.Errorf("prologue surname source identity drift")
	}
	labelPtr := wordAt(finalEXE, 0x800b35f4)
	prev, queue, e := buildStartupScroll(labelPtr)
	if e != nil {
		return nil, e
	}
	at := startupBodyCall - OverlaySlotBase
	if binary.LittleEndian.Uint32(current[at:]) != jalWord(startupScrollEntry) || !bytes.Equal(current[startupScrollEntry-OverlaySlotBase:startupScrollEntry-OverlaySlotBase+uint32(len(prev))], prev) || !bytes.Equal(current[startupScrollQueue-OverlaySlotBase:startupScrollQueue-OverlaySlotBase+uint32(len(queue))], queue) {
		return nil, fmt.Errorf("prologue surname prior presentation drift")
	}
	// Zero-valued delay instructions at the ends of the installed adapters
	// belong to those adapters, not to the following storage windows.
	mod, e := BuildOverlayLocalModule()
	if e != nil {
		return nil, e
	}
	name, e := buildStartupNameAdapter(mod, labelPtr)
	if e != nil {
		return nil, e
	}
	if len(name) != int(surnameText-startupNameRAM) || !bytes.Equal(current[startupNameOff:startupNameOff+len(name)], name) ||
		surnameHelper != startupCloneWrapper+(telDialogueWrapperEnd-telDialogueWrapperOriginal) ||
		binary.LittleEndian.Uint32(current[surnameEntry-8-OverlaySlotBase:]) != jWord(startupCloneBody+(0x80051388-telDialogOriginalEntry)) || binary.LittleEndian.Uint32(current[surnameEntry-4-OverlaySlotBase:]) != 0 {
		return nil, fmt.Errorf("prologue surname adjacent code drift")
	}
	for _, r := range [][2]uint32{{surnameEntry, surnameEntryEnd}, {surnameHelper, surnameHelperEnd}, {surnameText, surnameTextEnd}} {
		lo, hi := r[0]-OverlaySlotBase, r[1]-OverlaySlotBase
		if !allZero(original[lo:hi]) || !allZero(current[lo:hi]) {
			return nil, fmt.Errorf("prologue surname window occupied")
		}
	}
	// The native dispatcher supplies the row, the source pointer, and control.
	if original[0x1ba04+surnameRow] != 15 || current[0x1ba04+surnameRow] != 15 || !bytes.Equal(original[0x12bd8:0x12bfc], current[0x12bd8:0x12bfc]) {
		return nil, fmt.Errorf("prologue surname dispatch drift")
	}
	ptr := binary.LittleEndian.Uint32(current[0x1b958+4*surnameRow:])
	next := binary.LittleEndian.Uint32(current[0x1b958+4*(surnameRow+1):])
	if ptr < 0x8014d1d0 || next <= ptr || next > 0x8014d958 {
		return nil, fmt.Errorf("prologue surname row bounds")
	}
	raw := current[ptr-OverlaySlotBase : next-OverlaySlotBase]
	n := bytes.IndexByte(raw, 0)
	if n < 0 {
		return nil, fmt.Errorf("prologue surname row unterminated")
	}
	alt := prologueSurnameWrap(raw[:n])
	if alt == nil {
		return current, nil
	}
	// The original shorter-name line remains at its existing break. Ensure
	// its first line fits at the largest unchanged-text offset (-58).
	first := bytes.IndexByte(raw[:n], 0x20)
	if first < 0 || first > 24 || n-first-1 > 28 {
		return current, nil
	}
	entry, helper, e := buildPrologueSurname(ptr)
	if e != nil {
		return nil, e
	}
	out := bytes.Clone(current)
	copy(out[surnameText-OverlaySlotBase:], alt)
	copy(out[surnameEntry-OverlaySlotBase:], entry)
	copy(out[surnameHelper-OverlaySlotBase:], helper)
	// The existing scroll adapter's fallback is the only changed instruction.
	tail := startupScrollEntry - OverlaySlotBase + uint32(len(prev)) - 8
	if binary.LittleEndian.Uint32(out[tail:]) != jWord(startupNameRAM) {
		return nil, fmt.Errorf("prologue surname fallback drift")
	}
	binary.LittleEndian.PutUint32(out[tail:], jWord(surnameEntry))
	binary.BigEndian.PutUint16(out[len(out)-4:], packedTableChecksum(out))
	return out, nil
}
