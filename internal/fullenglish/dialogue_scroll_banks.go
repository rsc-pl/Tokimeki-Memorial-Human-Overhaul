package fullenglish

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"strings"
	"tokimemo/internal/script"
)

const dialogueScrollRows = 6

// Regular date dialogue banks loaded at dialogueBase.
var dateDialogueBanks = []dialogueBank{
	{"CDROM/SERIFU/DATE_FU.BIN", 44329, 23, 0},
	{"CDROM/SERIFU/DATE_KI.BIN", 44418, 24, 1},
	{"CDROM/SERIFU/DATE_HI.BIN", 44352, 21, 2},
	{"CDROM/SERIFU/DATE_KA.BIN", 44373, 22, 3},
	{"CDROM/SERIFU/DATE_NI.BIN", 44507, 22, 4},
	{"CDROM/SERIFU/DATE_KO.BIN", 44442, 23, 5},
	{"CDROM/SERIFU/DATE_KY.BIN", 44465, 21, 6},
	{"CDROM/SERIFU/DATE_KG.BIN", 44395, 23, 7},
	{"CDROM/SERIFU/DATE_AS.BIN", 44309, 20, 8},
	{"CDROM/SERIFU/DATE_MI.BIN", 44486, 21, 9},
	{"CDROM/SERIFU/DATE_SA.BIN", 44529, 22, 10},
}

func lookupDialogueLayoutBank(path string) (dialogueBank, bool, bool) {
	if b, ok := lookupDialogueBank(path); ok {
		return b, true, true
	}
	for _, b := range dateDialogueBanks {
		if b.path == path {
			return b, true, false
		}
	}
	return dialogueBank{}, false, false
}

var eventRootRanges = [12][][2]int{
	{{6, 14}}, {{37, 42}}, {{14, 21}}, {{24, 30}}, {{61, 67}}, {{42, 49}},
	{{49, 54}}, {{30, 37}}, {{0, 6}}, {{54, 61}}, {{67, 74}}, {{21, 24}, {74, 79}},
}
var dateRootInitializers = [11]uint32{0x80141004, 0x80141518, 0x801419fc, 0x80141ee0, 0x801423c4, 0x801428d8, 0x80142dec, 0x80143300, 0x80143814, 0x80143d28, 0x8014420c}

// Interpret the original straight-line table initializer, including its
// return delay slot. No branch or unknown register value is accepted.
func dialogueRootStores(overlay []byte, start uint32, first uint32, count int) (map[uint32]uint32, error) {
	stores, _, err := dialogueRootStoresChecked(overlay, start, first, count)
	return stores, err
}

func dialogueRootStoresChecked(overlay []byte, start uint32, first uint32, count int) (map[uint32]uint32, uint32, error) {
	regs := [32]uint32{}
	known := [32]bool{true}
	var written uint32
	stores := map[uint32]uint32{}
	returned := false
	for pc := start; pc < start+0x1000; pc += 4 {
		if pc < dialogueOverlayBase || int(pc-dialogueOverlayBase)+4 > len(overlay) {
			break
		}
		w := dialogueWord(overlay, pc)
		rs, rt, imm := w>>21&31, w>>16&31, w&65535
		op := w >> 26
		if returned && op != 43 {
			return nil, 0, fmt.Errorf("dialogue root return delay")
		}
		switch op {
		case 15:
			if rs != 0 || rt == 0 {
				return nil, 0, fmt.Errorf("dialogue root LUI")
			}
			regs[rt] = imm << 16
			known[rt] = true
			written |= 1 << rt
		case 13:
			if !known[rs] || rt == 0 {
				return nil, 0, fmt.Errorf("dialogue root ORI")
			}
			regs[rt] = regs[rs] | imm
			known[rt] = true
			written |= 1 << rt
		case 43:
			if !known[rs] || !known[rt] {
				return nil, 0, fmt.Errorf("dialogue root SW")
			}
			at := regs[rs] + uint32(int32(int16(imm)))
			if at < first || at >= first+uint32(count*12) || at%4 != 0 {
				return nil, 0, fmt.Errorf("dialogue root destination %#x", at)
			}
			if _, exists := stores[at]; exists {
				return nil, 0, fmt.Errorf("duplicate dialogue root")
			}
			stores[at] = regs[rt]
		default:
			if w != 0x03e00008 || returned {
				return nil, 0, fmt.Errorf("dialogue root opcode %#x", w)
			}
			returned = true
			continue
		}
		if returned {
			return stores, written, nil
		}
	}
	return nil, 0, fmt.Errorf("unterminated dialogue root initializer")
}

// Recover the native text-vector and parallel control entries from the
// exact original selector tables. A record is eligible only when every
// pointer to it is an ordinary (mode 0/1) utterance entry.
func dialogueOrdinarySlots(original, overlay []byte, b dialogueBank, event bool) (map[int]byte, error) {
	if len(overlay) != 96*2048 || fmt.Sprintf("%x", sha256.Sum256(overlay)) != "35035e4e3ebdd9b3aebf8affd049554ad6745f76dc27cd697a7b646ce3438ebc" {
		return nil, fmt.Errorf("unrecognized original date overlay")
	}
	start, first, count := uint32(0x8014b1f0), uint32(0x8015de50), 79
	if !event {
		if b.selector < 0 || b.selector >= len(dateRootInitializers) {
			return nil, fmt.Errorf("date selector")
		}
		start, first, count = dateRootInitializers[b.selector], 0x8015bdc0, 27
	}
	stores, e := dialogueRootStores(overlay, start, first, count)
	if e != nil {
		return nil, e
	}
	if (event && len(stores) != 237) || (!event && len(stores) != 81 && len(stores) != 78) {
		return nil, fmt.Errorf("dialogue root count %d", len(stores))
	}
	ranges := [][2]int{{0, count}}
	if event {
		ranges = eventRootRanges[b.selector]
	}
	read := func(off int) (int, error) {
		if off < 0 || off%4 != 0 || off+4 > len(original)-4 {
			return 0, fmt.Errorf("dialogue pointer slot %#x", off)
		}
		addr := binary.LittleEndian.Uint32(original[off:])
		if addr < dialogueBase || addr-dialogueBase >= uint32(len(original)-4) {
			return 0, fmt.Errorf("dialogue pointer target %#x", addr)
		}
		return int(addr - dialogueBase), nil
	}
	modes := map[int]byte{}
	for _, rr := range ranges {
		for i := rr[0]; i < rr[1]; i++ {
			rv, rok := stores[first+uint32(4*i)]
			fv, fok := stores[first+uint32(4*(i+count))]
			vv, vok := stores[first+uint32(4*(i+2*count))]
			if !rok && !fok && !vok && !event {
				continue
			}
			if !rok || !fok || !vok || rv < dialogueBase || fv < dialogueBase || vv < dialogueBase || vv-dialogueBase >= uint32(len(original)-4) {
				return nil, fmt.Errorf("invalid dialogue roots %d", i)
			}
			root, flags := int(rv-dialogueBase), int(fv-dialogueBase)
			firstControl, e := read(flags)
			if e != nil {
				return nil, e
			}
			groups := (firstControl - root) / 4
			if groups <= 0 || groups > 64 || (firstControl-root)%4 != 0 {
				return nil, fmt.Errorf("invalid dialogue group count %d", i)
			}
			for g := 0; g < groups; g++ {
				vec, e := read(root + 4*g)
				if e != nil {
					return nil, e
				}
				ctl, e := read(flags + 4*g)
				if e != nil {
					return nil, e
				}
				done := false
				for c := 0; c < 64; c++ {
					if ctl+c >= len(original)-4 {
						return nil, fmt.Errorf("dialogue mode range")
					}
					mode := original[ctl+c]
					if mode == 255 {
						done = true
						break
					}
					if mode > 19 {
						return nil, fmt.Errorf("unknown dialogue mode %d", mode)
					}
					slot := vec + 4*c
					if _, e = read(slot); e != nil {
						return nil, e
					}
					if old, ok := modes[slot]; ok && old != mode {
						return nil, fmt.Errorf("conflicting dialogue slot mode")
					}
					modes[slot] = mode
				}
				if !done {
					return nil, fmt.Errorf("unterminated dialogue vector")
				}
			}
		}
	}
	return modes, nil
}
func ordinaryDialogueOffset(original []byte, idx *script.WordIndex, modes map[int]byte, offset int) bool {
	if offset < 0 {
		return false
	}
	ptrs := script.FindPointers(original, dialogueBase, uint32(offset))
	if len(ptrs) == 0 || len(idx.CodeReferences(dialogueBase, uint32(offset), 8)) != 0 {
		return false
	}
	for _, p := range ptrs {
		m, ok := modes[p]
		if !ok || m > 1 {
			return false
		}
	}
	return true
}

func planBankDialogueRecord(path, original, text string, limit int, ordinary bool) (extendedDialoguePlan, bool) {
	_, known, event := lookupDialogueLayoutBank(path)
	if !known || !ordinary {
		return extendedDialoguePlan{}, false
	}
	if event {
		if p, ok := planExtendedDialogueRecord(original, text, limit); ok {
			return p, true
		}
	}
	if adjusted, ok := expandDialogueRecordTo(original, text, limit, dialogueScrollRows); ok {
		wire, widths, compact, valid := encodeNamedBodyRows(adjusted, limit)
		if valid && (!event || len(widths) > dialogueBodyRows) {
			return extendedDialoguePlan{adjusted, wire, widths, compact, false}, true
		}
	}
	if p, ok := expandNamedDialogueRecordTo(original, text, limit, dialogueScrollRows); ok && (!event || len(p.widths) > dialogueBodyRows) {
		return p, true
	}
	return extendedDialoguePlan{}, false
}

// Require the same ordinary vector for both compact and extended records.
func compactBankRecord(path, original, text string, limit int, ordinary bool) bool {
	_, known, _ := lookupDialogueLayoutBank(path)
	if !known || !ordinary || strings.Count(text, "\n") >= dialogueScrollRows {
		return false
	}
	_, _, _, ok := compactBankWire(original, text, limit)
	return ok
}

// Only enter this path if the original-width encoding already needed
// compact glyphs. Existing ordinary authored layouts stay byte-identical.
func compactBankWire(original, text string, limit int) ([]byte, []int, bool, bool) {
	if _, _, _, ok := EncodeCompactDialogue(original, text, limit); !ok {
		return nil, nil, false, false
	}
	return encodeNamedBodyRows(text, limit)
}
