package n20arch

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

// PlanFixedNameSummary uses the existing resident name strings for the two
// fixed confirmation fields. It leaves the original literals and editor intact.
func PlanFixedNameSummary(exe, finalEXE, original, current []byte) ([]byte, error) {
	if sha(exe) != OriginalEXESHA || len(finalEXE) != len(exe) || sha(original) != OverlaySHA["NAME_ENT.EXN"] || len(current) != len(original) {
		return nil, fmt.Errorf("fixed confirmation source identity drift")
	}
	const familyTable uint32 = 0x800b35f4
	const givenSource uint32 = 0x800afb7c
	familyOriginal := wordAt(exe, familyTable)
	familyFinal := wordAt(finalEXE, familyTable)
	familyNext := wordAt(finalEXE, familyTable+4)
	if familyFinal != ShortHookSpareRAM || familyNext <= familyFinal || familyNext > ShortHookSpareRAM+ShortHookSpareBytes {
		return nil, fmt.Errorf("fixed confirmation short name table drift")
	}
	familyLimit := int(familyNext - familyFinal - 1)
	if familyLimit > 10 {
		familyLimit = 10
	}
	out := bytes.Clone(current)
	for _, s := range []struct {
		pc, literal, oldPtr, newPtr uint32
		max                         int
	}{
		{0x80138834, 0x8014b56c, familyOriginal, familyFinal, familyLimit},
		{0x80138850, 0x8014b574, givenSource, givenSource, 6},
	} {
		off := int(s.pc - OverlaySlotBase)
		lit := int(s.literal - OverlaySlotBase)
		if s.oldPtr < Base || uint64(s.oldPtr)+5 > uint64(Base)+uint64(len(exe)) || !bytes.Equal(exe[s.oldPtr-Base:s.oldPtr-Base+5], original[lit:lit+5]) || !bytes.Equal(current[lit:lit+8], original[lit:lit+8]) || !bytes.Equal(current[off-20:off+8], original[off-20:off+8]) || binary.LittleEndian.Uint32(original[off-20:]) != 0x3c078015 || binary.LittleEndian.Uint32(original[off-16:]) != 0x24e70000|uint32(uint16(s.literal)) || binary.LittleEndian.Uint32(original[off:]) != jalWord(optionQueueRetail) || binary.LittleEndian.Uint32(original[off+4:]) != olSW(0, 29, 0x10) {
			return nil, fmt.Errorf("fixed confirmation caller or source drift at %#x", s.pc)
		}
		if s.newPtr < Base || uint64(s.newPtr)+uint64(s.max)+1 > uint64(Base)+uint64(len(finalEXE)) {
			return nil, fmt.Errorf("fixed confirmation name pointer outside resident data")
		}
		raw := finalEXE[s.newPtr-Base : s.newPtr-Base+uint32(s.max)+1]
		end := bytes.IndexByte(raw, 0)
		if end <= 0 || end%2 != 0 || end > s.max {
			return nil, fmt.Errorf("fixed confirmation name length unsupported")
		}
		for i, b := range raw[:end] {
			c := b & 0x7f
			if b&0x80 == 0 || !((c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || c == '-' || c == '\'' || (c == ' ' && i == end-1)) {
				return nil, fmt.Errorf("fixed confirmation name encoding unsupported")
			}
		}
		// Use LUI/ORI, not a signed ADDIU, because the resident pointer can move.
		binary.LittleEndian.PutUint32(out[off-20:], olLUI(7, s.newPtr))
		binary.LittleEndian.PutUint32(out[off-16:], olORI(7, 7, s.newPtr&0xffff))
	}
	const x = int(0x80138844 - OverlaySlotBase)
	if binary.LittleEndian.Uint32(current[x:]) != 0x00002025 {
		return nil, fmt.Errorf("fixed confirmation position drift")
	}
	binary.LittleEndian.PutUint32(out[x:], olADDIU(4, 0, 24))
	binary.BigEndian.PutUint16(out[len(out)-4:], packedTableChecksum(out))
	return out, nil
}
