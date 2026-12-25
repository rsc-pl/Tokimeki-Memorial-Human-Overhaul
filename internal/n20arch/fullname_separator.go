package n20arch

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

// Assemble a full name in the existing 24-byte parser buffer. Share the
// bounded P/G copy routine using two distinct tags and a separate punctuation
// return path. Unsupported fields use the original formatter.
const fullNameJoinA = uint32(0x800818e0)
const fullNameJoinB = uint32(0x8008221c)
const fullNameJoinCall = uint32(0x800815d0)
const fullNameJoinOldDispatch = uint32(0x80081600)
const fullNameJoinCopy = uint32(0x8008159c)

func fullNameJoinProgram(g parserGuardProgram) (map[uint32][]byte, uint32, error) {
	a := &miniAsm{labels: map[string]int{}}
	w := a.w
	mov := func(d, s uint32) { w(olAddu(d, s, 0)) }
	add := func(d, s uint32, n int16) { w(olADDIU(d, s, n)) }
	branch := func(op, rs, rt uint32, name string) { a.b(op, rs, rt, name) }
	a.label("main") // a0 is s2 from both authenticated native comparator delay slots
	mov(5, 22)
	mov(14, 0)
	add(15, 0, 0xa0)
	a.label("field")
	add(6, 0, 10)
	a.label("scan")
	w(olLBU(8, 5, 0))
	add(5, 5, 1)
	branch(4, 8, 0, "fieldend")
	w(olIType(12, 6, 9, 1))
	branch(4, 6, 0, "fallback")
	add(10, 8, -0xa0)
	w(olSLTIU(10, 10, 0x5b))
	branch(4, 10, 0, "fallback")
	add(6, 6, -1)
	w(olSB(8, 4, 0))
	mov(11, 8)
	branch(4, 0, 0, "scan")
	add(4, 4, 1)
	a.label("fieldend")
	branch(5, 9, 0, "fallback")
	add(10, 0, 10)
	branch(4, 6, 10, "fallback")
	add(5, 22, 16)
	branch(5, 14, 0, "givenend")
	add(8, 14, -2)
	branch(4, 11, 15, "field")
	add(14, 0, 1)
	w(olSB(15, 4, 0))
	add(4, 4, 1)
	branch(4, 0, 0, "field")
	add(14, 0, 2)
	a.label("copy")
	w(jalWord(g.entries["checkedstrlen"]))
	mov(4, 18)
	w(olRType(16, 2, 16, 0x25))
	mov(5, 18)
	w(jWord(fullNameJoinCopy))
	mov(6, 2)
	a.label("dispatch")
	w(olIType(12, 24, 9, 4))
	branch(4, 9, 0, "oldDispatch")
	w(0)
	add(31, 31, 16) // skip inner punctuation and alignment
	w(olAddu(21, 21, 16))
	add(21, 21, -1)
	a.j("period")
	w(21<<16 | 21<<11 | 16<<6)
	split := len(a.words)
	a.label("givenend")
	branch(5, 8, 0, "term")
	w(0)
	branch(4, 11, 15, "term")
	add(4, 4, -1)
	w(olSB(15, 4, 1))
	add(4, 4, 2)
	a.label("term")
	branch(4, 0, 0, "copy")
	w(olSB(0, 4, 0))
	a.label("fallback")
	// The tag 4 or 5 yields exactly the original two literal pointers.
	w(16<<16 | 8<<11 | 12<<6 | 2)
	w(olLUI(5, 0x800b0000))
	w(olAddu(5, 5, 8))
	add(5, 5, 0x2208)
	mov(4, 18)
	mov(6, 22)
	w(jalWord(0x800ae130))
	add(7, 22, 16)
	branch(4, 0, 0, "copy")
	w(0)
	a.label("period")
	// Same terminal period checks and writes, now contiguous. Never route F through
	// the independent P/G inner-punctuation rotation.
	add(9, 29, 0x2e1)
	w(olRType(9, 2, 9, 0x2b))
	branch(5, 9, 0, "ret")
	w(olLBU(10, 18, 0))
	add(12, 0, 0xa0)
	add(10, 10, -0xc1)
	w(olSLTIU(10, 10, 26))
	branch(4, 10, 0, "ret")
	w(0)
	w(olLBU(9, 2, -1))
	w(olLBU(11, 2, 0))
	branch(5, 9, 12, "ret")
	add(12, 0, 0xae)
	w(olLBU(9, 2, 1))
	w(olLBU(10, 2, 2))
	add(9, 9, -0xa0)
	add(11, 11, -0xae)
	w(olRType(9, 10, 9, 0x25))
	w(olRType(9, 11, 9, 0x25))
	branch(5, 9, 0, "ret")
	w(0)
	w(olSB(12, 2, -1))
	w(olSB(0, 2, 0))
	w(olSB(0, 2, 1))
	a.label("ret")
	w(olJR(31))
	w(0)
	// The first and second native F entry stubs occupy two words each.
	pc := func(i int) uint32 {
		if i < split {
			return fullNameJoinA + 8 + uint32(i*4)
		}
		return fullNameJoinB + 8 + uint32((i-split)*4)
	}
	target := func(name string) uint32 {
		if name == "oldDispatch" {
			return fullNameJoinOldDispatch
		}
		return pc(a.labels[name])
	}
	for _, f := range a.fix {
		offset := (int64(target(f.label)) - int64(pc(f.idx)) - 4) / 4
		a.words[f.idx] |= uint32(uint16(int16(offset)))
	}
	for _, f := range a.jfix {
		a.words[f.idx] = jWord(target(f.label))
	}
	first := append(words(jWord(target("main")), olLUI(16, 0x00040000)), words(a.words[:split]...)...)
	second := append(words(jWord(target("main")), olLUI(16, 0x00050000)), words(a.words[split:]...)...)
	if len(first) > int(fPeriodSites[0].end-fullNameJoinA) || len(second) > int(fPeriodSites[1].end-fullNameJoinB) {
		return nil, 0, fmt.Errorf("extent lengths %d/%d and %d/%d", len(first), fPeriodSites[0].end-fullNameJoinA, len(second), fPeriodSites[1].end-fullNameJoinB)
	}
	return map[uint32][]byte{fullNameJoinA: first, fullNameJoinB: second}, target("dispatch"), nil
}

// PlanFullNameSeparator inserts one packed space between the prepared family
// and given fields. All instructions fit the two original F branches and a
// single existing copy-dispatch call. The original source fields are unchanged.
func PlanFullNameSeparator(retail, current []byte, overlays map[string][]byte) ([]byte, error) {
	fail := func(reason string) ([]byte, error) { return nil, fmt.Errorf("full name separator: %s", reason) }
	if len(retail) != 667648 || len(current) != len(retail) || sha(retail) != OriginalEXESHA || len(overlays) != len(OverlaySHA) {
		return fail("source identity or coverage")
	}
	at := func(pc uint32) int { return int(pc - Base) }
	g, e := parserCopyGuardCompactParserProgram()
	if e != nil {
		return nil, e
	}
	if !bytes.Equal(current[at(parserGuardParserGuardRAM):at(parserGuardParserGuardRAM)+len(g.code)], g.code) {
		return fail("bounded copy routine mismatch")
	}
	if N20RelocGivenAddr != N20RelocFamilyAddr+16 {
		return fail("prepared field geometry")
	}
	for _, pc := range []uint32{0x800813fc, 0x80081408} {
		old := binary.LittleEndian.Uint32(retail[at(pc):])
		want := n20RelocADDIUWord(old, N20RelocFamilyAddr)
		if pc == 0x800813fc {
			want = n20RelocLUIWord(old, N20RelocFamilyAddr)
		}
		if binary.LittleEndian.Uint32(current[at(pc):]) != want {
			return fail("prepared family field mismatch")
		}
	}
	for i, s := range fPeriodSites {
		start := []uint32{fullNameJoinA, fullNameJoinB}[i]
		// The original comparator's delay slot supplies a0=s2 in both paths.
		want := bytes.Clone(retail[at(start-12):at(s.start)])
		binary.LittleEndian.PutUint32(want[16:], n20RelocLUIWord(binary.LittleEndian.Uint32(want[16:]), N20RelocGivenAddr))
		binary.LittleEndian.PutUint32(want[20:], n20RelocADDIUWord(binary.LittleEndian.Uint32(want[20:]), N20RelocGivenAddr))
		if !bytes.Equal(current[at(start-12):at(s.start)], want) {
			return fail(fmt.Sprintf("formatter call mismatch at %#x", start))
		}
		format := []uint32{0x800b2248, 0x800b2258}[i]
		if !bytes.Equal(current[at(format):at(format)+5], []byte("%s%s\x00")) {
			return fail("format literal mismatch")
		}
		body := append(buildFTerminalPeriod(g, fPeriodSites[0].start+4*fPeriodBodyWords, s), fPeriodLeafPart(i == 0, fPeriodSites[1].start+4*fPeriodBodyWords)...)
		if !bytes.Equal(current[at(s.start):at(s.end)], body) || !bytes.Equal(current[at(s.join):at(s.join)+32], retail[at(s.join):at(s.join)+32]) {
			return fail(fmt.Sprintf("original full name path mismatch at %#x", s.start))
		}
	}
	common := pPunctuationSites[0].start + 4
	pLeaf := pPunctuationSites[1].start + 8
	gLeaf := gSuffixSites[1].start + 12
	inner := gLeaf + uint32(len(gpLegacyG(gLeaf, pLeaf, pLeaf+35*4)))
	if common != 0x8008157c || fullNameJoinCopy != common+8*4 || fullNameJoinCall != common+21*4 || fullNameJoinOldDispatch != common+33*4 {
		return fail("shared copy geometry")
	}
	shared := gpSharedCopy(g, common, fullNameJoinOldDispatch, inner)
	actual := current[at(common) : at(common)+len(shared)]
	if !bytes.Equal(actual, shared) {
		binary.LittleEndian.PutUint32(shared[alignmentCall-common:], jalWord(alignmentEntry))
		binary.LittleEndian.PutUint32(shared[alignmentCall+4-common:], olADDIU(21, 21, -1))
		if !bytes.Equal(actual, shared) || !bytes.Equal(current[at(alignmentEntry):at(alignmentEnd)], alignmentPadProgram()) {
			return fail("shared copy or alignment mismatch")
		}
	}
	disp := words(olIType(4, 15, 0, uint16(int16((int64(pLeaf)-int64(fullNameJoinOldDispatch)-4)/4))), 0, jWord(gLeaf), 0)
	if !bytes.Equal(current[at(fullNameJoinOldDispatch):at(fullNameJoinOldDispatch)+len(disp)], disp) {
		return fail("shared punctuation dispatch mismatch")
	}
	if e = fullNameJoinReferences(retail, Base, 0x800); e != nil {
		return nil, e
	}
	if e = fullNameJoinReferences(current, Base, 0x800); e != nil {
		return nil, e
	}
	for name := range OverlaySHA {
		b, ok := overlays[name]
		if !ok || len(b) != OverlayLoadSectors*2048 {
			return fail("overlay coverage or size: " + name)
		}
		if e = fullNameJoinReferences(b, OverlaySlotBase, 0); e != nil {
			return fail(name + ": " + e.Error())
		}
	}
	code, dispatch, e := fullNameJoinProgram(g)
	if e != nil {
		return nil, e
	}
	out := bytes.Clone(current)
	for i, start := range []uint32{fullNameJoinA, fullNameJoinB} {
		clear(out[at(start):at(fPeriodSites[i].end)])
		copy(out[at(start):], code[start])
	}
	binary.LittleEndian.PutUint32(out[at(fullNameJoinCall):], jalWord(dispatch))
	return out, nil
}

// Check direct transfers and nearby address-forming instructions outside the
// two replaced branches. Computed runtime addresses are not inferred.
func fullNameJoinReferences(blob []byte, base uint32, start int) error {
	inRange := func(v uint32) bool {
		return v >= fullNameJoinA && v < fPeriodSites[0].end || v >= fullNameJoinB && v < fPeriodSites[1].end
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
			return fmt.Errorf("full name separator: incoming address at %#x", pc)
		}
		if op == 15 && w&0xffff == 0x8008 {
			for j := i + 4; j <= i+32 && j+4 <= len(blob); j += 4 {
				x := binary.LittleEndian.Uint32(blob[j:])
				if (x>>21)&31 != rt {
					continue
				}
				var address uint32
				switch x >> 26 {
				case 9:
					address = uint32(int64(0x80080000) + int64(int16(x)))
				case 13:
					address = 0x80080000 | x&0xffff
				}
				if inRange(address) {
					return fmt.Errorf("full name separator: incoming address pair at %#x", pc)
				}
			}
		}
	}
	return nil
}
