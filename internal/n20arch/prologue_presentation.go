package n20arch

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

const (
	startupBodyCall     uint32 = 0x80144bfc
	startupBodyRetail   uint32 = 0x80050e8c
	startupNameOff             = 0x26000
	startupNameRAM      uint32 = OverlaySlotBase + startupNameOff
	startupNameEnd             = startupNameOff + 0x1000
	startupCloneBody           = startupNameRAM + 0x800
	startupCloneWrapper        = startupNameRAM + 0xd00
	startupCloneQueue          = startupNameRAM + 0xf00
)

// The two full-name rows share the native multiline dispatcher with all other
// prologue rows. Substitute only their source marker into stack-local text.
// Keep the native control, saved fields and original return path.
func buildStartupNameAdapter(mod OverlayLocalModule, labelPtr uint32) ([]byte, error) {
	a := &miniAsm{labels: map[string]int{}}
	w := func(v ...uint32) {
		for _, x := range v {
			a.w(x)
		}
	}
	add := func(d, s uint32, i int16) { w(olADDIU(d, s, i)) }
	mv := func(d, s uint32) { w(olAddu(d, s, 0)) }
	addr := func(d, v uint32) { w(olLUI(d, v), olORI(d, d, v)) }
	lw := func(d, s uint32, i int16) { w(olLW(d, s, i), 0) }
	lb := func(d, s uint32, i int16) { w(olLBU(d, s, i), 0) }
	sb := func(d, s uint32, i int16) { w(olSB(d, s, i)) }
	eq := func(x, y uint32, l string) { a.b(4, x, y, l); w(0) }
	ne := func(x, y uint32, l string) { a.b(5, x, y, l); w(0) }
	jump := func(l string) { eq(0, 0, l) }
	// The early guard does not change caller arguments or stack.
	ne(5, 0, "native")
	addr(9, 0x8014d180)
	lb(10, 9, 0)
	add(9, 0, 18)
	eq(10, 9, "shiori")
	add(9, 0, 15)
	ne(6, 9, "native")
	eq(10, 0, "row")
	add(9, 0, 8)
	ne(10, 9, "native")
	a.label("row")
	addr(9, 0x8014d958)
	w(olRType(0, 10, 10, 0)|(2<<6), olAddu(9, 9, 10))
	lw(9, 9, 0)
	ne(4, 9, "native")
	// Only the first line contains the original P token. Bound the total
	// source and require that all non-control bytes are packed ASCII.
	// 0x20 is the native wrapper newline. No arbitrary pointer is scanned.
	addr(9, 0x8014d1d0)
	w(olRType(4, 9, 11, 0x2b))
	ne(11, 0, "native")
	addr(9, 0x8014d958-96)
	w(olRType(9, 4, 11, 0x2b))
	ne(11, 0, "native")
	mv(9, 4)
	add(10, 0, 96)
	mv(11, 0)
	mv(12, 0)
	a.label("scan")
	lb(13, 9, 0)
	eq(13, 0, "scanned")
	add(14, 0, 0x20)
	ne(13, 14, "marker")
	add(12, 0, 1)
	w(olSLTIU(14, 12, 3))
	eq(14, 0, "native")
	jump("scan_next")
	a.label("marker")
	add(14, 0, 0x50)
	ne(13, 14, "latin")
	ne(12, 0, "native")
	add(11, 11, 1)
	jump("scan_next")
	a.label("latin")
	add(14, 13, -0xa0)
	w(olSLTIU(14, 14, 0x5b))
	eq(14, 0, "native")
	a.label("scan_next")
	add(9, 9, 1)
	add(10, 10, -1)
	ne(10, 0, "scan")
	jump("native")
	a.label("scanned")
	add(9, 0, 1)
	ne(11, 9, "native")
	// 28-byte full-name scratch and 128-byte wrapper input do not overlap.
	// The saved native argument registers are restored on either route.
	add(29, 29, -0xf0)
	for i, r := range []uint32{16, 17, 18, 19, 20, 21, 22, 23, 31} {
		w(olSW(r, 29, int16(0xc0+4*i)))
	}
	mv(16, 4)
	mv(17, 5)
	mv(18, 6)
	mv(19, 7)
	addr(4, OLA0SurnameField)
	addr(5, OLFieldPrepSavedGiv)
	add(6, 29, 0x20)
	add(7, 0, 28)
	mv(8, 0)
	// Use the overlay verifier; failure returns zero.
	add(11, 0, int16(mod.FullNameBodyRAM-OLBodyBase))
	a.j("call_verifier")
	w(0)
	a.label("verify_failed")
	mv(2, 0)
	w(olJR(31), 0)
	a.label("call_verifier")
	// Resolve the absolute failure address after local labels.
	failAddrPos := len(a.words)
	w(0, 0)
	w(jalWord(OLVerifierRAM), 0)
	eq(2, 0, "fallback")
	// Calculate nameplate extent from the same converted family bytes. The
	// native speaker starts at -114/-121/-128 for 2/4/6+ packed bytes.
	add(10, 29, 0x20)
	mv(11, 0)
	a.label("family_count")
	lb(9, 10, 0)
	eq(9, 0, "fallback")
	add(12, 0, 0xa0)
	eq(9, 12, "family_counted")
	add(10, 10, 1)
	add(11, 11, 1)
	jump("family_count")
	a.label("family_counted")
	add(11, 11, 1)
	w(olRType(0, 11, 11, 2) | (1 << 6))
	add(23, 0, -86)
	add(9, 0, 2)
	w(olRType(11, 9, 10, 0x2b))
	ne(10, 0, "x_ready")
	add(23, 0, -85)
	eq(11, 9, "x_ready")
	w(olRType(0, 11, 11, 0) | (4 << 6))
	add(23, 11, -124)
	a.label("x_ready")
	mv(20, 16)
	add(21, 29, 0x40)
	a.label("prefix")
	lb(9, 20, 0)
	add(10, 0, 0x50)
	eq(9, 10, "name")
	sb(9, 21, 0)
	add(20, 20, 1)
	add(21, 21, 1)
	jump("prefix")
	a.label("name")
	mv(22, 21)
	add(20, 20, 1)
	add(10, 29, 0x20)
	a.label("name_loop")
	lb(9, 10, 0)
	eq(9, 0, "suffix")
	sb(9, 21, 0)
	add(21, 21, 1)
	add(10, 10, 1)
	jump("name_loop")
	a.label("suffix")
	lb(9, 20, 0)
	eq(9, 0, "line_end")
	add(10, 0, 0x20)
	eq(9, 10, "line_end")
	sb(9, 21, 0)
	add(21, 21, 1)
	add(20, 20, 1)
	jump("suffix")
	a.label("line_end")
	// Pad only at the first line boundary; the original subsequent lines
	// already have native pair alignment. No interword space is removed.
	add(10, 29, 0x40)
	w(olSUBU(11, 21, 10), olIType(12, 11, 12, 1))
	eq(12, 0, "width")
	add(12, 0, 0xa0)
	sb(12, 21, 0)
	add(21, 21, 1)
	add(11, 11, 1)
	a.label("width")
	// The native formatter prefixes an additional two-byte quote. Fit the
	// first line at the selected X using conservative sixteen-unit cells.
	// Remove an otherwise redundant trailing pad pair after a terminal period
	// only when needed. For longer names split before the original name marker.
	add(12, 0, 160)
	w(olSUBU(12, 12, 23))
	w(olRType(0, 12, 12, 2) | (3 << 6))
	add(12, 12, -2)
	w(olRType(12, 11, 13, 0x2b))
	eq(13, 0, "rest")
	lb(13, 21, -1)
	add(14, 0, 0xa0)
	ne(13, 14, "split")
	lb(13, 21, -2)
	ne(13, 14, "split")
	lb(13, 21, -3)
	add(14, 0, 0xae)
	ne(13, 14, "split")
	add(21, 21, -2)
	add(11, 11, -2)
	w(olRType(12, 11, 13, 0x2b))
	eq(13, 0, "rest")
	a.label("split")
	add(10, 29, 0x40)
	w(olSUBU(13, 22, 10))
	eq(13, 0, "fallback")
	w(olIType(12, 13, 14, 1))
	ne(14, 0, "fallback")
	w(olRType(12, 13, 14, 0x2b))
	ne(14, 0, "fallback")
	lb(14, 22, -1)
	add(15, 0, 0xa0)
	ne(14, 15, "fallback")
	w(olSUBU(14, 21, 22))
	w(olSLTIU(14, 14, 29))
	eq(14, 0, "fallback")
	addr(10, 0x8014d180)
	lb(10, 10, 0)
	eq(10, 0, "split_three")
	mv(10, 21)
	a.label("shift")
	eq(10, 22, "split_insert")
	lb(14, 10, -1)
	sb(14, 10, 0)
	add(10, 10, -1)
	jump("shift")
	a.label("split_insert")
	add(14, 0, 0x20)
	sb(14, 22, 0)
	add(21, 21, 1)
	jump("rest")
	// Row zero already has three native lines. Move the given name to
	// the second line, not an overlapping fourth line.
	a.label("split_three")
	lb(9, 20, 0)
	add(10, 0, 0x20)
	ne(9, 10, "fallback")
	lb(9, 20, -1)
	add(10, 0, 0xa0)
	ne(9, 10, "fallback")
	lb(9, 20, -2)
	add(10, 0, 0xae)
	ne(9, 10, "fallback")
	lb(9, 20, -3)
	add(10, 0, 0x50)
	ne(9, 10, "fallback")
	mv(21, 22)
	add(10, 29, 0x20)
	a.label("copy_family")
	lb(9, 10, 0)
	eq(9, 0, "fallback")
	add(14, 0, 0xa0)
	eq(9, 14, "family_end")
	sb(9, 21, 0)
	add(21, 21, 1)
	add(10, 10, 1)
	jump("copy_family")
	a.label("family_end")
	add(14, 29, 0x40)
	w(olSUBU(13, 21, 14), olIType(12, 13, 14, 1))
	eq(14, 0, "family_fit")
	add(14, 0, 0xa0)
	sb(14, 21, 0)
	add(21, 21, 1)
	add(13, 13, 1)
	a.label("family_fit")
	w(olRType(12, 13, 14, 0x2b))
	ne(14, 0, "fallback")
	add(14, 0, 0x20)
	sb(14, 21, 0)
	add(21, 21, 1)
	mv(22, 21)
	add(10, 10, 1)
	a.label("copy_given")
	lb(9, 10, 0)
	eq(9, 0, "given_end")
	sb(9, 21, 0)
	add(21, 21, 1)
	add(10, 10, 1)
	jump("copy_given")
	a.label("given_end")
	add(9, 0, 0xae)
	sb(9, 21, 0)
	add(9, 0, 0xa0)
	sb(9, 21, 1)
	add(21, 21, 2)
	add(20, 20, 1)
	a.label("copy_second")
	lb(9, 20, 0)
	eq(9, 0, "fallback")
	add(10, 0, 0x20)
	eq(9, 10, "second_end")
	sb(9, 21, 0)
	add(21, 21, 1)
	add(20, 20, 1)
	jump("copy_second")
	a.label("second_end")
	w(olSUBU(13, 21, 22), olIType(12, 13, 14, 1))
	eq(14, 0, "second_fit")
	lb(9, 21, -1)
	add(14, 0, 0xa0)
	ne(9, 14, "second_pad")
	add(21, 21, -1)
	add(13, 13, -1)
	jump("second_fit")
	a.label("second_pad")
	sb(14, 21, 0)
	add(21, 21, 1)
	add(13, 13, 1)
	a.label("second_fit")
	w(olSLTIU(14, 13, 29))
	eq(14, 0, "fallback")
	a.label("rest")
	lb(9, 20, 0)
	sb(9, 21, 0)
	eq(9, 0, "converted")
	add(20, 20, 1)
	add(21, 21, 1)
	jump("rest")
	a.label("converted")
	add(4, 29, 0x40)
	jump("invoke_clone")
	a.label("fallback")
	mv(4, 16)
	a.label("invoke")
	mv(5, 17)
	mv(6, 18)
	mv(7, 19)
	w(jalWord(startupBodyRetail), 0)
	jump("return")
	a.label("invoke_clone")
	mv(5, 17)
	mv(6, 18)
	mv(7, 19)
	w(jalWord(startupCloneWrapper), 0)
	a.label("return")
	for i, r := range []uint32{16, 17, 18, 19, 20, 21, 22, 23, 31} {
		w(olLW(r, 29, int16(0xc0+4*i)))
	}
	w(0, olJR(31))
	add(29, 29, 0xf0)
	// The class introduction uses the source name table and the original wrapper.
	// Require the row pointer and the verified resident name pointer.
	a.label("shiori")
	ne(6, 0, "native")
	addr(9, 0x8014d958+18*4)
	lw(9, 9, 0)
	ne(4, 9, "native")
	addr(9, 0x800b35f4)
	lw(9, 9, 0)
	addr(10, labelPtr)
	ne(9, 10, "native")
	mv(10, 0)
	a.label("npc_count")
	lb(11, 9, 0)
	eq(11, 0, "npc_counted")
	add(12, 11, -0xa0)
	w(olSLTIU(12, 12, 0x5b))
	eq(12, 0, "native")
	add(9, 9, 1)
	add(10, 10, 1)
	w(olSLTIU(12, 10, 13))
	eq(12, 0, "native")
	jump("npc_count")
	a.label("npc_counted")
	w(olIType(12, 10, 11, 1))
	ne(11, 0, "native")
	add(11, 0, 8)
	ne(10, 11, "native")
	// An eight-byte label has conservative cell clearance at -58.
	add(29, 29, -0xf0)
	for i, r := range []uint32{16, 17, 18, 19, 20, 21, 22, 23, 31} {
		w(olSW(r, 29, int16(0xc0+4*i)))
	}
	mv(16, 4)
	mv(17, 5)
	mv(18, 6)
	mv(19, 7)
	add(23, 0, -58)
	jump("invoke_clone")
	a.label("native")
	w(jWord(startupBodyRetail), 0)
	a.resolve()
	a.resolveJLabels(startupNameRAM)
	failAddr := startupNameRAM + uint32(a.labels["verify_failed"]*4)
	a.words[failAddrPos] = olLUI(12, failAddr)
	a.words[failAddrPos+1] = olORI(12, 12, failAddr)
	b := words(a.words...)
	if len(b) > 0x800 {
		return nil, fmt.Errorf("prologue adapter exceeds its code extent: %d", len(b))
	}
	return b, nil
}

// PlanProloguePresentation scopes full-name expansion and nameplate clearance to three opening dialogue rows.
func PlanProloguePresentation(exe, finalEXE, original, current []byte) ([]byte, error) {
	if len(finalEXE) != len(exe) || len(original) != OverlayLoadSectors*2048 || len(current) != len(original) || sha(original) != OverlaySHA["NAME_ENT.EXN"] {
		return nil, fmt.Errorf("prologue source identity drift")
	}
	mod, e := BuildOverlayLocalModule()
	if e != nil {
		return nil, e
	}
	if !bytes.Equal(current[OLPayloadFileOff:OLGuardFileEnd], mod.Guard) || !bytes.Equal(current[OLBodyFileOff:OLBodyFileOff+len(mod.Body)], mod.Body) {
		return nil, fmt.Errorf("prologue name module drift")
	}
	off := int(startupBodyCall - OverlaySlotBase)
	if !bytes.Equal(current[off-36:off+8], original[off-36:off+8]) || binary.LittleEndian.Uint32(current[off:]) != jalWord(startupBodyRetail) {
		return nil, fmt.Errorf("prologue body caller drift")
	}
	if _, e := AuditNameEntLoadBoundary(exe, original, current); e != nil {
		return nil, e
	}
	// The copied routines must retain their native instructions in the final resident image.
	for _, r := range [][2]uint32{{telDialogOriginalEntry, telDialogOriginalEnd}, {telDialogueWrapperOriginal, telDialogueWrapperEnd}} {
		if !bytes.Equal(exe[r[0]-Base:r[1]-Base], finalEXE[r[0]-Base:r[1]-Base]) {
			return nil, fmt.Errorf("prologue formatter instructions changed")
		}
	}
	// Verify the name table pointer before embedding the runtime comparison.
	labelPtr := wordAt(finalEXE, 0x800b35f4)
	if labelPtr < Base || uint64(labelPtr)+13 > uint64(Base)+uint64(len(finalEXE)) {
		return nil, fmt.Errorf("prologue name table pointer outside resident data")
	}
	// Preserve the loader witnesses in the final resident image.
	for _, pc := range []uint32{0x80078E88, 0x80078E8C, 0x80078E90, 0x80078E94, 0x80078E98, 0x80078F8C, 0x80078FBC, 0x8007902C, 0x80079044, 0x80078A74, 0x80078C74} {
		if wordAt(exe, pc) != wordAt(finalEXE, pc) {
			return nil, fmt.Errorf("prologue overlay loader instructions changed")
		}
	}
	// Bounded direct and address-pair checks on the load-backed extent.
	for _, src := range [][]byte{exe, finalEXE, original, current} {
		for off := 0; off+4 <= len(src); off += 4 {
			v := binary.LittleEndian.Uint32(src[off:])
			raw := v
			if v>>26 == 2 || v>>26 == 3 {
				v = 0x80000000 | ((v & 0x3ffffff) << 2)
			}
			if v >= startupNameRAM && v < startupNameRAM+0x1000 {
				return nil, fmt.Errorf("prologue extent referenced before installation")
			}
			if raw>>26 != 15 {
				continue
			}
			upper := (raw & 0xffff) << 16
			reg := (raw >> 16) & 31
			for j := off + 4; j <= off+64 && j+4 <= len(src); j += 4 {
				w := binary.LittleEndian.Uint32(src[j:])
				if (w>>21)&31 != reg {
					continue
				}
				op := w >> 26
				switch op {
				case 8, 9, 13, 32, 33, 34, 35, 36, 37, 38, 40, 41, 42, 43, 46, 48, 50, 56, 58:
				default:
					continue
				}
				address := upper + uint32(int32(int16(w)))
				if op == 13 {
					address = upper | uint32(uint16(w))
				}
				if address >= startupNameRAM && address < startupNameRAM+0x1000 {
					return nil, fmt.Errorf("prologue extent address pair referenced before installation")
				}
			}
		}
	}
	if !allZero(original[startupNameOff:startupNameEnd]) || !allZero(current[startupNameOff:startupNameEnd]) {
		return nil, fmt.Errorf("prologue name window occupied")
	}
	code, e := buildStartupNameAdapter(mod, labelPtr)
	if e != nil {
		return nil, e
	}
	out := bytes.Clone(current)
	copy(out[startupNameOff:], code)
	// The verified routines use internal relative branches and external jumps.
	for _, r := range []struct{ lo, hi, dst uint32 }{{telDialogOriginalEntry, telDialogOriginalEnd, startupCloneBody}, {telDialogueWrapperOriginal, telDialogueWrapperEnd, startupCloneWrapper}} {
		raw := bytes.Clone(exe[r.lo-Base : r.hi-Base])
		calls := 0
		for i := 0; i < len(raw); i += 4 {
			pc := r.lo + uint32(i)
			v := binary.LittleEndian.Uint32(raw[i:])
			op := v >> 26
			if op == 1 || (op >= 4 && op <= 7) {
				dst := int64(pc) + 4 + int64(int16(v))*4
				if dst < int64(r.lo) || dst >= int64(r.hi) {
					return nil, fmt.Errorf("prologue clone external branch")
				}
			}
			if op == 2 || op == 3 {
				dst := 0x80000000 | ((v & 0x3ffffff) << 2)
				if dst >= r.lo && dst < r.hi {
					return nil, fmt.Errorf("prologue clone internal jump")
				}
			}
			if r.lo == telDialogueWrapperOriginal && v == jalWord(telDialogOriginalEntry) {
				binary.LittleEndian.PutUint32(raw[i:], jalWord(startupCloneBody))
				calls++
			}
		}
		if r.lo == telDialogueWrapperOriginal && calls != 2 {
			return nil, fmt.Errorf("prologue wrapper call count")
		}
		if r.lo == telDialogOriginalEntry {
			off := int(0x80051374 - r.lo)
			if !bytes.Equal(raw[off:off+8], words(0x24050032, 0x00003025)) {
				return nil, fmt.Errorf("prologue queue preimage")
			}
			copy(raw[off:], words(jWord(startupCloneQueue), 0))
		}
		copy(out[r.dst-OverlaySlotBase:], raw)
	}
	// The native quote is already formatted in sp+0xac. Guard actual width;
	// only the first queue's X can change. s7 is preserved by both clones.
	a := &miniAsm{labels: map[string]int{}}
	a.w(olADDIU(8, 29, 0xac))
	a.w(olADDIU(9, 0, 65))
	a.w(olADDIU(10, 0, 160))
	a.w(olSUBU(10, 10, 23))
	a.w(olRType(0, 10, 10, 2) | (3 << 6))
	a.label("scan")
	a.w(olLBU(11, 8, 0))
	a.w(0)
	a.b(4, 11, 0, "fit")
	a.w(0)
	a.w(olADDIU(8, 8, 1))
	a.w(olADDIU(9, 9, -1))
	a.w(olADDIU(10, 10, -1))
	a.b(4, 9, 0, "fallback")
	a.w(0)
	a.b(4, 0, 0, "scan")
	a.w(0)
	a.label("fit")
	a.b(1, 10, 0, "fallback")
	a.w(0)
	a.w(olAddu(4, 23, 0))
	a.b(4, 0, 0, "draw")
	a.w(0)
	a.label("fallback")
	a.w(olADDIU(4, 0, -86))
	a.label("draw")
	a.w(olADDIU(5, 0, 50))
	a.w(olAddu(6, 0, 0))
	a.w(olADDIU(7, 29, 0xac))
	a.w(jalWord(0x8004e788))
	a.w(olSW(0, 29, 0x10))
	a.w(jWord(startupCloneBody + (0x80051388 - telDialogOriginalEntry)))
	a.w(0)
	a.resolve()
	copy(out[startupCloneQueue-OverlaySlotBase:], words(a.words...))
	binary.LittleEndian.PutUint32(out[off:], jalWord(startupNameRAM))
	binary.BigEndian.PutUint16(out[len(out)-4:], packedTableChecksum(out))
	return out, nil
}
