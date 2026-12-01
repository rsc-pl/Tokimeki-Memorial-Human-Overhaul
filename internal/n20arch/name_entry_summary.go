package n20arch

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

// PlanNameEntrySummary converts the three confirmation fields without changing the editable records.
func PlanNameEntrySummary(original, current []byte) ([]byte, error) {
	if len(original) != OverlayLoadSectors*2048 || len(current) != len(original) || sha(original) != OverlaySHA["NAME_ENT.EXN"] {
		return nil, fmt.Errorf("name confirmation source identity drift")
	}
	old, err := buildSlotDrawShimVariant(UnifiedEntryRomRAM, true)
	if err != nil {
		return nil, err
	}
	sites := []uint32{0x8013800c, 0x80138028, 0x80138044}
	wide := append(append([]uint32(nil), nicknameFieldThirdFieldPCs...), sites[2])
	next, err := buildSlotDrawShimFields(UnifiedEntryRomRAM, true, wide)
	if err != nil {
		return nil, err
	}
	if len(next) < len(old) || len(next) > 0x200 || !bytes.Equal(current[UnifiedEntryShimOff:UnifiedEntryShimOff+len(old)], old) || !bytes.Equal(current[UnifiedEntryShimOff+len(old):UnifiedEntryShimOff+len(next)], make([]byte, len(next)-len(old))) {
		return nil, fmt.Errorf("name confirmation converter preimage drift")
	}
	out := bytes.Clone(current)
	for i, pc := range sites {
		off := int(pc - OverlaySlotBase)
		if !bytes.Equal(current[off-20:off+8], original[off-20:off+8]) || binary.LittleEndian.Uint32(original[off:]) != jalWord(optionQueueRetail) || binary.LittleEndian.Uint32(original[off+4:]) != olSW(0, 29, 0x10) || binary.LittleEndian.Uint32(original[off-16:]) != 0x24e7cc74+uint32(i*8) {
			return nil, fmt.Errorf("name confirmation field preimage drift at %#x", pc)
		}
		binary.LittleEndian.PutUint32(out[off:], jalWord(UnifiedEntryShimRAM))
	}
	const givenX = int(0x8013801c - OverlaySlotBase)
	if binary.LittleEndian.Uint32(current[givenX:]) != 0x00002025 {
		return nil, fmt.Errorf("name confirmation position preimage drift")
	}
	binary.LittleEndian.PutUint32(out[givenX:], olADDIU(4, 0, 24))
	copy(out[UnifiedEntryShimOff:], next)
	binary.BigEndian.PutUint16(out[len(out)-4:], packedTableChecksum(out))
	return out, nil
}

// PlanNameEntrySummaryBlank permits an explicit blank in the five-cell
// nickname on the confirmation screen. The other field callers do not set
// the opt-in flag; their converter and queue semantics remain unchanged.
func PlanNameEntrySummaryBlank(original, current []byte) ([]byte, error) {
	if len(original) != OverlayLoadSectors*2048 || len(current) != len(original) || sha(original) != OverlaySHA["NAME_ENT.EXN"] {
		return nil, fmt.Errorf("nickname confirmation source identity drift")
	}
	old, err := BuildN20PackedRomanizer(UnifiedEntryRomRAM)
	if err != nil {
		return nil, err
	}
	next, err := buildN20PackedRomanizer(UnifiedEntryRomRAM, true)
	if err != nil {
		return nil, err
	}
	const site uint32 = 0x80138044
	wide := append(append([]uint32(nil), nicknameFieldThirdFieldPCs...), site)
	oldShim, err := buildSlotDrawShimFields(UnifiedEntryRomRAM, true, wide)
	if err != nil {
		return nil, err
	}
	nextShim, err := buildSlotDrawShimFieldsMode(UnifiedEntryRomRAM, true, wide, true)
	if err != nil {
		return nil, err
	}
	at := int(site - OverlaySlotBase)
	if UnifiedEntryRomOff+len(next.Binary) > UnifiedEntryShimOff || len(nextShim) != len(oldShim) || UnifiedEntryShimOff+len(nextShim) != typedPreviewCodeOff ||
		!bytes.Equal(current[UnifiedEntryRomOff:UnifiedEntryRomOff+len(old.Binary)], old.Binary) ||
		!allZero(original[UnifiedEntryRomOff+len(old.Binary):UnifiedEntryShimOff]) ||
		!allZero(current[UnifiedEntryRomOff+len(old.Binary):UnifiedEntryShimOff]) ||
		!bytes.Equal(current[UnifiedEntryShimOff:typedPreviewCodeOff], oldShim) ||
		binary.LittleEndian.Uint32(current[at:]) != jalWord(UnifiedEntryShimRAM) ||
		!bytes.Equal(current[at-20:at], original[at-20:at]) || !bytes.Equal(current[at+4:at+8], original[at+4:at+8]) {
		return nil, fmt.Errorf("nickname confirmation converter extent or caller drift")
	}
	out := bytes.Clone(current)
	copy(out[UnifiedEntryRomOff:], next.Binary)
	copy(out[UnifiedEntryShimOff:], nextShim)
	binary.BigEndian.PutUint16(out[len(out)-4:], packedTableChecksum(out))
	return out, nil
}
