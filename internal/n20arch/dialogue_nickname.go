package n20arch

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

// Selector three chooses the saved nickname or family plus the native suffix.
// Match the finished native string, not the relationship flag. The packed
// core checks its complete output extent before storing even the first byte.
func nicknamePContinuation(entry, matchExisting, restore uint32) []byte {
	a := &miniAsm{labels: map[string]int{}}
	w := a.w
	w(olLW(8, 29, 0x34))
	w(0)
	w(olIType(12, 8, 8, 0xff))
	w(olADDIU(9, 0, 3))
	a.b(5, 8, 9, "existing")
	w(0)
	w(olLUI(4, 0x800e6364))
	w(olORI(4, 4, 0x6364))
	w(olLUI(5, givenKunExtended))
	w(olORI(5, 5, givenKunExtended&0xffff))
	w(olAddu(8, 4, 0))
	w(olAddu(9, 5, 0))
	w(olADDIU(10, 0, 11))
	a.label("compare")
	w(olLBU(11, 8, 0))
	w(olLBU(12, 9, 0))
	w(0)
	a.b(5, 11, 12, "existing")
	w(0)
	a.b(4, 11, 0, "convert")
	w(olADDIU(8, 8, 1))
	w(olADDIU(10, 10, -1))
	a.b(5, 10, 0, "compare")
	w(olADDIU(9, 9, 1))
	a.label("existing")
	w(jWord(matchExisting))
	w(0)
	a.label("convert")
	w(olADDIU(6, 0, 16))
	w(jalWord(OLBodyBase))
	w(olADDIU(7, 0, 5))
	// A rejected conversion leaves the native bytes intact.
	w(jWord(restore))
	w(0)
	a.resolve()
	a.resolveJLabels(entry)
	return words(a.words...)
}

// DATE selectors zero and three can return a saved nickname. A rejected
// conversion for selector zero resumes the existing name and suffix matcher.
func dateNicknameContinuation(entry, matchExisting, restore uint32) []byte {
	a := &miniAsm{labels: map[string]int{}}
	w := a.w
	w(olLW(8, 29, 0x34))
	w(0)
	w(olIType(12, 8, 8, 0xff))
	a.b(4, 8, 0, "selected")
	w(olADDIU(9, 0, 3))
	a.b(5, 8, 9, "existing")
	w(0)
	a.label("selected")
	w(olLUI(4, 0x800e6364))
	w(olORI(4, 4, 0x6364))
	w(olLUI(5, givenKunExtended))
	w(olORI(5, 5, givenKunExtended&0xffff))
	w(olAddu(8, 4, 0))
	w(olAddu(9, 5, 0))
	w(olADDIU(10, 0, 11))
	a.label("compare")
	w(olLBU(11, 8, 0))
	w(olLBU(12, 9, 0))
	w(0)
	a.b(5, 11, 12, "existing")
	w(0)
	a.b(4, 11, 0, "convert")
	w(olADDIU(8, 8, 1))
	w(olADDIU(10, 10, -1))
	a.b(5, 10, 0, "compare")
	w(olADDIU(9, 9, 1))
	a.label("existing")
	w(jWord(matchExisting))
	w(0)
	a.label("convert")
	w(olADDIU(6, 0, 16))
	w(jalWord(OLBodyBase))
	w(olADDIU(7, 0, 5))
	a.b(5, 2, 0, "return")
	w(olLW(8, 29, 0x34))
	w(0)
	w(olIType(12, 8, 8, 0xff))
	a.b(4, 8, 0, "existing")
	w(0)
	a.label("return")
	w(jWord(restore))
	w(0)
	a.resolve()
	a.resolveJLabels(entry)
	return words(a.words...)
}

// GEKO selectors three and six can return the saved nickname.
func gekoNicknameContinuation(entry, matchExisting, restore uint32) []byte {
	a := &miniAsm{labels: map[string]int{}}
	w := a.w
	w(olLW(8, 29, 0x34))
	w(0)
	w(olIType(12, 8, 8, 0xff))
	w(olADDIU(9, 0, 6))
	a.b(4, 8, 9, "selected")
	w(olADDIU(9, 0, 3))
	a.b(5, 8, 9, "existing")
	w(0)
	a.label("selected")
	w(olLUI(4, 0x800e6364))
	w(olORI(4, 4, 0x6364))
	w(olLUI(5, givenKunExtended))
	w(olORI(5, 5, givenKunExtended&0xffff))
	w(olAddu(8, 4, 0))
	w(olAddu(9, 5, 0))
	w(olADDIU(10, 0, 11))
	a.label("compare")
	w(olLBU(11, 8, 0))
	w(olLBU(12, 9, 0))
	w(0)
	a.b(5, 11, 12, "existing")
	w(0)
	a.b(4, 11, 0, "convert")
	w(olADDIU(8, 8, 1))
	w(olADDIU(10, 10, -1))
	a.b(5, 10, 0, "compare")
	w(olADDIU(9, 9, 1))
	a.label("existing")
	w(jWord(matchExisting))
	w(0)
	a.label("convert")
	w(olADDIU(6, 0, 16))
	w(jalWord(OLBodyBase))
	w(olADDIU(7, 0, 5))
	a.b(5, 2, 0, "return")
	w(olLW(8, 29, 0x34))
	w(0)
	w(olIType(12, 8, 8, 0xff))
	w(olADDIU(9, 0, 6))
	a.b(4, 8, 9, "existing")
	w(0)
	a.label("return")
	w(jWord(restore))
	w(0)
	a.resolve()
	a.resolveJLabels(entry)
	return words(a.words...)
}

func refreshNicknameVerifier(m *OverlayFieldPrepModule) error {
	m.Sum32, m.XOR32 = 0, 0
	for i := 0; i < len(m.Body); i += 4 {
		v := binary.LittleEndian.Uint32(m.Body[i:])
		m.Sum32 += v
		m.XOR32 ^= v
	}
	m.BodyLen = len(m.Body)
	m.BodyEndRAM = OLBodyBase + uint32(m.BodyLen)
	binary.LittleEndian.PutUint32(m.Guard[4:], uint32(m.BodyLen))
	binary.LittleEndian.PutUint32(m.Guard[8:], m.Sum32)
	binary.LittleEndian.PutUint32(m.Guard[12:], m.XOR32)
	v, err := buildOverlayVerifierMagic(OLFieldPrepMagicWord, m.Sum32, m.XOR32, uint32(m.BodyLen))
	if err != nil || len(v) != m.VerifierBytes {
		return fmt.Errorf("nickname verifier geometry")
	}
	copy(m.Guard[OLVerifierRAM-OLGuardBase:], v)
	return nil
}

func ordinaryNicknameCarrier(name string) bool {
	switch name {
	case "BUNKAKEN.EXN", "ENDING.EXN", "KANGEI.EXN", "MASTER.EXN", "OMIMAI.EXN", "RENSYU.EXN", "TAIIKU.EXN":
		return true
	}
	return false
}

// Preserve the second dispatch entry and its queue adapter when present.
func nicknameQueueModule(base OverlayFieldPrepModule) (OverlayFieldPrepModule, error) {
	m := base
	m.Body, m.Guard = bytes.Clone(base.Body), bytes.Clone(base.Guard)
	adapterRAM := align16(OLBodyBase + uint32(len(m.Body)))
	adapter, err := buildOptionQueueShim(OLBodyBase)
	if err != nil {
		return m, err
	}
	for len(m.Body) < int(adapterRAM-OLBodyBase) {
		m.Body = append(m.Body, 0)
	}
	m.Body = append(m.Body, adapter...)
	for len(m.Body)%16 != 0 {
		m.Body = append(m.Body, 0)
	}
	if len(m.Body) != 3808 || int(OLVerifierRAM-OLGuardBase)+m.VerifierBytes > directQueueStubOffset {
		return m, fmt.Errorf("dialogue nickname queue geometry")
	}
	second, err := buildDispatchStub(optionQueueRetail, adapterRAM)
	if err != nil || len(second) != 24 || directQueueStubOffset+len(second) > len(m.Guard) {
		return m, fmt.Errorf("dialogue nickname queue dispatch")
	}
	copy(m.Guard[directQueueStubOffset:], second)
	if err = refreshNicknameVerifier(&m); err != nil {
		return m, err
	}
	return m, nil
}

func compactValenRotation(entry uint32) []byte {
	a := &miniAsm{labels: map[string]int{}}
	w := a.w
	w(olADDIU(29, 29, -0x30))
	w(olSW(31, 29, 0x20))
	w(jalWord(OLStubRAM))
	w(0)
	w(olLUI(8, valenSanRotationAddress+0x8000))
	w(olADDIU(8, 8, -24176))
	// Compare the complete suffix and terminator using aligned loads.
	for _, q := range []struct {
		op  uint32
		off uint16
		v   uint32
	}{{0x24, 5, 0xa0}, {0x25, 6, 0xf3ad}, {0x25, 8, 0xeee1}, {0x24, 10, 0}} {
		w(olIType(q.op, 8, 9, q.off))
		w(olORI(10, 0, q.v))
		a.b(5, 9, 10, "return")
		w(0)
	}
	// Validate the five leading bytes before writing.
	w(olADDIU(11, 8, 5))
	w(olAddu(12, 8, 0))
	a.label("scan")
	w(olLBU(9, 12, 0))
	w(olADDIU(12, 12, 1))
	w(olADDIU(10, 9, -0xa0))
	w(olSLTIU(10, 10, 0x5b))
	a.b(4, 10, 0, "return")
	w(0)
	a.b(5, 12, 11, "scan")
	w(0)
	w(olADDIU(9, 0, 0xad))
	w(olSB(9, 8, 5))
	w(olORI(9, 0, 0xe1f3))
	w(olIType(0x29, 8, 9, 6))
	w(olORI(9, 0, 0xa0ee))
	w(olIType(0x29, 8, 9, 8))
	a.label("return")
	w(olLW(31, 29, 0x20))
	w(0)
	w(olJR(31))
	w(olADDIU(29, 29, 0x30))
	a.resolve()
	a.resolveJLabels(entry)
	return words(a.words...)
}

// The two direct producers use a destination/selector ABI. Match the
// native result against the saved source before using the bounded core.
func compactDATE2NativePAdapter(entry uint32) []byte {
	a := &miniAsm{labels: map[string]int{}}
	w := a.w
	addr := func(r, v uint32) { w(olLUI(r, v)); w(olORI(r, r, v&0xffff)) }
	addr(8, givenKunExtended)
	a.b(5, 4, 8, "native")
	w(0)
	a.b(5, 5, 0, "native")
	w(0)
	w(olADDIU(29, 29, -0x40))
	w(olSW(31, 29, 0x30))
	w(jalWord(date2NativePOriginal))
	w(0)
	w(olSW(2, 29, 0x34))
	w(olSW(3, 29, 0x38))
	addr(4, date2Nickname)
	addr(5, givenKunExtended)
	w(olAddu(8, 4, 0))
	w(olAddu(9, 5, 0))
	w(olADDIU(10, 0, 8))
	a.label("nickname")
	w(olLBU(11, 8, 0))
	w(olLBU(12, 9, 0))
	w(0)
	a.b(5, 11, 12, "given")
	w(olADDIU(8, 8, 1))
	a.b(4, 11, 0, "nickconvert")
	w(olADDIU(9, 9, 1))
	w(olADDIU(10, 10, -1))
	a.b(5, 10, 0, "nickname")
	w(0)
	a.b(4, 0, 0, "return")
	w(0)
	a.label("given")
	addr(4, OLFieldPrepSavedGiv)
	w(olAddu(8, 4, 0))
	w(olAddu(9, 5, 0))
	w(olADDIU(10, 0, 6))
	a.label("match")
	w(olLBU(11, 8, 0))
	w(olLBU(12, 9, 0))
	w(0)
	a.b(4, 11, 0, "suffix")
	w(0)
	a.b(4, 10, 0, "return")
	w(0)
	a.b(5, 11, 12, "return")
	w(olADDIU(8, 8, 1))
	w(olADDIU(10, 10, -1))
	a.b(4, 0, 0, "match")
	w(olADDIU(9, 9, 1))
	a.label("suffix")
	w(olADDIU(13, 0, 0x8c))
	a.b(5, 12, 13, "return")
	w(olLBU(11, 9, 1))
	w(olADDIU(13, 0, 0x4e))
	a.b(5, 11, 13, "return")
	w(olLBU(11, 9, 2))
	w(0)
	a.b(5, 11, 0, "return")
	w(olADDIU(7, 0, 0x103))
	a.b(4, 0, 0, "convert")
	w(0)
	a.label("nickconvert")
	w(olADDIU(7, 0, 5))
	a.label("convert")
	// The core preflights its entire encoded output before any destination store.
	w(jalWord(OLBodyBase))
	w(olADDIU(6, 0, 16))
	a.label("return")
	w(olLW(2, 29, 0x34))
	w(olLW(3, 29, 0x38))
	w(olLW(31, 29, 0x30))
	w(0)
	w(olJR(31))
	w(olADDIU(29, 29, 0x40))
	a.label("native")
	w(jWord(date2NativePOriginal))
	w(0)
	a.resolve()
	a.resolveJLabels(entry)
	return words(a.words...)
}

// PlanDialogueNickname extends the authenticated field preparation carriers.
// DATE and GEKO retain their independent speaker and saved-family extensions.
func PlanDialogueNickname(name string, original, current []byte) ([]byte, error) {
	return planDialogueNickname(name, original, current, sharedNicknameContinuation)
}

func planDialogueNickname(name string, original, current []byte, continuation func(uint32, uint32, uint32) []byte) ([]byte, error) {
	fail := func(reason string) ([]byte, error) {
		return nil, fmt.Errorf("dialogue nickname %s: %s", name, reason)
	}
	if (name != "DATE.EXN" && name != "GEKO.EXN" && !ordinaryNicknameCarrier(name) && name != "VALEN.EXN" && name != "DATE2.EXN") || len(original) != 196608 || len(current) != len(original) || sha(original) != OverlaySHA[name] || !allZero(original[OLPayloadFileOff:OLPayloadEndOff]) {
		return fail("source identity or reservation")
	}
	base, err := buildOverlayFieldPrepModuleAtWithGivenKun(N20RelocFamilyAddr, N20RelocGivenAddr, N20RelocSlotBytes, true)
	if err != nil {
		return nil, err
	}
	if base.BodyLen != 3584 || base.VerifierBytes != 184 {
		return fail("base geometry")
	}
	m := base
	if name == "GEKO.EXN" {
		m, err = extendSavedFamilyFieldPrepModule(base, false)
		if err != nil {
			return nil, err
		}
	} else if name == "DATE2.EXN" {
		m, err = extendDATE2NativePModule(base)
		if err != nil {
			return nil, err
		}
	} else if name == "VALEN.EXN" {
		m, err = valenSanExtendedModule(base)
		if err != nil {
			return nil, err
		}
	} else if name == "BUNKAKEN.EXN" || name == "MASTER.EXN" {
		m, err = nicknameQueueModule(base)
		if err != nil {
			return nil, err
		}
	} else if name == "DATE.EXN" {
		m.Body, m.Guard = bytes.Clone(base.Body), bytes.Clone(base.Guard)
		shim, e := BuildCompactSpeakerShim(OLBodyBase)
		if e != nil {
			return nil, e
		}
		m.Body = append(m.Body, shim...)
		for len(m.Body)%16 != 0 {
			m.Body = append(m.Body, 0)
		}
		stub, e := buildDispatchStub(OLOriginalSpeaker, base.ModuleEnd())
		if e != nil {
			return nil, e
		}
		copy(m.Guard[OLFullNameStubRAM-OLGuardBase:], stub)
		binary.LittleEndian.PutUint32(m.Guard[OLGuardBytes-4:], dateActivityMarker)
		if e := refreshNicknameVerifier(&m); e != nil {
			return nil, e
		}
	}
	m.Body, m.Guard = bytes.Clone(m.Body), bytes.Clone(m.Guard)
	if !bytes.Equal(current[OLPayloadFileOff:OLGuardFileEnd], m.Guard) || !bytes.Equal(current[OLBodyFileOff:OLBodyFileOff+len(m.Body)], m.Body) || !allZero(current[OLBodyFileOff+len(m.Body):OLPayloadEndOff]) {
		return fail("inherited body, guard or tail drift")
	}
	if name == "VALEN.EXN" {
		off := int(valenDynamicFieldPrepPC - OverlaySlotBase)
		if binary.LittleEndian.Uint32(current[off:]) != jalWord(base.ModuleEnd()) || !bytes.Equal(current[off+4:off+8], original[off+4:off+8]) || len(m.Body) != 3936 {
			return fail("Valentine call or suffix geometry")
		}
		m.Body = append(bytes.Clone(base.Body), compactValenRotation(base.ModuleEnd())...)
		for len(m.Body)%16 != 0 {
			m.Body = append(m.Body, 0)
		}
		if len(m.Body) != 3760 {
			return fail("Valentine suffix size")
		}
	}
	if name == "DATE2.EXN" {
		sites, e := date2NativePWords(original)
		if e != nil {
			return nil, e
		}
		for _, site := range sites {
			off := site.PC - OverlaySlotBase
			if binary.LittleEndian.Uint32(current[off:]) != site.New || !bytes.Equal(current[off+4:off+8], original[off+4:off+8]) {
				return fail("direct producer call drift")
			}
		}
		m.Body = append(bytes.Clone(base.Body), compactDATE2NativePAdapter(base.ModuleEnd())...)
		for len(m.Body)%16 != 0 {
			m.Body = append(m.Body, 0)
		}
	}

	word := func(i int) uint32 { return binary.LittleEndian.Uint32(base.Body[i:]) }
	start := int(base.ShimBodyRAM - OLBodyBase)
	if word(start+8) != jalWord(OLFieldPrepOriginal) || word(start+12) != 0 || word(start+16) != olSW(2, 29, OLFieldPrepV0Off) {
		return fail("native call delay drift")
	}
	// Locate the unique existing P matcher and return, using their exact
	// generated instructions. Do not move either or any inherited stub.
	match, restore, branch := -1, -1, -1
	for i := start; i+24 <= len(base.Body); i += 4 {
		if word(i) == olADDIU(15, 0, 0) && word(i+4)>>16 == olIType(4, 15, 0, 0)>>16 && word(i+8) == 0 {
			if match >= 0 {
				return fail("ambiguous matcher")
			}
			match = i
		}
		if word(i) == olLW(2, 29, OLFieldPrepV0Off) && word(i+4) == olLW(3, 29, OLFieldPrepV1Off) && word(i+8) == olLW(31, 29, OLFieldPrepRAOff) && word(i+12) == 0 && word(i+16) == olJR(31) && word(i+20) == olADDIU(29, 29, OLFieldPrepFrame) {
			if restore >= 0 {
				return fail("ambiguous return")
			}
			restore = i
		}
	}
	if match < 0 || restore < 0 {
		return fail("matcher or return missing")
	}
	for i := start; i < match; i += 4 {
		v := word(i)
		if v>>16 == olIType(4, 8, 0, 0)>>16 && i+4+int(int16(v))*4 == match && word(i+4) == 0 {
			if branch >= 0 {
				return fail("ambiguous copy exit")
			}
			branch = i
		}
	}
	if branch < 0 {
		return fail("copy exit missing")
	}
	entry := OLBodyBase + uint32(len(m.Body))
	// Save a0 in the unused word of the existing frame, then redirect
	// the exact successful given-copy exit. No new caller or stack frame.
	binary.LittleEndian.PutUint32(m.Body[start+12:], olSW(4, 29, 0x34))
	binary.LittleEndian.PutUint32(m.Body[branch:], olIType(4, 8, 0, uint16((int(entry-OLBodyBase)-branch-4)/4)))
	m.Body = append(m.Body, continuation(entry, OLBodyBase+uint32(match), OLBodyBase+uint32(restore))...)
	for len(m.Body)%16 != 0 {
		m.Body = append(m.Body, 0)
	}
	if len(m.Body) > OLBodyCapacity {
		return fail("body capacity")
	}
	if ordinaryNicknameCarrier(name) || name == "VALEN.EXN" || name == "DATE2.EXN" {
		if err := AssertCarrierPayload(name, original, OLBodyBase+uint32(len(m.Body))); err != nil {
			return nil, err
		}
	}
	if err := refreshNicknameVerifier(&m); err != nil {
		return nil, err
	}
	out := bytes.Clone(current)
	if name == "VALEN.EXN" || name == "DATE2.EXN" {
		clear(out[OLBodyFileOff:OLPayloadEndOff])
	}
	copy(out[OLPayloadFileOff:OLGuardFileEnd], m.Guard)
	copy(out[OLBodyFileOff:], m.Body)
	binary.BigEndian.PutUint16(out[len(out)-4:], packedTableChecksum(out))
	return out, nil
}

func sharedNicknameContinuation(entry, matchExisting, restore uint32) []byte {
	a := &miniAsm{labels: map[string]int{}}
	w := a.w
	w(olLBU(8, 29, 0x34))
	w(olADDIU(9, 0, 0x149))
	w(olSLTIU(10, 8, 9))
	a.b(4, 10, 0, "existing")
	w(0)
	w(olRType(8, 9, 9, 6))
	w(olIType(12, 9, 9, 1))
	a.b(4, 9, 0, "existing")
	w(0)
	w(olLUI(4, 0x800e6364))
	w(olORI(4, 4, 0x6364))
	w(olLUI(5, givenKunExtended))
	w(olORI(5, 5, givenKunExtended&0xffff))
	w(olAddu(8, 4, 0))
	w(olAddu(9, 5, 0))
	w(olADDIU(10, 0, 11))
	a.label("compare")
	w(olLBU(11, 8, 0))
	w(olLBU(12, 9, 0))
	w(0)
	a.b(5, 11, 12, "existing")
	w(0)
	a.b(4, 11, 0, "convert")
	w(olADDIU(8, 8, 1))
	w(olADDIU(10, 10, -1))
	a.b(5, 10, 0, "compare")
	w(olADDIU(9, 9, 1))
	a.label("existing")
	w(jWord(matchExisting))
	w(0)
	a.label("convert")
	w(olADDIU(6, 0, 16))
	w(jalWord(OLBodyBase))
	w(olADDIU(7, 0, 5))
	a.b(5, 2, 0, "return")
	w(olLBU(8, 29, 0x34))
	w(olADDIU(9, 0, 3))
	a.b(5, 8, 9, "existing")
	w(0)
	a.label("return")
	w(jWord(restore))
	w(0)
	a.resolve()
	a.resolveJLabels(entry)
	return words(a.words...)
}

// Keep the original module extent and every secondary entry address. Only
// the shared field preparation prefix and its verifier need to change.
func compactNicknameInCarrier(name string, original, composed []byte) ([]byte, error) {
	fail := func(reason string) ([]byte, error) {
		return nil, fmt.Errorf("compact dialogue names %s: %s", name, reason)
	}
	var size int
	var verifier func(uint32, uint32, uint32) ([]byte, error)
	switch name {
	case "BUNKASAI.EXN":
		size, verifier = 4000, buildFestivalVerifier
	case "SHUGAKU.EXN":
		size = 4048
		verifier = func(sum, xor, length uint32) ([]byte, error) {
			return buildOverlayVerifierMagic(OLFieldPrepMagicWord, sum, xor, length)
		}
	default:
		return fail("unsupported carrier")
	}
	if len(original) != 196608 || len(composed) != len(original) || sha(original) != OverlaySHA[name] ||
		binary.LittleEndian.Uint32(composed[OLPayloadFileOff:]) != OLFieldPrepMagicWord ||
		binary.LittleEndian.Uint32(composed[OLPayloadFileOff+4:]) != uint32(size) ||
		!allZero(composed[OLBodyFileOff+size:OLPayloadEndOff]) ||
		binary.BigEndian.Uint16(composed[len(composed)-4:]) != packedTableChecksum(composed) {
		return fail("carrier extent or checksum")
	}
	if err := AssertCarrierPayload(name, original, OLBodyBase+uint32(size)); err != nil {
		return nil, err
	}
	base, err := buildOverlayFieldPrepModuleAtWithGivenKun(N20RelocFamilyAddr, N20RelocGivenAddr, N20RelocSlotBytes, true)
	if err != nil {
		return nil, err
	}
	body := composed[OLBodyFileOff : OLBodyFileOff+size]
	if base.BodyLen != 3584 || base.ShimBytes != 1068 || !bytes.Equal(body[:base.BodyLen], base.Body) {
		return fail("field preparation prefix")
	}
	shim, err := buildFieldPrepShimWithOrder(OLBodyBase, base.ShimBodyRAM, base.FamilyDst, base.GivenDst, base.SlotBytes, true, true, true)
	if err != nil {
		return nil, err
	}
	start := int(base.ShimBodyRAM - OLBodyBase)
	if len(shim) != 1028 || start+len(shim) > base.BodyLen {
		return fail("field preparation size")
	}
	// Secondary entry points may call the packed core or the field preparation
	// entry, but must not jump to a relocated instruction inside the prefix.
	for off := base.BodyLen; off+4 <= len(body); off += 4 {
		w := binary.LittleEndian.Uint32(body[off:])
		var target uint32
		switch w >> 26 {
		case 2, 3:
			target = 0x80000000 | ((w & 0x3ffffff) << 2)
		case 1, 4, 5, 6, 7:
			target = uint32(int64(OLBodyBase) + int64(off) + 4 + int64(int16(w))*4)
		default:
			continue
		}
		if target > base.ShimBodyRAM && target < base.ModuleEnd() {
			return fail("secondary branch into field preparation")
		}
	}
	checksum := func(b []byte) (sum, xor uint32) {
		for off := 0; off < len(b); off += 4 {
			w := binary.LittleEndian.Uint32(b[off:])
			sum += w
			xor ^= w
		}
		return
	}
	sum, xor := checksum(body)
	v, err := verifier(sum, xor, uint32(size))
	voff := OLPayloadFileOff + int(OLVerifierRAM-OLGuardBase)
	if err != nil || voff+len(v) > OLGuardFileEnd || !bytes.Equal(composed[voff:voff+len(v)], v) ||
		binary.LittleEndian.Uint32(composed[OLPayloadFileOff+8:]) != sum || binary.LittleEndian.Uint32(composed[OLPayloadFileOff+12:]) != xor {
		return fail("verifier preimage")
	}
	out := bytes.Clone(composed)
	newBody := out[OLBodyFileOff : OLBodyFileOff+size]
	clear(newBody[start:base.BodyLen])
	copy(newBody[start:base.BodyLen], shim)
	sum, xor = checksum(newBody)
	newV, err := verifier(sum, xor, uint32(size))
	if err != nil || len(newV) != len(v) {
		return fail("verifier extent")
	}
	copy(out[voff:voff+len(v)], newV)
	binary.LittleEndian.PutUint32(out[OLPayloadFileOff+8:], sum)
	binary.LittleEndian.PutUint32(out[OLPayloadFileOff+12:], xor)
	binary.BigEndian.PutUint16(out[len(out)-4:], packedTableChecksum(out))
	return out, nil
}

// The source-specific composers validate their complete input before the
// shared prefix is replaced. No extra storage or caller changes are needed.
func PlanFestivalActivitySurnameWithNickname(originals map[string][]byte, current []byte) ([]byte, error) {
	out, err := PlanFestivalActivitySurname(originals, current)
	if err != nil {
		return nil, err
	}
	return compactNicknameInCarrier("BUNKASAI.EXN", originals["BUNKASAI.EXN"], out)
}

func PlanSchoolTripNarratorGeometryWithNickname(retail, exe, original, trip []byte) ([]byte, error) {
	out, err := PlanSchoolTripNarratorGeometry(retail, exe, original, trip)
	if err != nil {
		return nil, err
	}
	return compactNicknameInCarrier("SHUGAKU.EXN", original, out)
}
