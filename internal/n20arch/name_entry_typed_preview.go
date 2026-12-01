package n20arch

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

const (
	typedPreviewCodeOff  = 0x24c10
	typedPreviewTableOff = 0x24d00
	typedPreviewEndOff   = 0x25000
	typedPreviewCodeRAM  = OverlaySlotBase + typedPreviewCodeOff
	typedPreviewTableRAM = OverlaySlotBase + typedPreviewTableOff
)

// The editor uses one compact keyboard glyph per editable cell. The three
// refresh records retain their original coordinates, count and source data.
func buildTypedPreviewCode() []byte {
	const tableRAM = typedPreviewTableRAM
	a := &miniAsm{labels: map[string]int{}}
	w := a.w
	add := func(d, s uint32, n int16) { w(olADDIU(d, s, n)) }
	br := func(op, rs, rt uint32, l string) { a.b(op, rs, rt, l); w(0) }
	lhu := func(d, s uint32, n int16) { w(olIType(0x25, s, d, uint16(n))); w(0) }
	sh := func(d, s uint32, n int16) { w(olIType(0x29, s, d, uint16(n))) }
	// Frame: outgoing ABI arguments 0..0x17, 12-byte scratch at 0x20, RA at 0x3c.
	add(29, 29, -0x40)
	w(olSW(31, 29, 0x3c))
	w(olSW(0, 29, 0x10))
	add(8, 7, 0)
	add(9, 29, 0x20)
	add(10, 0, 3)
	w(olLUI(11, 0x80140000))
	w(olORI(11, 11, 0xcc84))
	br(5, 7, 11, "cell")
	add(10, 0, 5)
	a.label("cell")
	lhu(11, 8, 0)
	br(4, 11, 0, "done")
	// A full-width blank occupies exactly the original cell.
	w(olORI(12, 0, 0x4081))
	br(4, 11, 12, "emit")
	w(olLUI(12, tableRAM))
	w(olORI(12, 12, tableRAM&0xffff))
	add(13, 0, 162)
	a.label("lookup")
	lhu(14, 12, 0)
	br(4, 11, 14, "found")
	add(12, 12, 4)
	add(13, 13, -1)
	br(5, 13, 0, "lookup")
	br(4, 0, 0, "fallback")
	a.label("found")
	lhu(11, 12, 2)
	a.label("emit")
	sh(11, 9, 0)
	add(9, 9, 2)
	add(8, 8, 2)
	add(10, 10, -1)
	br(5, 10, 0, "cell")
	lhu(11, 8, 0)
	br(5, 11, 0, "fallback")
	a.label("done")
	sh(0, 9, 0)
	add(7, 29, 0x20)
	w(jalWord(QueueRAM))
	w(0)
	br(4, 0, 0, "return")
	a.label("fallback")
	w(jalWord(optionQueueRetail))
	w(0)
	a.label("return")
	w(olLW(31, 29, 0x3c))
	w(0)
	w(olJR(31))
	add(29, 29, 0x40)
	a.resolve()
	return words(a.words...)

}

// PlanTypedNamePreview substitutes only the three editor refresh calls.
// A field with a character outside the keyboard table takes the native path.
func PlanTypedNamePreview(exe, original, current []byte) ([]byte, error) {
	if sha(exe) != OriginalEXESHA || sha(original) != OverlaySHA["NAME_ENT.EXN"] || len(current) != len(original) || len(current) != OverlayLoadSectors*2048 {
		return nil, fmt.Errorf("typed name source identity drift")
	}
	alias, err := PlanKeyboardCacheAliasesOffline(exe, original)
	if err != nil {
		return nil, err
	}
	chain, err := PlanLocalNativeGlyphChainOffline(exe, original)
	if err != nil {
		return nil, err
	}
	if !bytes.Equal(current[nameEntryDrawShadowFileOff:nameEntryDrawShadowFileEnd], alias.Overlay[nameEntryDrawShadowFileOff:nameEntryDrawShadowFileEnd]) || !bytes.Equal(current[LocalExpanderFileOff:0x23a00], chain.Overlay[LocalExpanderFileOff:0x23a00]) || !bytes.Equal(current[nameEntryDrawGlyphAtlasFileOff:nameEntryDrawGlyphAtlasFileOff+AliasGlyphCount*18], chain.Overlay[nameEntryDrawGlyphAtlasFileOff:nameEntryDrawGlyphAtlasFileOff+AliasGlyphCount*18]) {
		return nil, fmt.Errorf("typed name glyph pipeline drift")
	}
	var table []byte
	seen := map[uint16]bool{}
	for _, a := range alias.Aliases {
		ptr := binary.LittleEndian.Uint32(original[nameEntryGridGridPtrFileOff+a.Row*4:])
		off := int(ptr-OverlaySlotBase) + a.Column*2
		raw := binary.LittleEndian.Uint16(original[off:])
		if raw == 0 || raw == 0x4081 || seen[raw] {
			return nil, fmt.Errorf("typed name source cell drift")
		}
		seen[raw] = true
		table = binary.LittleEndian.AppendUint16(table, raw)
		table = binary.LittleEndian.AppendUint16(table, a.Code>>8|a.Code<<8)
	}
	code := buildTypedPreviewCode()
	if len(seen) != AliasGlyphCount || typedPreviewCodeOff+len(code) > typedPreviewTableOff || typedPreviewTableOff+len(table) > typedPreviewEndOff || !bytes.Equal(original[typedPreviewCodeOff:typedPreviewEndOff], make([]byte, typedPreviewEndOff-typedPreviewCodeOff)) || !bytes.Equal(current[typedPreviewCodeOff:typedPreviewEndOff], original[typedPreviewCodeOff:typedPreviewEndOff]) {
		return nil, fmt.Errorf("typed name code or table extent drift")
	}
	// Guard the complete native refresh, including its fixed three-record count.
	start, end := int(0x80134b18-OverlaySlotBase), int(0x80134b94-OverlaySlotBase)
	if !bytes.Equal(current[start:end], original[start:end]) {
		return nil, fmt.Errorf("typed name refresh preimage drift")
	}
	out := bytes.Clone(current)
	for i, pc := range []uint32{0x80134b3c, 0x80134b58, 0x80134b74} {
		off := int(pc - OverlaySlotBase)
		if binary.LittleEndian.Uint32(original[off:]) != jalWord(optionQueueRetail) || binary.LittleEndian.Uint32(original[off+4:]) != olSW(0, 29, 0x10) || binary.LittleEndian.Uint32(original[off-16:]) != 0x24e7cc74+uint32(i*8) {
			return nil, fmt.Errorf("typed name field preimage drift at %#x", pc)
		}
		binary.LittleEndian.PutUint32(out[off:], jalWord(typedPreviewCodeRAM))
	}
	copy(out[typedPreviewCodeOff:], code)
	copy(out[typedPreviewTableOff:], table)
	binary.BigEndian.PutUint16(out[len(out)-4:], packedTableChecksum(out))
	return out, nil
}
