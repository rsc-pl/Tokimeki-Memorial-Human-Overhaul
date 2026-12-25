package n20arch

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

// PlanTypedNameUnderlineGeometry aligns the existing underline positions
// with the compact editor glyph pitch. Preserve each field's first anchor,
// the vertical coordinates, and all other primitive properties.
func PlanTypedNameUnderlineGeometry(exe, original, current []byte) ([]byte, error) {
	if sha(exe) != OriginalEXESHA || sha(original) != OverlaySHA["NAME_ENT.EXN"] || len(current) != len(original) || len(current) != OverlayLoadSectors*2048 {
		return nil, fmt.Errorf("typed field geometry source identity drift")
	}
	const start, end = 0x5a4, 0x730
	if !bytes.Equal(current[start:end], original[start:end]) || binary.LittleEndian.Uint32(current[0x1b8:]) != 0x2404000e {
		return nil, fmt.Errorf("typed field geometry initializer or glyph pitch drift")
	}
	const refreshStart, refreshEnd = 0x2b18, 0x2b94
	refresh := bytes.Clone(original[refreshStart:refreshEnd])
	for _, pc := range []uint32{0x80134b3c, 0x80134b58, 0x80134b74} {
		binary.LittleEndian.PutUint32(refresh[pc-OverlaySlotBase-refreshStart:], jalWord(typedPreviewCodeRAM))
	}
	code := buildTypedPreviewCode()
	if !bytes.Equal(refresh, current[refreshStart:refreshEnd]) || !bytes.Equal(code, current[typedPreviewCodeOff:typedPreviewCodeOff+len(code)]) {
		return nil, fmt.Errorf("typed field refresh drift")
	}
	out := bytes.Clone(current)
	index := 0
	for _, field := range []struct {
		origin int16
		cells  int
	}{{-104, 3}, {-48, 3}, {72, 5}} {
		for col := 0; col < field.cells; col++ {
			off := 0x5b4 + index*0x24
			w := binary.LittleEndian.Uint32(current[off:])
			r := w >> 16 & 31
			x := field.origin + 8 + int16(col*16)
			dst := uint16(0x6fe + index*0x44)
			if w != olADDIU(r, 0, x) || binary.LittleEndian.Uint32(current[off+4:]) != olIType(0x29, 1, r, dst) {
				return nil, fmt.Errorf("typed field coordinate drift at %#x", off)
			}
			binary.LittleEndian.PutUint32(out[off:], olADDIU(r, 0, field.origin+8+int16(col*14)))
			index++
		}
	}
	binary.BigEndian.PutUint16(out[len(out)-4:], packedTableChecksum(out))
	return out, nil
}

// PlanNameEntryGeometry applies the independent grid and typed-field layouts.
func PlanNameEntryGeometry(exe, original, current []byte) ([]byte, error) {
	grid, err := PlanKeyboardGeometry(exe, original, current)
	if err != nil {
		return nil, err
	}
	return PlanTypedNameUnderlineGeometry(exe, original, grid)
}
