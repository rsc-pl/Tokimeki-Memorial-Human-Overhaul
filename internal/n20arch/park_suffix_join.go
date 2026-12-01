package n20arch

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

const parkSuffixEntry uint32 = 0x8008178c
const parkSuffixEnd uint32 = 0x8008181c
const parkSuffixCall uint32 = 0x80076d30

// The native name field is assembled in a stack buffer before concatenation.
// Move only a single pair-alignment byte after the exact suffix; preserve the
// original field length, terminator, arguments and tail-call return address.
func parkSuffixConcatProgram() []byte {
	a := &miniAsm{labels: map[string]int{}}
	w := a.w
	add := func(d, s uint32, v int16) { w(olADDIU(d, s, v)) }
	w(olADDIU(8, 29, 0x2c))
	a.b(5, 5, 8, "pass")
	add(9, 29, 0x4c)
	a.b(5, 4, 9, "pass")
	add(9, 5, 15)
	a.label("scan")
	w(olLBU(10, 8, 0))
	add(11, 0, 0xa0)
	a.b(4, 10, 11, "pad")
	w(olIType(12, 10, 10, 0xdf))
	add(10, 10, -0xc1)
	w(olSLTIU(10, 10, 26))
	a.b(4, 10, 0, "pass")
	w(0)
	a.b(5, 8, 9, "scan")
	add(8, 8, 1)
	a.label("pass")
	w(jWord(0x800ae100))
	w(0)
	a.label("pad")
	w(olIType(12, 8, 10, 1))
	a.b(4, 10, 0, "pass")
	w(olORI(13, 0, 0xf3ad))
	w(olIType(0x25, 8, 10, 1))
	w(olORI(12, 0, 0xeee1))
	a.b(5, 10, 13, "pass")
	w(olIType(0x25, 8, 10, 3))
	w(0) // load delay before second halfword comparison
	a.b(5, 10, 12, "pass")
	w(olLBU(10, 8, 5))
	add(9, 8, 4)
	a.b(5, 10, 0, "pass")
	w(0)
	a.label("shift")
	w(olLBU(10, 8, 1))
	add(8, 8, 1)
	a.b(5, 8, 9, "shift")
	w(olSB(10, 8, -1))
	w(jWord(0x800ae100))
	w(olSB(11, 8, 0))
	a.resolve()
	b := words(a.words...)
	return b
}

// PlanParkSuffixJoin validates the final executable and overlay images before
// using the skipped parser body. No other parser body or overlay is changed.
func PlanParkSuffixJoin(retail, current []byte, overlays map[string][]byte) ([]byte, error) {
	fail := func(reason string) ([]byte, error) { return nil, fmt.Errorf("park name suffix: %s", reason) }
	if len(retail) != 667648 || len(current) != len(retail) || sha(retail) != OriginalEXESHA {
		return fail("executable identity")
	}
	if len(overlays) != len(OverlaySHA) {
		return fail("overlay coverage")
	}
	at := func(pc uint32) int { return int(pc - Base) }
	for _, span := range [][2]uint32{{0x80076d14, 0x80076d38}, {0x80076d40, 0x80076d58}, {0x80051438, 0x80051508}} {
		if !bytes.Equal(current[at(span[0]):at(span[1])], retail[at(span[0]):at(span[1])]) {
			return fail(fmt.Sprintf("native instruction drift %#x", span[0]))
		}
	}
	g, err := parserCopyGuardCompactParserProgram()
	if err != nil {
		return nil, err
	}
	// Require both redirected entries and the exact remaining body bytes.
	// Keep the second body intact for independent parser use.
	for i, r := range [][3]uint32{{0x80081774, parkSuffixEntry, parkSuffixEnd}, {0x800820b0, 0x800820c8, 0x80082158}} {
		expected := bytes.Clone(retail[at(r[0]) : at(r[2])+4])
		entry := olAddu(16, 22, 0)
		if i != 0 {
			entry = olORI(16, 22, 1)
		}
		for j, w := range []uint32{entry, jWord(0x8008157c), 0} {
			binary.LittleEndian.PutUint32(expected[12+j*4:], w)
		}
		binary.LittleEndian.PutUint32(expected[24+0x48:], jalWord(g.entries["dynamic_strncpy"]))
		if !bytes.Equal(current[at(r[0]):at(r[2])+4], expected) {
			return fail(fmt.Sprintf("parser extent preimage %#x", r[1]))
		}
	}
	if err := parkSuffixReferences(current, Base, 0x800); err != nil {
		return nil, err
	}
	for name := range OverlaySHA {
		blob, ok := overlays[name]
		if !ok || len(blob) == 0 || len(blob)%4 != 0 {
			return fail(fmt.Sprintf("invalid overlay %s", name))
		}
		if err := parkSuffixReferences(blob, OverlaySlotBase, 0); err != nil {
			return fail(fmt.Sprintf("%s: %v", name, err))
		}
	}
	code := parkSuffixConcatProgram()
	if len(code) != int(parkSuffixEnd-parkSuffixEntry) {
		return fail("body size")
	}
	out := bytes.Clone(current)
	copy(out[at(parkSuffixEntry):at(parkSuffixEnd)], code)
	binary.LittleEndian.PutUint32(out[at(parkSuffixCall):], jalWord(parkSuffixEntry))
	return out, nil
}

// Check direct control transfers, aligned pointers and nearby address-forming
// instruction pairs outside the skipped bodies. This is a bounded static
// check; it does not infer arbitrary computed addresses.
func parkSuffixReferences(blob []byte, base uint32, start int) error {
	inRange := func(v uint32) bool {
		return v >= parkSuffixEntry && v < parkSuffixEnd || v >= 0x800820c8 && v < 0x80082158
	}
	for i := start; i+4 <= len(blob); i += 4 {
		pc := base + uint32(i)
		if inRange(pc) {
			continue
		}
		w := binary.LittleEndian.Uint32(blob[i:])
		op, rt := w>>26, (w>>16)&31
		var target uint32
		if op == 2 || op == 3 {
			target = (pc+4)&0xf0000000 | (w&0x3ffffff)<<2
		} else if op >= 4 && op <= 7 || op == 1 && (rt == 0 || rt == 1 || rt == 16 || rt == 17) {
			target = uint32(int64(pc) + 4 + 4*int64(int16(w)))
		}
		if inRange(w) || inRange(target) {
			return fmt.Errorf("park name suffix: incoming address at %#x", pc)
		}
		if op == 15 && w&0xffff == 0x8008 {
			for j := i + 4; j <= i+32 && j+4 <= len(blob); j += 4 {
				x := binary.LittleEndian.Uint32(blob[j:])
				if (x>>21)&31 != rt {
					continue
				}
				var addr uint32
				switch x >> 26 {
				case 9:
					addr = uint32(int64(0x80080000) + int64(int16(x)))
				case 13:
					addr = 0x80080000 | x&0xffff
				}
				if inRange(addr) {
					return fmt.Errorf("park name suffix: incoming address pair at %#x", pc)
				}
			}
		}
	}
	return nil
}
