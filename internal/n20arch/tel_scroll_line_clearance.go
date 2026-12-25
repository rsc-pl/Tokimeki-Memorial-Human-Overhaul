package n20arch

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

const (
	telScrollHelperOff      = 0x25e00
	telScrollHelperEnd      = 0x26000
	telScrollHelperPC       = OverlaySlotBase + telScrollHelperOff
	telScrollLine1HookOff   = 0x253b0
	telScrollLine2HookOff   = 0x253fc
	telScrollEpiloguePC     = telDialogCloneEntry + 0x40c
	telScrollWrapperLoopRA  = telDialogueWrapperClone + 0x134
	telScrollNameTableAddr  = 0x800b35f4
	telScrollDefaultBodyX   = -72
	telScrollRightEdgeLimit = 160
)

func buildTELScrollLineHelper() ([]byte, error) {
	a := &miniAsm{labels: map[string]int{}}
	w := a.w
	slt := func(rd, rs, rt uint32) uint32 { return olRType(rs, rt, rd, 0x2a) }
	sll := func(rd, rt, sa uint32) uint32 { return (rt << 16) | (rd << 11) | (sa << 6) }

	// Authenticate the enclosing cloned multiline wrapper continuation call.
	w(olLW(12, 29, 28))
	w(0)
	w(olLUI(13, telScrollWrapperLoopRA))
	w(olORI(13, 13, telScrollWrapperLoopRA))
	a.b(5, 12, 13, "queue_now")
	w(0)

	// Only four-or-more-line messages (s3 >= 3 newlines) scroll continuation
	// rows onto the nameplate row. Shorter messages retain retail X = -72.
	w(olSLTIU(8, 19, 3))
	a.b(5, 8, 0, "queue_now")
	w(0)

	// Validate indexed speaker selector (0..11) from formatter argument slot.
	w(olLW(9, 29, 288))
	w(0)
	w(olSLTIU(8, 9, 12))
	a.b(4, 8, 0, "queue_now")
	w(0)

	// Load speaker string pointer from the indexed short-name table.
	w(sll(9, 9, 2))
	w(olLUI(8, telScrollNameTableAddr))
	w(olORI(8, 8, telScrollNameTableAddr))
	w(olAddu(8, 8, 9))
	w(olLW(8, 8, 0))
	w(0)
	a.b(4, 8, 0, "queue_now")
	w(0)

	// Bounded speaker scan (even length 8..12 bytes) tracking last byte.
	w(olADDIU(10, 0, 0)) // t2 = byte count
	w(olADDIU(13, 0, 0)) // t5 = last nonzero byte
	a.label("scan_name")
	w(olLBU(11, 8, 0))
	w(0)
	a.b(4, 11, 0, "name_done")
	w(0)
	w(olADDIU(10, 10, 1))
	w(olSLTIU(9, 10, 13))
	a.b(4, 9, 0, "queue_now")
	w(olAddu(13, 11, 0))
	w(olADDIU(8, 8, 1))
	a.j("scan_name")
	w(0)

	a.label("name_done")
	w(olIType(0x0c, 10, 9, 1))
	a.b(5, 9, 0, "queue_now")
	w(0)
	w(olSLTIU(9, 10, 8))
	a.b(5, 9, 0, "queue_now")
	w(0)

	// Derive desiredX = 7*len - 120, adjusting by -4 when the final byte is a
	// trailing 0xA0 pair pad so scrolled rows align with line 0 clearance.
	w(sll(11, 10, 3))
	w(olSUBU(11, 11, 10))
	w(olADDIU(11, 11, -120))
	w(olADDIU(9, 0, 0xa0))
	a.b(5, 13, 9, "desired_ready")
	w(0)
	w(olADDIU(11, 11, -4))

	// Scan the formatted continuation line at sp+92 (bounded to 64 bytes) and
	// clamp X so the line stays inside the right boundary and >= -72.
	a.label("desired_ready")
	w(olADDIU(8, 29, 92))
	w(olADDIU(12, 0, telScrollRightEdgeLimit))
	w(olADDIU(13, 0, 64))
	a.label("scan_line")
	w(olLBU(9, 8, 0))
	w(0)
	a.b(4, 9, 0, "line_done")
	w(0)
	w(olADDIU(12, 12, -7))
	w(olADDIU(8, 8, 1))
	w(olADDIU(13, 13, -1))
	a.b(5, 13, 0, "scan_line")
	w(0)
	a.j("queue_now")
	w(0)

	a.label("line_done")
	w(slt(9, 12, 4)) // maxX < -72 -> retain retail -72
	a.b(5, 9, 0, "queue_now")
	w(0)
	w(slt(9, 12, 11)) // if maxX < desiredX, use maxX; else desiredX
	a.b(5, 9, 0, "use_max")
	w(0)
	w(olAddu(4, 11, 0))
	a.j("queue_now")
	w(0)

	a.label("use_max")
	w(olAddu(4, 12, 0))

	a.label("queue_now")
	w(olAddu(6, 0, 0))
	w(olADDIU(7, 29, 92))
	w(jalWord(0x8004e788))
	w(olSW(0, 29, 16))
	w(jWord(telScrollEpiloguePC))
	w(0)

	a.resolve()
	a.resolveJLabels(telScrollHelperPC)
	out := words(a.words...)
	if len(out) > telScrollHelperEnd-telScrollHelperOff {
		return nil, fmt.Errorf("TEL scroll line clearance: helper size %d exceeds %d", len(out), telScrollHelperEnd-telScrollHelperOff)
	}
	return out, nil
}

// PlanTELScrollLineClearance coordinates continuation line X placement inside
// the TEL-local multiline clone for four-or-more-line wrapped messages with
// 8..12-byte indexed speaker labels. One-to-three-line messages and short
// speakers retain retail continuation X = -72. Runtime rendering safety
// remains unverified.
func PlanTELScrollLineClearance(exe, original, current []byte) ([]byte, error) {
	fail := func(s string) ([]byte, error) { return nil, fmt.Errorf("TEL scroll line clearance: %s", s) }
	if len(exe) != 667648 || sha(exe) != OriginalEXESHA {
		return fail("retail EXE identity")
	}
	if len(original) != 196608 || sha(original) != OverlaySHA["TEL.EXN"] || len(current) != len(original) {
		return fail("TEL overlay identity")
	}
	get := func(off int) uint32 { return binary.LittleEndian.Uint32(current[off:]) }
	for off, want := range map[int]uint32{
		0x25380:               0x8fad0120,           // lw t5, 288(sp)
		0x25388:               0x15a10009,           // bne t5, at, +0x24
		0x2538c:               0x2404ffb8,           // addiu a0, zero, -72
		telScrollLine1HookOff: 0x24050042,           // addiu a1, zero, 66
		telScrollLine1HookOff + 4: 0x00003025,       // or a2, zero, zero
		telScrollLine1HookOff + 8: 0x27a7005c,       // addiu a3, sp, 92
		telScrollLine1HookOff + 12: jalWord(0x8004e788),
		telScrollLine1HookOff + 16: 0xafa00010,      // sw zero, 16(sp)
		0x253cc:               0x8fae0120,           // lw t6, 288(sp)
		0x253d4:               0x15c10009,           // bne t6, at, +0x24
		0x253d8:               0x24050052,           // addiu a1, zero, 82
		telScrollLine2HookOff: 0x00003025,           // or a2, zero, zero
		telScrollLine2HookOff + 4: 0x27a7005c,       // addiu a3, sp, 92
		telScrollLine2HookOff + 8: jalWord(0x8004e788),
		telScrollLine2HookOff + 12: 0xafa00010,      // sw zero, 16(sp)
		0x2540c:               0x8fbf001c,           // lw ra, 28(sp)
	} {
		if get(off) != want {
			return fail(fmt.Sprintf("preimage drift at %#x", off))
		}
	}
	if !allZero(current[telScrollHelperOff:telScrollHelperEnd]) {
		return fail("helper window not zero")
	}
	helper, err := buildTELScrollLineHelper()
	if err != nil {
		return nil, err
	}
	out := bytes.Clone(current)
	copy(out[telScrollHelperOff:], helper)
	binary.LittleEndian.PutUint32(out[telScrollLine1HookOff:], jWord(telScrollHelperPC))
	binary.LittleEndian.PutUint32(out[telScrollLine1HookOff+4:], 0x24050042) // delay slot: a1 = 66
	binary.LittleEndian.PutUint32(out[telScrollLine2HookOff:], jWord(telScrollHelperPC))
	binary.LittleEndian.PutUint32(out[telScrollLine2HookOff+4:], 0)
	ck := packedTableChecksum(out)
	out[0x2fffc], out[0x2fffd] = byte(ck>>8), byte(ck)
	return out, nil
}
