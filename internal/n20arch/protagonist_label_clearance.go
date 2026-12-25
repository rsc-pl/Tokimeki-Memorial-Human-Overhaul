package n20arch

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

const (
	protagonistBodyRegionStart uint32 = 0x800512b0
	protagonistBodyRegionEnd   uint32 = 0x8005142c
	protagonistLine1Entry      uint32 = 0x80051390
	protagonistLine2Entry      uint32 = 0x800513dc
	protagonistLine2AltEntry   uint32 = 0x800513e0
	protagonistQueueBase       uint32 = 0x800b3dc0
	protagonistQueueFn         uint32 = 0x8004e788
	protagonistStrcpyFn        uint32 = 0x800ae0f0
	protagonistStrcatFn        uint32 = 0x800ae100
	protagonistParserFn        uint32 = 0x80081190
)

var protagonistFormatterQueueSites = [...]uint32{
	0x8007f7d4,
	0x8007f898,
	0x8007f95c,
	0x80080c30,
}

type pcAsm struct {
	origin uint32
	words  []uint32
	labels map[string]uint32
	fixes  []pcBranchFix
}

type pcBranchFix struct {
	at    int
	label string
}

func newPCAsm(origin uint32) *pcAsm {
	return &pcAsm{origin: origin, labels: map[string]uint32{}}
}

func (a *pcAsm) pc() uint32       { return a.origin + uint32(len(a.words)*4) }
func (a *pcAsm) label(s string)   { a.labels[s] = a.pc() }
func (a *pcAsm) w(ws ...uint32)   { a.words = append(a.words, ws...) }
func (a *pcAsm) setOrigin(u uint32) error {
	cur := a.pc()
	if u < cur || (u-cur)%4 != 0 {
		return fmt.Errorf("protagonist asm origin %#x precedes cursor %#x", u, cur)
	}
	for a.pc() < u {
		a.w(0)
	}
	return nil
}

func (a *pcAsm) b(op, rs, rt uint32, target string) {
	a.fixes = append(a.fixes, pcBranchFix{at: len(a.words), label: target})
	a.w(olIType(op, rs, rt, 0))
}

func (a *pcAsm) resolve() error {
	for _, f := range a.fixes {
		dst, ok := a.labels[f.label]
		if !ok {
			return fmt.Errorf("protagonist asm unresolved label %q", f.label)
		}
		pc := a.origin + uint32(f.at*4)
		diff := (int64(dst) - int64(pc) - 4) / 4
		if diff < -32768 || diff > 32767 {
			return fmt.Errorf("protagonist asm branch %q out of range: %d", f.label, diff)
		}
		a.words[f.at] |= uint32(uint16(int16(diff)))
	}
	return nil
}

func buildProtagonistBodyRegion() ([]byte, error) {
	a := newPCAsm(protagonistBodyRegionStart)
	lh := func(rt, base uint32, off int16) uint32 { return olIType(0x21, base, rt, uint16(off)) }
	slt := func(rd, rs, rt uint32) uint32        { return olRType(rs, rt, rd, 0x2a) }
	sll := func(rd, rt, sa uint32) uint32        { return (rt << 16) | (rd << 11) | (sa << 6) }
	slti := func(rt, rs uint32, imm int16) uint32 { return olIType(0x0a, rs, rt, uint16(imm)) }

	// Block 1a: line 0 prefix selection, mode 255 dispatch, and shared queue tail.
	// Entry preconditions: t1 = mode, at = 15.
	a.b(4, 9, 1, "copy_p")
	a.w(olADDIU(5, 0, -1168))
	a.w(olADDIU(1, 0, 31))
	a.b(4, 9, 1, "copy_p")
	a.w(olADDIU(5, 0, -1164))
	a.w(olADDIU(1, 0, 47))
	a.b(5, 9, 1, "copy_p")
	a.w(olADDIU(5, 0, -1160))
	a.w(olADDIU(4, 29, 172))
	a.w(jalWord(protagonistStrcpyFn))
	a.w(olADDIU(5, 29, 92))
	a.b(4, 0, 0, "l0_disp")
	a.w(olLW(12, 29, 288))

	a.label("copy_p")
	a.w(olLUI(8, 0x800b0000))
	a.w(olAddu(5, 8, 5))
	a.w(jalWord(protagonistStrcpyFn))
	a.w(olADDIU(4, 29, 172))
	a.w(olADDIU(4, 29, 172))
	a.w(jalWord(protagonistStrcatFn))
	a.w(olADDIU(5, 29, 92))
	a.w(olLW(12, 29, 288))

	a.label("l0_disp")
	a.w(olADDIU(5, 0, 50))
	a.w(olADDIU(7, 29, 172))
	a.w(olADDIU(1, 0, 255))
	a.b(5, 12, 1, "check_label")
	a.w(olADDIU(4, 0, -86))
	a.w(olADDIU(4, 0, -128))

	a.label("common_queue")
	a.w(olAddu(6, 0, 0))
	a.w(jalWord(protagonistQueueFn))
	a.w(olSW(0, 29, 16))
	a.w(olLW(31, 29, 28))
	a.w(olADDIU(29, 29, 280))
	a.w(olJR(31))
	a.w(0)

	// Block 1b: scan queued records in 0x800B3DC0 backwards (0 <= count <= 52)
	// for a long line-0 speaker label (y == 50, cells in 4..6, x <= -128).
	a.label("check_label")
	a.w(olLUI(8, protagonistQueueBase))
	a.w(olORI(8, 8, protagonistQueueBase))
	a.w(lh(9, 8, 0x1a0))
	a.w(olAddu(12, 8, 0))
	a.w(olSLTIU(1, 9, 53))
	a.b(4, 1, 0, "common_queue")
	a.w(sll(9, 9, 3))
	a.w(olAddu(8, 8, 9))
	a.label("next_rec")
	a.b(4, 8, 12, "common_queue")
	a.w(olADDIU(8, 8, -8))
	a.w(lh(9, 8, 2))
	a.w(olADDIU(1, 0, 50))
	a.b(5, 9, 1, "next_rec")
	a.w(olLBU(11, 8, 5))
	a.w(lh(10, 8, 0))
	a.w(olADDIU(9, 11, -4))
	a.w(olSLTIU(1, 9, 3))
	a.b(4, 1, 0, "next_rec")
	a.w(sll(9, 11, 4))
	a.b(4, 0, 0, "chk_x")
	a.w(slti(1, 10, -127))
	a.w(0)

	if a.pc() != protagonistLine1Entry {
		return nil, fmt.Errorf("protagonist block 1 end %#x != %#x", a.pc(), protagonistLine1Entry)
	}

	// Block 2a: line 1 entry (exact address preserved).
	a.label("line1")
	a.w(olLW(13, 29, 288))
	a.w(olADDIU(5, 0, 66))
	a.w(olADDIU(7, 29, 92))
	a.w(olADDIU(1, 0, 255))
	a.b(5, 13, 1, "check_label")
	a.w(olADDIU(4, 0, -72))
	a.b(4, 0, 0, "common_queue")
	a.w(olADDIU(4, 0, -128))

	// Block 2b: verify matched X <= -128, align matched label to X == -130,
	// and commit min(desiredX, maxX) on completion of the bounded line scan.
	a.label("chk_x")
	a.b(4, 1, 0, "next_rec")
	a.w(sll(13, 11, 1))
	a.w(olSUBU(9, 9, 13))
	a.w(olADDIU(10, 0, -130))
	a.b(4, 0, 0, "len_init")
	a.w(olIType(0x29, 8, 10, 0))
	a.label("len_done")
	a.w(slt(1, 12, 10))
	a.b(4, 1, 0, "common_queue")
	a.w(olAddu(4, 10, 0))
	a.b(4, 0, 0, "common_queue")
	a.w(olAddu(4, 12, 0))

	if a.pc() != protagonistLine2Entry {
		return nil, fmt.Errorf("protagonist block 2 end %#x != %#x", a.pc(), protagonistLine2Entry)
	}

	// Block 3a: line 2 entries (0x800513dc and 0x800513e0 preserved).
	a.label("line2")
	a.w(olLW(14, 29, 288))
	if a.pc() != protagonistLine2AltEntry {
		return nil, fmt.Errorf("protagonist line2 alt %#x != %#x", a.pc(), protagonistLine2AltEntry)
	}
	a.w(olADDIU(5, 0, 82))
	a.w(olADDIU(7, 29, 92))
	a.w(olADDIU(1, 0, 255))
	a.b(5, 14, 1, "check_label")
	a.w(0)
	a.b(4, 0, 0, "common_queue")
	a.w(olADDIU(4, 0, -128))

	// Block 3b: derive desiredX = -130 + 14*cells + 8 and scan active line at
	// 7px per byte, falling back to default a0 once maxX <= a0.
	a.label("len_init")
	a.w(olADDIU(10, 9, -122))
	a.w(olADDIU(13, 4, 8))
	a.w(olAddu(8, 7, 0))
	a.w(olADDIU(12, 0, 160))
	a.label("len_loop")
	a.w(olLBU(11, 8, 0))
	a.w(olADDIU(8, 8, 1))
	a.b(4, 11, 0, "len_done")
	a.w(slt(1, 12, 13))
	a.b(4, 1, 0, "len_loop")
	a.w(olADDIU(12, 12, -7))
	a.b(4, 0, 0, "common_queue")
	a.w(0)

	if a.pc() != protagonistBodyRegionEnd {
		return nil, fmt.Errorf("protagonist block 3 end %#x != %#x", a.pc(), protagonistBodyRegionEnd)
	}
	if err := a.resolve(); err != nil {
		return nil, err
	}
	return words(a.words...), nil
}

// PlanProtagonistLabelClearance coordinates protagonist nameplate-to-body X
// placement on both the shared resident multiline queue and the four resident
// formatted protagonist dialogue routes. Short and medium labels remain at
// their original coordinates. Runtime rendering safety remains unverified.
func PlanProtagonistLabelClearance(retail, stage []byte) ([]byte, error) {
	if len(retail) != 667648 || len(stage) != len(retail) || sha(retail) != OriginalEXESHA {
		return nil, fmt.Errorf("protagonist clearance: retail EXE mismatch")
	}
	get := func(b []byte, pc uint32) uint32 {
		return binary.LittleEndian.Uint32(b[pc-Base:])
	}

	// Authenticate the resident multiline tail region and its entry branches.
	lo := int(protagonistBodyRegionStart - Base)
	hi := int(protagonistBodyRegionEnd - Base)
	if !bytes.Equal(retail[lo:hi], stage[lo:hi]) {
		return nil, fmt.Errorf("protagonist clearance: multiline tail region drift")
	}
	for pc, want := range map[uint32]uint32{
		0x8005128c: 0x10400008, // beq v0, zero, 0x800512b0
		0x80051290: 0x2401000f, // addiu at, zero, 15
		0x80051298: 0x1041003d, // beq v0, at, 0x80051390
		0x800512a0: 0x1041004e, // beq v0, at, 0x800513dc
		0x800512a4: 0x2404ffb8, // addiu a0, zero, -72
		0x800512a8: 0x1000004d, // beq zero, zero, 0x800513e0
		0x80051350: 0x2404ffaa, // addiu a0, zero, -86
	} {
		if get(retail, pc) != want || get(stage, pc) != want {
			return nil, fmt.Errorf("protagonist clearance: dispatch preimage drift at %#x", pc)
		}
	}

	body, err := buildProtagonistBodyRegion()
	if err != nil {
		return nil, err
	}
	out := bytes.Clone(stage)
	copy(out[lo:hi], body)

	// Coordinate the four resident protagonist formatter routes inline without
	// modifying 0x8007f8e4..0x8007f8f8 used by the school trip continuation.
	for _, q := range protagonistFormatterQueueSites {
		oldBase := get(retail, q-0x28)
		if oldBase>>26 != 9 || (oldBase>>21)&31 != 0 || oldBase&0xffff != 0xff98 || get(stage, q-0x28) != oldBase {
			return nil, fmt.Errorf("protagonist clearance: label base preimage drift at %#x", q-0x28)
		}
		if get(retail, q) != jalWord(protagonistQueueFn) || get(stage, q) != jalWord(C10EXETerminalGate) {
			return nil, fmt.Errorf("protagonist clearance: terminal gate preimage drift at %#x", q)
		}
		qLo, qHi := int(q+4-Base), int(q+0x60-Base)
		if !bytes.Equal(retail[qLo:qHi], stage[qLo:qHi]) {
			return nil, fmt.Errorf("protagonist clearance: route body drift at %#x", q)
		}
		sra := get(retail, q+0x0c)
		moveY := get(retail, q+0x1c)
		lui1 := get(retail, q+0x2c)
		lui2 := get(retail, q+0x30)
		addiu2 := get(retail, q+0x34)
		r1 := (lui1 >> 16) & 31
		r2 := (lui2 >> 16) & 31
		if get(retail, q+0x04) != 0xafa00010 ||
			get(retail, q+0x08) != 0x00112c00 ||
			sra>>26 != 0 || sra&0x3f != 3 || (sra>>16)&31 != 5 || (sra>>6)&31 != 16 ||
			moveY>>26 != 0 || moveY&0x3f != 0x25 || (moveY>>11)&31 != 5 || (moveY>>21)&31 != (sra>>11)&31 ||
			get(retail, q+0x20) != 0x2404ffaa ||
			get(retail, q+0x24) != jalWord(protagonistQueueFn) ||
			get(retail, q+0x28) != 0xafa00010 ||
			lui1>>26 != 15 || (lui1&0xffff) != 0x800b ||
			lui2>>26 != 15 || (lui2&0xffff) != 0x800b ||
			addiu2>>26 != 9 || (addiu2>>21)&31 != r2 || (addiu2>>16)&31 != r2 ||
			r1 == 0 || r2 == 0 || r1 == r2 ||
			get(retail, q+0x48) != 0x2404ffb8 ||
			get(retail, q+0x58) != jalWord(protagonistParserFn) {
			return nil, fmt.Errorf("protagonist clearance: formatter route opcode drift at %#x", q)
		}
		put := func(pc, word uint32) {
			binary.LittleEndian.PutUint32(out[pc-Base:], word)
		}
		put(q-0x28, (oldBase&0xffff0000)|0xff9e) // addiu r, zero, -98
		put(q+0x08, 0x02202825)                 // or a1, s1, zero
		put(q+0x0c, 0x87a40286)                 // lh a0, 0x286(sp)
		put(q+0x1c, 0x00042080)                 // sll a0, a0, 2
		put(q+0x20, 0x2484ff9a)                 // addiu a0, a0, -102
		put(q+0x28, 0xafa40050)                 // sw a0, 0x50(sp)
		put(q+0x30, 0x87a40050)                 // lh a0, 0x50(sp)
		put(q+0x34, (addiu2&0xfc1fffff)|(r1<<21))
		put(q+0x48, 0x24840010)                 // addiu a0, a0, 16
	}
	return out, nil
}
