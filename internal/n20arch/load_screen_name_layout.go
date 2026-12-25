package n20arch

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

const (
	loadScreenNameLayoutOff   = 0x25000
	loadScreenNameLayoutLimit = 0x25200
	loadScreenNameLayoutRAM   = OverlaySlotBase + loadScreenNameLayoutOff
)

var loadScreenGivenSites = [...]uint32{
	0x80139d6c,
	0x80139e98,
}

// buildLoadScreenNameLayoutCode wraps the two load-screen given-name calls so
// surnames of 4..6 pair cells shift left (clamped to [0, 32]) and place the
// given name 6 pixels past the surname within the 146-pixel card right edge.
// Short and medium surnames (1..3 cells) remain at retail coordinates.
func buildLoadScreenNameLayoutCode() []byte {
	a := &miniAsm{labels: map[string]int{}}
	w := a.w
	lh := func(rt, base uint32, off int16) uint32 { return olIType(0x21, base, rt, uint16(off)) }
	sh := func(rt, base uint32, off int16) uint32 { return olIType(0x29, base, rt, uint16(off)) }
	slti := func(rt, rs uint32, imm int16) uint32 { return olIType(0x0a, rs, rt, uint16(imm)) }
	sll := func(rd, rt, sa uint32) uint32 { return (rt << 16) | (rd << 11) | (sa << 6) }

	// Frame: 32 bytes (outgoing ABI args 0..0x17, saved RA at 0x1c).
	w(olADDIU(29, 29, -0x20))
	w(olSW(31, 29, 0x1c))
	w(jalWord(UnifiedEntryShimRAM))
	w(olSW(0, 29, 0x10))

	// Validate the top two queue records at 0x800B3DC0 (count at +0x1a0).
	w(olLUI(8, protagonistQueueBase))
	w(olORI(8, 8, protagonistQueueBase))
	w(lh(9, 8, 0x1a0))
	w(olADDIU(15, 0, -75)) // load-delay slot: target Y coordinate
	w(olADDIU(10, 9, -2))
	w(olSLTIU(1, 10, 51)) // require 2 <= count <= 52
	a.b(4, 1, 0, "done")
	w(sll(10, 9, 3)) // delay: count * 8
	w(olAddu(8, 8, 10))

	// prev = rec[count-2] (surname at X=32, Y=-75, active=1)
	w(lh(9, 8, -16))
	w(olADDIU(1, 0, 32))
	a.b(5, 9, 1, "done")
	w(lh(9, 8, -14))
	w(olADDIU(14, 0, 1)) // load-delay slot: active == 1
	a.b(5, 9, 15, "done")
	w(olLBU(9, 8, -9))
	w(olADDIU(1, 0, 78)) // load-delay slot: given X == 78
	a.b(5, 9, 14, "done")

	// cur = rec[count-1] (given name at X=78, Y=-75, active=1)
	w(lh(9, 8, -8))
	w(0)
	a.b(5, 9, 1, "done")
	w(lh(9, 8, -6))
	w(olLBU(11, 8, -11)) // load-delay slot: prev.cells
	a.b(5, 9, 15, "done")
	w(olLBU(9, 8, -1))
	w(olLBU(12, 8, -3)) // load-delay slot: cur.cells
	a.b(5, 9, 14, "done")
	w(olADDIU(9, 11, -4)) // delay: require prev.cells in 4..6

	w(olSLTIU(1, 9, 3))
	a.b(4, 1, 0, "done")
	w(olADDIU(9, 12, -1)) // delay: require cur.cells in 1..6
	w(olSLTIU(1, 9, 6))
	a.b(4, 1, 0, "done")

	// surW = 14*prev.cells (t5), givW = 14*cur.cells (t6)
	w(sll(13, 11, 4)) // delay: 16*prev.cells
	w(sll(9, 11, 1))
	w(olSUBU(13, 13, 9))
	w(sll(14, 12, 4))
	w(sll(9, 12, 1))
	w(olSUBU(14, 14, 9))
	w(olAddu(15, 13, 14)) // surW + givW

	// newSurX = clamp(140 - (surW + givW), 0, 32); newGivX = newSurX + surW + 6.
	w(olADDIU(9, 0, 140))
	w(olSUBU(10, 9, 15))
	w(slti(1, 10, 33))
	a.b(5, 1, 0, "chk_lo")
	w(0)
	w(olADDIU(10, 0, 32))
	a.label("chk_lo")
	w(slti(1, 10, 0))
	a.b(4, 1, 0, "commit")
	w(0)
	w(olAddu(10, 0, 0))
	a.label("commit")
	w(olAddu(14, 10, 13))
	w(olADDIU(14, 14, 6))
	w(sh(10, 8, -16))
	w(sh(14, 8, -8))

	a.label("done")
	w(olLW(31, 29, 0x1c))
	w(0)
	w(olJR(31))
	w(olADDIU(29, 29, 0x20))
	a.resolve()
	return words(a.words...)
}

// PlanLoadScreenNameLayout installs dynamic surname/given-name horizontal
// spacing on the two memory-card load-screen info views in NAME_ENT.EXN.
// Runtime rendering safety remains unverified.
func PlanLoadScreenNameLayout(exe, original, current []byte) ([]byte, error) {
	if sha(exe) != OriginalEXESHA || sha(original) != OverlaySHA["NAME_ENT.EXN"] || len(current) != len(original) || len(current) != OverlayLoadSectors*2048 {
		return nil, fmt.Errorf("load screen name layout: source identity drift")
	}
	code := buildLoadScreenNameLayoutCode()
	if loadScreenNameLayoutOff+len(code) > loadScreenNameLayoutLimit ||
		!allZero(original[loadScreenNameLayoutOff:loadScreenNameLayoutLimit]) ||
		!allZero(current[loadScreenNameLayoutOff:loadScreenNameLayoutLimit]) {
		return nil, fmt.Errorf("load screen name layout: local extent unavailable (%d bytes)", len(code))
	}
	for _, b := range [][]byte{exe[0x800:], original, current} {
		for i := 0; i+4 <= len(b); i += 4 {
			v := binary.LittleEndian.Uint32(b[i:])
			if v >= loadScreenNameLayoutRAM && v < OverlaySlotBase+loadScreenNameLayoutLimit {
				return nil, fmt.Errorf("load screen name layout: address reference")
			}
			op := v >> 26
			if op == 2 || op == 3 {
				target := 0x80000000 | ((v & 0x03ffffff) << 2)
				if target >= loadScreenNameLayoutRAM && target < OverlaySlotBase+loadScreenNameLayoutLimit {
					return nil, fmt.Errorf("load screen name layout: jump reference")
				}
			}
		}
	}
	out := bytes.Clone(current)
	for _, pc := range loadScreenGivenSites {
		off := int(pc - OverlaySlotBase)
		if binary.LittleEndian.Uint32(original[off-12:]) != olADDIU(4, 0, 78) ||
			binary.LittleEndian.Uint32(original[off-8:]) != olADDIU(5, 0, -75) ||
			binary.LittleEndian.Uint32(original[off-4:]) != olADDIU(6, 0, 15) ||
			binary.LittleEndian.Uint32(original[off:]) != jalWord(optionQueueRetail) ||
			binary.LittleEndian.Uint32(original[off+4:]) != olSW(0, 29, 0x10) ||
			binary.LittleEndian.Uint32(current[off-12:]) != olADDIU(4, 0, 78) ||
			binary.LittleEndian.Uint32(current[off-8:]) != olADDIU(5, 0, -75) ||
			binary.LittleEndian.Uint32(current[off-4:]) != olADDIU(6, 0, 15) ||
			binary.LittleEndian.Uint32(current[off:]) != jalWord(UnifiedEntryShimRAM) ||
			binary.LittleEndian.Uint32(current[off+4:]) != olSW(0, 29, 0x10) {
			return nil, fmt.Errorf("load screen name layout: callsite preimage drift at %#x", pc)
		}
		binary.LittleEndian.PutUint32(out[off:], jalWord(loadScreenNameLayoutRAM))
	}
	copy(out[loadScreenNameLayoutOff:], code)
	binary.BigEndian.PutUint16(out[len(out)-4:], packedTableChecksum(out))
	return out, nil
}
