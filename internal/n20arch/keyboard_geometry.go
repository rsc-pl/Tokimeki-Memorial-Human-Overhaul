package n20arch

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

const (
	keyboardGeometryOff   = UnifiedEntryNameEntOff
	keyboardGeometryRAM   = OverlaySlotBase + keyboardGeometryOff
	keyboardGeometryLimit = UnifiedEntryRomOff
	keyboardCursorHook    = 0x80134edc
	keyboardHitHook       = 0x80133dd8
)

// The kana rows start at -120, -24 and 72. Within each group the
// text advances 14 pixels. Preserve group origins and separator columns.
func keyboardGeometryCode() (cursor, hit []byte) {
	a := &miniAsm{labels: map[string]int{}}
	w := func(v ...uint32) {
		for _, x := range v {
			a.w(x)
		}
	}
	add := func(d, s uint32, i int16) { w(olADDIU(d, s, i)) }
	br := func(op, rs, rt uint32, l string) { a.b(op, rs, rt, l); w(0) }
	// v0/v1 are logical column and row. t7 is native X.
	// t8/t9 are overwritten by the native Y calculation after the hook.
	w(olLUI(24, 0x80150000), olLW(24, 24, -0x3338), 0)
	w(olSLTIU(25, 24, 2))
	br(4, 25, 0, "store")
	w(olSLTIU(25, 2, 17))
	br(4, 25, 0, "store")
	w(olSLTIU(25, 3, 6))
	br(4, 25, 0, "store")
	add(24, 2, 0)
	w(olSLTIU(25, 24, 12))
	br(5, 25, 0, "group1")
	add(24, 24, -12)
	br(4, 0, 0, "local")
	a.label("group1")
	w(olSLTIU(25, 24, 6))
	br(5, 25, 0, "local")
	add(24, 24, -6)
	a.label("local")
	w(olSLTIU(25, 24, 5))
	br(4, 25, 0, "store")
	w(olRType(0, 24, 24, 0)|(1<<6), olRType(15, 24, 15, 0x23))
	a.label("store")
	w(olLUI(1, 0x80120000), olIType(0x29, 1, 15, 0xcd6), jWord(0x80134ee4), 0)
	a.resolve()
	cursor = words(a.words...)
	a = &miniAsm{labels: map[string]int{}}
	// a0 is x+120, t6 already contains native floor(a0/16).
	// Retain original separator bands (80..95 in each group), and
	// extend the last visible cell to that boundary rather than creating
	// a new selectable column at the right edge.
	w(olLUI(24, 0x80150000), olLW(24, 24, -0x3338), 0)
	w(olSLTIU(25, 24, 2))
	br(4, 25, 0, "done")
	add(24, 4, 0)
	add(14, 0, 0)
	a.label("group")
	w(olSLTIU(25, 24, 96))
	br(5, 25, 0, "column")
	add(24, 24, -96)
	add(14, 14, 6)
	br(4, 0, 0, "group")
	a.label("column")
	w(olSLTIU(25, 24, 80))
	br(5, 25, 0, "visible")
	add(14, 14, 5)
	br(4, 0, 0, "done")
	a.label("visible")
	add(25, 0, 4)
	a.label("next")
	w(olSLTIU(1, 24, 14))
	br(5, 1, 0, "done")
	add(24, 24, -14)
	add(14, 14, 1)
	add(25, 25, -1)
	br(5, 25, 0, "next")
	a.label("done")
	w(jWord(0x80133de8), 0)
	a.resolve()
	hit = words(a.words...)
	return
}

// PlanKeyboardGeometry changes only the kana-grid cursor and horizontal
// hit-test. Neither glyph rendering nor the original selection tables change.
func PlanKeyboardGeometry(exe, original, current []byte) ([]byte, error) {
	if sha(exe) != OriginalEXESHA || sha(original) != OverlaySHA["NAME_ENT.EXN"] || len(current) != len(original) || len(current) != OverlayLoadSectors*2048 {
		return nil, fmt.Errorf("keyboard geometry source identity drift")
	}
	if _, err := AuditNameEntLoadBoundary(exe, original, current); err != nil {
		return nil, err
	}
	for _, r := range [][2]uint32{{0x80134eb8, 0x80134f6c}, {0x80133d94, 0x80133e54}, {0x80134314, 0x80134afc}} {
		lo, hi := r[0]-OverlaySlotBase, r[1]-OverlaySlotBase
		if !bytes.Equal(original[lo:hi], current[lo:hi]) {
			return nil, fmt.Errorf("keyboard geometry source span drift at %#x", r[0])
		}
	}
	if binary.LittleEndian.Uint32(current[0x1b8:]) != 0x2404000e {
		return nil, fmt.Errorf("keyboard geometry text advance drift")
	}
	chain, err := PlanLocalNativeGlyphChainOffline(exe, original)
	if err != nil {
		return nil, err
	}
	for _, r := range [][2]int{{0x10e8, 0x1510}, {nameEntryDrawShadowFileOff, nameEntryDrawShadowFileEnd}, {QueueOff, 0x23a00}} {
		if !bytes.Equal(chain.Overlay[r[0]:r[1]], current[r[0]:r[1]]) {
			return nil, fmt.Errorf("keyboard geometry drawing path drift at %#x", r[0])
		}
	}
	cursor, hit := keyboardGeometryCode()
	if len(cursor)+len(hit) > keyboardGeometryLimit-keyboardGeometryOff || !allZero(original[keyboardGeometryOff:keyboardGeometryLimit]) || !allZero(current[keyboardGeometryOff:keyboardGeometryLimit]) {
		return nil, fmt.Errorf("keyboard geometry local extent unavailable (%d bytes)", len(cursor)+len(hit))
	}
	for _, b := range [][]byte{exe[0x800:], original, current} {
		for i := 0; i+4 <= len(b); i += 4 {
			v := binary.LittleEndian.Uint32(b[i:])
			op := v >> 26
			if v >= keyboardGeometryRAM && v < OverlaySlotBase+keyboardGeometryLimit {
				return nil, fmt.Errorf("keyboard geometry address reference")
			}
			if op == 2 || op == 3 {
				target := 0x80000000 | ((v & 0x03ffffff) << 2)
				if target >= keyboardGeometryRAM && target < OverlaySlotBase+keyboardGeometryLimit {
					return nil, fmt.Errorf("keyboard geometry jump reference")
				}
			}
		}
	}
	out := bytes.Clone(current)
	copy(out[keyboardGeometryOff:], cursor)
	copy(out[keyboardGeometryOff+len(cursor):], hit)
	binary.LittleEndian.PutUint32(out[keyboardCursorHook-OverlaySlotBase:], jWord(keyboardGeometryRAM))
	binary.LittleEndian.PutUint32(out[keyboardCursorHook-OverlaySlotBase+4:], 0)
	binary.LittleEndian.PutUint32(out[keyboardHitHook-OverlaySlotBase:], jWord(keyboardGeometryRAM+uint32(len(cursor))))
	binary.BigEndian.PutUint16(out[len(out)-4:], packedTableChecksum(out))
	return out, nil
}
