package n20arch

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

const alignmentEntry uint32 = 0x800820c8
const alignmentEnd uint32 = 0x80082158
const alignmentCall uint32 = 0x800815e0

func alignmentPadProgram() []byte {
	const entry = alignmentEntry
	const scan uint32 = 0x80081714
	const ret uint32 = 0x80081734
	a := &miniAsm{labels: map[string]int{}}
	w := a.w
	br := func(op, rs, rt uint32) {
		pc := entry + uint32(len(a.words))*4
		w(olIType(op, rs, rt, uint16(int16((int64(ret)-int64(pc)-4)/4))))
	}
	// Original post-call s5 shift displaced by the new JAL/delay pair.
	w(21<<16 | 21<<11 | 16<<6)
	w(olADDIU(8, 29, 0x2a4))
	w(olSUBU(9, 17, 8))
	br(5, 9, 20)
	w(olADDIU(10, 9, -2))
	w(olSLTIU(10, 10, 62))
	br(4, 10, 0)
	w(olIType(12, 9, 10, 1))
	br(5, 10, 0)
	w(olLW(10, 29, 0x60))
	w(olADDIU(11, 29, 0x2e4))
	w(olAddu(15, 10, 20))
	w(olLBU(12, 15, -2))
	w(olLBU(13, 15, -1))
	w(olADDIU(14, 0, 0xa0))
	br(5, 12, 14)
	w(olIType(0x25, 17, 12, 0xfffe))
	br(5, 13, 14)
	w(olORI(13, 0, 0xa0a0))
	br(5, 12, 13)
	w(olLBU(12, 17, 0))
	w(olAddu(2, 17, 0))
	w(olADDIU(12, 12, -0xc1))
	w(olSLTIU(12, 12, 26))
	br(4, 12, 0)
	w(olADDIU(12, 0, 0xa0))
	a.label("prefix")
	w(olLBU(13, 10, 0))
	w(olADDIU(10, 10, 1))
	w(olADDIU(13, 13, -0xa0))
	w(olSLTIU(13, 13, 0x5b))
	br(4, 13, 0)
	w(olAddu(8, 17, 0))
	a.b(5, 10, 15, "prefix")
	w(0)
	w(jWord(scan))
	w(0)
	a.resolve()
	return words(a.words...)
}

// PlanDialogueAlignment validates the final shared parser and the second
// redirected body before installing the alignment-tag consumer. The preceding
// punctuation call and its delay slot remain unchanged.
func PlanDialogueAlignment(retail, current []byte) ([]byte, error) {
	fail := func(s string) ([]byte, error) { return nil, fmt.Errorf("dialogue alignment: %s", s) }
	if len(retail) != 667648 || len(current) != len(retail) || sha(retail) != OriginalEXESHA {
		return fail("executable identity")
	}
	at := func(pc uint32) int { return int(pc - Base) }
	g, err := parserCopyGuardCompactParserProgram()
	if err != nil {
		return nil, err
	}
	// Both extents were authenticated before the park suffix installation.
	// Require its exact leaf and the unmodified second extent after that stage.
	if !bytes.Equal(current[at(parkSuffixEntry):at(parkSuffixEnd)], parkSuffixConcatProgram()) || binary.LittleEndian.Uint32(current[at(parkSuffixCall):]) != jalWord(parkSuffixEntry) {
		return fail("park suffix preimage")
	}
	expected := bytes.Clone(retail[at(0x800820b0) : at(alignmentEnd)+4])
	for j, w := range []uint32{olORI(16, 22, 1), jWord(0x8008157c), 0} {
		binary.LittleEndian.PutUint32(expected[12+j*4:], w)
	}
	binary.LittleEndian.PutUint32(expected[24+0x48:], jalWord(g.entries["dynamic_strncpy"]))
	if !bytes.Equal(current[at(0x800820b0):at(alignmentEnd)+4], expected) {
		return fail("parser extent preimage")
	}
	// Validate the entire shared scanner, including branch displacement and
	// delay instructions, rather than merely checking its entry and return.
	leaf := gpInnerWords()
	const split = 4
	tailPC := gSuffixSites[0].start + 12
	gLeaf := gSuffixSites[1].start + 12
	pLeaf := pPunctuationSites[1].start + 8
	pRet := pLeaf + 35*4
	inner := gLeaf + uint32(len(gpLegacyG(gLeaf, pLeaf, pRet)))
	pcFor := func(i int) uint32 {
		if i < split {
			return inner + uint32(i*4)
		}
		return tailPC + uint32((i-split)*4)
	}
	for _, f := range leaf.fix {
		leaf.words[f.idx] |= uint32(uint16(int16((int64(pcFor(leaf.labels[f.label])) - int64(pcFor(f.idx)) - 4) / 4)))
	}
	tail := words(leaf.words[split:]...)
	if !bytes.Equal(current[at(tailPC):at(tailPC)+len(tail)], tail) || !bytes.Equal(current[at(inner):at(inner)+split*4], words(leaf.words[:split]...)) {
		return fail("shared scan preimage")
	}
	common := pPunctuationSites[0].start + 4
	shared := gpSharedCopy(g, common, common+33*4, inner)
	if !bytes.Equal(current[at(common):at(common)+len(shared)], shared) {
		return fail("shared copy preimage")
	}
	body := alignmentPadProgram()
	if len(body) != int(alignmentEnd-alignmentEntry) {
		return fail("body size")
	}
	out := bytes.Clone(current)
	copy(out[at(alignmentEntry):at(alignmentEnd)], body)
	binary.LittleEndian.PutUint32(out[at(alignmentCall):], jalWord(alignmentEntry))
	binary.LittleEndian.PutUint32(out[at(alignmentCall+4):], olADDIU(21, 21, -1))
	return out, nil
}

// oddPrefixMarkerSpacingProgram handles both explicit double-space tags
// (0xA0 0xA0) and native fullwidth blanks (0x81 0x40) immediately before a
// capitalized packed-ASCII marker expansion in the active line scratch buffer.
// On a rejected suffix scan, v0 remains equal to s1 and the separator bytes
// are left untouched.
func oddPrefixMarkerSpacingProgram() []byte {
	const scan uint32 = 0x80081714
	a := &miniAsm{labels: map[string]int{}}
	w := a.w
	// Displaced post-call s5 shift from 0x800815e4.
	w(21<<16 | 21<<11 | 16<<6)
	w(olADDIU(8, 29, 0x2a4))
	w(olSUBU(9, 17, 8))
	w(olADDIU(10, 9, -4))
	w(olSLTIU(10, 10, 60))
	a.b(4, 10, 0, "done")
	w(olIType(12, 9, 10, 1))
	a.b(5, 10, 0, "done")
	w(olADDIU(11, 29, 0x2e4))
	w(olIType(0x25, 17, 12, 0xfffe))
	w(olORI(13, 0, 0x4081))
	a.b(4, 12, 13, "tag_ok")
	w(olORI(13, 0, 0xa0a0))
	a.b(5, 12, 13, "done")
	w(0)
	a.label("tag_ok")
	w(olLBU(12, 17, 0))
	w(olADDIU(14, 17, -2))
	w(olADDIU(12, 12, -0xc1))
	w(olSLTIU(12, 12, 26))
	a.b(4, 12, 0, "done")
	w(olAddu(2, 17, 0))
	a.label("prefix")
	w(olLBU(13, 8, 0))
	w(olADDIU(8, 8, 1))
	w(olADDIU(13, 13, -0xa0))
	w(olSLTIU(13, 13, 0x5b))
	a.b(4, 13, 0, "done")
	w(olAddu(15, 31, 0))
	a.b(5, 8, 14, "prefix")
	w(olADDIU(12, 0, 0xa0))
	w(jalWord(scan))
	w(olAddu(8, 17, 0))
	a.b(4, 2, 17, "done")
	w(olAddu(31, 15, 0))
	w(olSB(12, 17, -2))
	a.label("done")
	w(olJR(31))
	w(0)
	a.resolve()
	return words(a.words...)
}

// PlanOddPrefixMarkerSpacing installs the odd-prefix marker separator
// normalizer in the authenticated alignment extent. Both 0xA0 0xA0 tags and
// native 0x81 0x40 spaces before packed-ASCII marker expansions collapse into
// a single narrow space while keeping total line byte parity invariant.
func PlanOddPrefixMarkerSpacing(retail, current []byte) ([]byte, error) {
	fail := func(s string) ([]byte, error) { return nil, fmt.Errorf("odd-prefix marker spacing: %s", s) }
	if len(retail) != 667648 || len(current) != len(retail) || sha(retail) != OriginalEXESHA {
		return fail("executable identity")
	}
	at := func(pc uint32) int { return int(pc - Base) }
	if binary.LittleEndian.Uint32(current[at(alignmentCall):]) != jalWord(alignmentEntry) ||
		binary.LittleEndian.Uint32(current[at(alignmentCall+4):]) != olADDIU(21, 21, -1) ||
		!bytes.Equal(current[at(alignmentEntry):at(alignmentEnd)], alignmentPadProgram()) {
		return fail("alignment extent preimage")
	}
	body := oddPrefixMarkerSpacingProgram()
	if len(body) != int(alignmentEnd-alignmentEntry) {
		return fail("body size")
	}
	out := bytes.Clone(current)
	copy(out[at(alignmentEntry):at(alignmentEnd)], body)
	return out, nil
}

// PlanOddMarkerTrailingSpace enables bit 0 (0xA0) in the dynamic marker
// trailing-pad mask so a single trailing 0xA0 alignment pad followed by a
// packed-ASCII space collapses into one space while keeping line parity intact.
func PlanOddMarkerTrailingSpace(retail, current []byte) ([]byte, error) {
	fail := func(s string) ([]byte, error) { return nil, fmt.Errorf("odd-marker trailing space: %s", s) }
	if len(retail) != 667648 || len(current) != len(retail) || sha(retail) != OriginalEXESHA {
		return fail("executable identity")
	}
	at := func(pc uint32) int { return int(pc - Base) }
	const (
		innerSplit        = 4
		oldMask    uint32 = 1<<1 | 1<<7 | 1<<12 | 1<<13 | 1<<14 | 1<<31
		newMask    uint32 = oldMask | 1
	)
	leaf := gpInnerWords()
	oldORI := olORI(13, 13, oldMask&0xffff)
	maskIdx := -1
	for i := innerSplit; i < len(leaf.words); i++ {
		if leaf.words[i] == oldORI {
			if maskIdx >= 0 {
				return fail("ambiguous inner mask instruction")
			}
			maskIdx = i
		}
	}
	if maskIdx < 0 {
		return fail("missing inner mask instruction")
	}
	maskPC := gSuffixSites[0].start + 12 + uint32((maskIdx-innerSplit)*4)
	if binary.LittleEndian.Uint32(current[at(maskPC):]) != oldORI {
		return fail("inner mask preimage")
	}
	out := bytes.Clone(current)
	binary.LittleEndian.PutUint32(out[at(maskPC):], olORI(13, 13, newMask&0xffff))
	return out, nil
}
