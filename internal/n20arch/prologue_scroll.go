package n20arch

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

const (
	startupScrollEntry    = startupNameRAM + 0x700
	startupScrollEnd      = startupNameRAM + 0x800
	startupScrollQueue    = startupNameRAM + 0xc20
	startupScrollQueueEnd = startupCloneWrapper
)

// The opening scene scrolls existing queue records upward without changing
// their horizontal coordinate. For the later introduction row, normalize
// every body record before the native scroll routine starts. The original
// first-page adapter and all other rows retain their original routes.
func buildStartupScroll(labelPtr uint32) ([]byte, []byte, error) {
	a := &miniAsm{labels: map[string]int{}}
	w := func(v ...uint32) {
		for _, x := range v {
			a.w(x)
		}
	}
	add := func(d, s uint32, i int16) { w(olADDIU(d, s, i)) }
	addr := func(d, v uint32) { w(olLUI(d, v), olORI(d, d, v)) }
	lw := func(d, s uint32, i int16) { w(olLW(d, s, i), 0) }
	lb := func(d, s uint32, i int16) { w(olLBU(d, s, i), 0) }
	lh := func(d, s uint32, i int16) { w(olIType(33, s, d, uint16(i)), 0) }
	eq := func(x, y uint32, l string) { a.b(4, x, y, l); w(0) }
	ne := func(x, y uint32, l string) { a.b(5, x, y, l); w(0) }
	ne(5, 0, "previous")
	ne(6, 0, "previous")
	addr(8, 0x8014d180)
	lb(9, 8, 0)
	add(10, 0, 19)
	ne(9, 10, "previous")
	addr(8, 0x8014d958+19*4)
	lw(9, 8, 0)
	ne(4, 9, "previous")
	addr(8, 0x800b35f4)
	lw(9, 8, 0)
	addr(10, labelPtr)
	ne(9, 10, "previous")
	add(29, 29, -0x20)
	w(olSW(31, 29, 0x18), jalWord(startupBodyRetail), 0)
	// The queue interval is published by the wrapper. Check its bounds and
	// actual prepared glyph counts rather than assuming byte length is width.
	addr(8, 0x800e71e0)
	lb(9, 8, 0)  // exclusive end
	lb(10, 8, 1) // first body record
	w(olSLTIU(11, 9, 53))
	eq(11, 0, "return")
	eq(10, 0, "return")
	w(olSUBU(11, 9, 10), olSLTIU(12, 11, 6))
	eq(12, 0, "return")
	eq(11, 0, "return")
	addr(8, 0x800b3dc0)
	lh(11, 8, 0x1a0)
	ne(11, 9, "return")
	w(jalWord(startupScrollQueue), 0)
	a.label("return")
	lw(31, 29, 0x18)
	w(olJR(31), olADDIU(29, 29, 0x20))
	a.label("previous")
	w(jWord(startupNameRAM), 0)
	a.resolve()
	entry := words(a.words...)
	a = &miniAsm{labels: map[string]int{}}
	// t0 is the queue base, t1 is the exclusive index, t2 is the first body
	// index. No return value or callee-saved register is changed.
	w(olRType(0, 9, 9, 0)|(3<<6), olRType(0, 10, 10, 0)|(3<<6), olAddu(9, 8, 9), olAddu(10, 8, 10))
	lh(11, 10, -8)
	add(12, 0, -128)
	ne(11, 12, "done")
	lh(11, 10, -6)
	add(12, 0, 50)
	ne(11, 12, "done")
	lb(11, 10, -3)
	add(12, 0, 4)
	ne(11, 12, "done")
	lb(11, 10, -1)
	add(12, 0, 1)
	ne(11, 12, "done")
	w(olAddu(13, 10, 0))
	add(14, 0, -86)
	a.label("validate")
	lh(11, 13, 0)
	ne(11, 14, "done")
	lb(11, 13, 5)
	eq(11, 0, "done")
	w(olSLTIU(12, 11, 14))
	eq(12, 0, "done")
	lb(11, 13, 7)
	add(12, 0, 1)
	ne(11, 12, "done")
	add(13, 13, 8)
	add(14, 0, -72)
	ne(13, 9, "validate")
	// All records passed. Use the same clearance as the first introduction.
	add(11, 0, -58)
	a.label("apply")
	w(olIType(41, 10, 11, 0))
	add(10, 10, 8)
	ne(10, 9, "apply")
	a.label("done")
	w(olJR(31), 0)
	a.resolve()
	queue := words(a.words...)
	if len(entry) > int(startupScrollEnd-startupScrollEntry) || len(queue) > int(startupScrollQueueEnd-startupScrollQueue) {
		return nil, nil, fmt.Errorf("prologue scroll code extent exceeded: %d/%d", len(entry), len(queue))
	}
	return entry, queue, nil
}

// PlanPrologueScrollPresentation extends the installed opening-scene adapter
// inside its existing load-backed extent, without changing the resident queue.
func PlanPrologueScrollPresentation(exe, finalEXE, original, current []byte) ([]byte, error) {
	if len(exe) != len(finalEXE) || len(original) != OverlayLoadSectors*2048 || len(current) != len(original) || sha(original) != OverlaySHA["NAME_ENT.EXN"] || sha(exe) != OriginalEXESHA {
		return nil, fmt.Errorf("prologue scroll source identity drift")
	}
	at := int(startupBodyCall - OverlaySlotBase)
	if binary.LittleEndian.Uint32(current[at:]) != jalWord(startupNameRAM) {
		return nil, fmt.Errorf("prologue scroll caller drift")
	}
	if !bytes.Equal(original[0x12c8c:0x12e34], current[0x12c8c:0x12e34]) {
		return nil, fmt.Errorf("prologue scroll routine drift")
	}
	for _, r := range [][2]uint32{{0x8004e788, 0x8004ee10}, {telDialogueWrapperOriginal, telDialogOriginalEnd}} {
		if !bytes.Equal(exe[r[0]-Base:r[1]-Base], finalEXE[r[0]-Base:r[1]-Base]) {
			return nil, fmt.Errorf("prologue scroll resident routine drift")
		}
	}
	labelPtr := wordAt(finalEXE, 0x800b35f4)
	if labelPtr < Base || uint64(labelPtr)+13 > uint64(Base)+uint64(len(finalEXE)) {
		return nil, fmt.Errorf("prologue scroll label pointer outside resident data")
	}
	mod, e := BuildOverlayLocalModule()
	if e != nil {
		return nil, e
	}
	previous, e := buildStartupNameAdapter(mod, labelPtr)
	if e != nil {
		return nil, e
	}
	if len(previous) > int(startupScrollEntry-startupNameRAM) || !bytes.Equal(current[startupNameOff:startupNameOff+len(previous)], previous) {
		return nil, fmt.Errorf("prologue scroll prior adapter drift")
	}
	for _, r := range [][2]uint32{{startupScrollEntry, startupScrollEnd}, {startupScrollQueue, startupScrollQueueEnd}} {
		lo, hi := r[0]-OverlaySlotBase, r[1]-OverlaySlotBase
		if !allZero(original[lo:hi]) || !allZero(current[lo:hi]) {
			return nil, fmt.Errorf("prologue scroll window occupied")
		}
	}
	entry, queue, e := buildStartupScroll(labelPtr)
	if e != nil {
		return nil, e
	}
	out := bytes.Clone(current)
	copy(out[startupScrollEntry-OverlaySlotBase:], entry)
	copy(out[startupScrollQueue-OverlaySlotBase:], queue)
	binary.LittleEndian.PutUint32(out[at:], jalWord(startupScrollEntry))
	binary.BigEndian.PutUint16(out[len(out)-4:], packedTableChecksum(out))
	return out, nil
}
