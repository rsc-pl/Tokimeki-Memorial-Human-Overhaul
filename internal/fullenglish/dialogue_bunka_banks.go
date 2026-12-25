package fullenglish

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"strings"

	"tokimemo/internal/ps1"
	"tokimemo/internal/script"
)

const (
	bunkaDialogueBase    uint32 = 0x801e8000
	bunkaOverlayBase     uint32 = 0x80132000
	bunkaSaiOverlayPath         = "CDROM/EXEDIR/BUNKASAI.EXN"
	bunkaKenOverlayPath         = "CDROM/EXEDIR/BUNKAKEN.EXN"
	bunkaSaiOverlaySHA          = "381a936f10c244b21bd274eab74bda0f0388f33570947e473afbf46c31204b42"
	bunkaKenOverlaySHA          = "950de4f402232a1a36242935ad18094b1a4327d7d8fc187a8ecdb7e090313952"
	bunkaSaiRootGlobal   uint32 = 0x801604f0
	bunkaKenRootGlobal   uint32 = 0x80155e90
)

type bunkaDialogueBank struct {
	path    string
	overlay string
	lba     int64
	count   int
	initPC  uint32
}

// Authenticated festival dialogue banks loaded at 0x801E8000. Each bank's
// native vector/control root pointers come from its exact initializer in
// BUNKASAI.EXN or BUNKAKEN.EXN. Stock sector extents are preserved; ordinary
// mode 0/1 utterances may use up to three native body rows without scrolling.
var bunkaDialogueBanks = []bunkaDialogueBank{
	{"CDROM/BUNKA/AS_S6.BIN", bunkaSaiOverlayPath, 0x4991, 20, 0x8013230c},
	{"CDROM/BUNKA/AS_S6S.BIN", bunkaKenOverlayPath, 0x49a5, 2, 0x801323a8},
	{"CDROM/BUNKA/AS_S6W.BIN", bunkaKenOverlayPath, 0x49a7, 16, 0x801323dc},
	{"CDROM/BUNKA/BUN_FU.BIN", bunkaSaiOverlayPath, 0x49b7, 3, 0x80132444},
	{"CDROM/BUNKA/BUN_PC.BIN", bunkaSaiOverlayPath, 0x49ba, 5, 0x801323a8},
	{"CDROM/BUNKA/FU_S6.BIN", bunkaSaiOverlayPath, 0x49bf, 17, 0x80132000},
	{"CDROM/BUNKA/FU_S6B.BIN", bunkaSaiOverlayPath, 0x49d0, 24, 0x80132034},
	{"CDROM/BUNKA/FU_S6I.BIN", bunkaKenOverlayPath, 0x49e8, 3, 0x80132000},
	{"CDROM/BUNKA/FU_S6O.BIN", bunkaKenOverlayPath, 0x49eb, 23, 0x80132034},
	{"CDROM/BUNKA/FU_S6S.BIN", bunkaKenOverlayPath, 0x4a02, 1, 0x80132068},
	{"CDROM/BUNKA/FU_S6W.BIN", bunkaKenOverlayPath, 0x4a03, 15, 0x8013209c},
	{"CDROM/BUNKA/HI_S6.BIN", bunkaSaiOverlayPath, 0x4a12, 26, 0x80132104},
	{"CDROM/BUNKA/HI_S6B.BIN", bunkaSaiOverlayPath, 0x4a2c, 10, 0x80132138},
	{"CDROM/BUNKA/HI_S6I.BIN", bunkaKenOverlayPath, 0x4a36, 2, 0x80132138},
	{"CDROM/BUNKA/HI_S6O.BIN", bunkaKenOverlayPath, 0x4a38, 9, 0x8013216c},
	{"CDROM/BUNKA/KG_S6.BIN", bunkaSaiOverlayPath, 0x4a41, 15, 0x801322d8},
	{"CDROM/BUNKA/KG_S6S.BIN", bunkaKenOverlayPath, 0x4a50, 2, 0x80132340},
	{"CDROM/BUNKA/KG_S6W.BIN", bunkaKenOverlayPath, 0x4a52, 19, 0x80132374},
	{"CDROM/BUNKA/KO_S6.BIN", bunkaSaiOverlayPath, 0x4a65, 13, 0x80132270},
	{"CDROM/BUNKA/KO_S6S.BIN", bunkaKenOverlayPath, 0x4a72, 1, 0x80132270},
	{"CDROM/BUNKA/KO_S6W.BIN", bunkaKenOverlayPath, 0x4a73, 16, 0x801322a4},
	{"CDROM/BUNKA/KS_S61.BIN", bunkaSaiOverlayPath, 0x4a83, 20, 0x80132068},
	{"CDROM/BUNKA/KS_S62.BIN", bunkaSaiOverlayPath, 0x4a97, 18, 0x8013209c},
	{"CDROM/BUNKA/KS_S6B.BIN", bunkaSaiOverlayPath, 0x4aa9, 11, 0x801320d0},
	{"CDROM/BUNKA/KS_S6I.BIN", bunkaKenOverlayPath, 0x4ab4, 2, 0x801320d0},
	{"CDROM/BUNKA/KS_S6O.BIN", bunkaKenOverlayPath, 0x4ab6, 7, 0x80132104},
	{"CDROM/BUNKA/KT_S61.BIN", bunkaSaiOverlayPath, 0x4abd, 25, 0x8013216c},
	{"CDROM/BUNKA/KT_S62.BIN", bunkaSaiOverlayPath, 0x4ad6, 23, 0x801321a0},
	{"CDROM/BUNKA/KT_S63.BIN", bunkaSaiOverlayPath, 0x4aed, 15, 0x801321d4},
	{"CDROM/BUNKA/KT_S6B.BIN", bunkaSaiOverlayPath, 0x4afc, 12, 0x80132208},
	{"CDROM/BUNKA/KT_S6I.BIN", bunkaKenOverlayPath, 0x4b08, 2, 0x801321a0},
	{"CDROM/BUNKA/KT_S6O.BIN", bunkaKenOverlayPath, 0x4b0a, 9, 0x801321d4},
	{"CDROM/BUNKA/KY_S6.BIN", bunkaSaiOverlayPath, 0x4b13, 15, 0x801322a4},
	{"CDROM/BUNKA/KY_S6S.BIN", bunkaKenOverlayPath, 0x4b22, 1, 0x801322d8},
	{"CDROM/BUNKA/KY_S6W.BIN", bunkaKenOverlayPath, 0x4b23, 16, 0x8013230c},
	{"CDROM/BUNKA/MI_S6.BIN", bunkaSaiOverlayPath, 0x4b33, 10, 0x80132340},
	{"CDROM/BUNKA/MI_S6S.BIN", bunkaKenOverlayPath, 0x4b3d, 1, 0x80132410},
	{"CDROM/BUNKA/MI_S6W.BIN", bunkaKenOverlayPath, 0x4b3e, 9, 0x80132444},
	{"CDROM/BUNKA/NI_S6.BIN", bunkaSaiOverlayPath, 0x4b47, 10, 0x8013223c},
	{"CDROM/BUNKA/NI_S6S.BIN", bunkaKenOverlayPath, 0x4b51, 1, 0x80132208},
	{"CDROM/BUNKA/NI_S6W.BIN", bunkaKenOverlayPath, 0x4b52, 12, 0x8013223c},
	{"CDROM/BUNKA/SA_S6.BIN", bunkaSaiOverlayPath, 0x4b5e, 19, 0x80132374},
	{"CDROM/BUNKA/SA_S6S.BIN", bunkaKenOverlayPath, 0x4b71, 1, 0x80132478},
	{"CDROM/BUNKA/SA_S6W.BIN", bunkaKenOverlayPath, 0x4b72, 13, 0x801324ac},
	{"CDROM/BUNKA/TWINBEE.BIN", bunkaSaiOverlayPath, 0x4b7f, 1, 0x801323dc},
	{"CDROM/BUNKA/URANAI.BIN", bunkaSaiOverlayPath, 0x4b80, 1, 0x80132410},
}

func lookupBunkaDialogueBank(path string) (bunkaDialogueBank, bool) {
	for _, b := range bunkaDialogueBanks {
		if b.path == path {
			return b, true
		}
	}
	return bunkaDialogueBank{}, false
}

func isBunkaDialogueBank(path string) bool {
	_, ok := lookupBunkaDialogueBank(path)
	return ok
}

func bunkaInitTriplet(overlay []byte, start, g0 uint32) (uint32, uint32, uint32, error) {
	if start < bunkaOverlayBase || int(start-bunkaOverlayBase)+0x34 > len(overlay) {
		return 0, 0, 0, fmt.Errorf("festival root initializer out of bounds")
	}
	regs := [32]uint32{}
	have := [32]bool{true}
	stores := map[uint32]uint32{}
	returned := false
	for pc := start; pc < start+0x60; pc += 4 {
		if int(pc-bunkaOverlayBase)+4 > len(overlay) {
			return 0, 0, 0, fmt.Errorf("festival root initializer truncated")
		}
		w := binary.LittleEndian.Uint32(overlay[pc-bunkaOverlayBase:])
		op, rs, rt, imm := w>>26, (w>>21)&31, (w>>16)&31, w&0xffff
		switch op {
		case 15:
			regs[rt], have[rt] = imm<<16, true
		case 9:
			if !have[rs] {
				return 0, 0, 0, fmt.Errorf("festival root initializer unresolved addiu at %#x", pc)
			}
			regs[rt], have[rt] = regs[rs]+uint32(int32(int16(imm))), true
		case 13:
			if !have[rs] {
				return 0, 0, 0, fmt.Errorf("festival root initializer unresolved ori at %#x", pc)
			}
			regs[rt], have[rt] = regs[rs]|imm, true
		case 43:
			if !have[rs] || !have[rt] {
				return 0, 0, 0, fmt.Errorf("festival root initializer unresolved sw at %#x", pc)
			}
			stores[regs[rs]+uint32(int32(int16(imm)))] = regs[rt]
		default:
			if w == 0x03e00008 {
				returned = true
				continue
			}
			if w != 0 {
				return 0, 0, 0, fmt.Errorf("festival root initializer unexpected word %#x at %#x", w, pc)
			}
		}
		if returned {
			r, okR := stores[g0]
			f, okF := stores[g0+4]
			v, okV := stores[g0+8]
			if !okR || !okF || !okV {
				return 0, 0, 0, fmt.Errorf("festival root initializer missing triplet at %#x", start)
			}
			return r, f, v, nil
		}
	}
	return 0, 0, 0, fmt.Errorf("unterminated festival root initializer at %#x", start)
}

// Recover native text-vector and parallel control entries from the exact
// original festival overlay initializer. A record is eligible only when every
// pointer to it is an ordinary (mode 0/1) utterance entry without direct code
// references.
func bunkaOrdinarySlots(original, overlay []byte, b bunkaDialogueBank) (map[int]byte, error) {
	wantSHA, g0 := bunkaSaiOverlaySHA, bunkaSaiRootGlobal
	if b.overlay == bunkaKenOverlayPath {
		wantSHA, g0 = bunkaKenOverlaySHA, bunkaKenRootGlobal
	}
	if len(overlay) != 96*2048 || fmt.Sprintf("%x", sha256.Sum256(overlay)) != wantSHA {
		return nil, fmt.Errorf("unrecognized original festival overlay %s", b.overlay)
	}
	rv, fv, vv, err := bunkaInitTriplet(overlay, b.initPC, g0)
	if err != nil {
		return nil, err
	}
	sz := uint32(len(original))
	if rv < bunkaDialogueBase || fv <= rv || vv <= fv || vv-bunkaDialogueBase >= sz {
		return nil, fmt.Errorf("invalid festival roots %s", b.path)
	}
	root, flags := int(rv-bunkaDialogueBase), int(fv-bunkaDialogueBase)
	read := func(off int) (int, error) {
		if off < 0 || off%4 != 0 || off+4 > len(original)-4 {
			return 0, fmt.Errorf("festival pointer slot %#x", off)
		}
		addr := binary.LittleEndian.Uint32(original[off:])
		if addr < bunkaDialogueBase || addr-bunkaDialogueBase >= uint32(len(original)-4) {
			return 0, fmt.Errorf("festival pointer target %#x", addr)
		}
		return int(addr - bunkaDialogueBase), nil
	}
	firstControl, err := read(flags)
	if err != nil {
		return nil, err
	}
	if firstControl <= root || firstControl > flags || (firstControl-root)%4 != 0 {
		return nil, fmt.Errorf("invalid festival control root %s", b.path)
	}
	groups := (firstControl - root) / 4
	if groups <= 0 || groups > 2000 || flags+4*groups > len(original)-4 {
		return nil, fmt.Errorf("invalid festival group count %d in %s", groups, b.path)
	}
	modes := map[int]byte{}
	for g := 0; g < groups; g++ {
		vec, err := read(root + 4*g)
		if err != nil {
			return nil, err
		}
		ctl, err := read(flags + 4*g)
		if err != nil {
			return nil, err
		}
		done := false
		for c := 0; c < 128; c++ {
			if ctl+c >= len(original)-4 {
				return nil, fmt.Errorf("festival mode range in %s", b.path)
			}
			mode := original[ctl+c]
			if mode == 0xff {
				done = true
				break
			}
			if mode > 31 {
				return nil, fmt.Errorf("unknown festival mode %d in %s", mode, b.path)
			}
			slot := vec + 4*c
			if _, err = read(slot); err != nil {
				return nil, err
			}
			if old, ok := modes[slot]; ok && old != mode {
				return nil, fmt.Errorf("conflicting festival slot mode in %s", b.path)
			}
			modes[slot] = mode
		}
		if !done {
			return nil, fmt.Errorf("unterminated festival control vector in %s", b.path)
		}
	}
	return modes, nil
}

func bunkaOrdinaryOffset(original []byte, idx *script.WordIndex, modes map[int]byte, offset int) bool {
	if offset < 0 {
		return false
	}
	ptrs := script.FindPointers(original, bunkaDialogueBase, uint32(offset))
	if len(ptrs) == 0 || len(idx.CodeReferences(bunkaDialogueBase, uint32(offset), 8)) != 0 {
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

func planBunkaDialogueRecord(path, original, text string, limit int, ordinary bool) (extendedDialoguePlan, bool) {
	if !isBunkaDialogueBank(path) || !ordinary {
		return extendedDialoguePlan{}, false
	}
	if adjusted, ok := expandDialogueRecordTo(original, text, limit, dialogueBodyRows); ok {
		wire, widths, compact, valid := encodeNamedBodyRows(adjusted, limit)
		if valid && len(widths) <= dialogueBodyRows {
			return extendedDialoguePlan{adjusted, wire, widths, compact, false}, true
		}
	}
	if p, ok := expandNamedDialogueRecordTo(original, text, limit, dialogueBodyRows); ok && len(p.widths) <= dialogueBodyRows {
		return p, true
	}
	return extendedDialoguePlan{}, false
}

func compactBunkaRecord(path, original, text string, limit int, ordinary bool) bool {
	if !isBunkaDialogueBank(path) || !ordinary || strings.Count(text, "\n") >= dialogueBodyRows {
		return false
	}
	_, _, _, ok := compactBankWire(original, text, limit)
	return ok
}

// Preserve authenticated festival alignment tags when a listed bank is packed
// through the festival compact/row-growth path.
func tagBunkaAlignmentIfListed(original, repacked []byte, block script.DialogueBlock, stats script.PlanStats) (int, error) {
	for _, resource := range dialogueAlignmentResources {
		if resource.file != block.File {
			continue
		}
		if len(original) != resource.size || fullHash(original) != resource.digest || block.Base != bunkaDialogueBase {
			return 0, fmt.Errorf("dialogue alignment: festival resource identity %s", block.File)
		}
		var pointers []int
		for _, cell := range resource.cells {
			row, col := cell[0], cell[1]
			if resource.rows+4*(row+1) > resource.controls || resource.controls+4*(row+1) > len(original) {
				return 0, fmt.Errorf("dialogue alignment: festival table bounds %s", block.File)
			}
			v := int(binary.LittleEndian.Uint32(original[resource.rows+4*row:]) - bunkaDialogueBase)
			c := int(binary.LittleEndian.Uint32(original[resource.controls+4*row:]) - bunkaDialogueBase)
			if v < 0 || v > len(original)-4*(col+1) || c < 0 || c > len(original)-col-1 || original[c+col] != 0 {
				return 0, fmt.Errorf("dialogue alignment: festival cell bounds %s", block.File)
			}
			for _, control := range original[c : c+col] {
				if control == 0xff {
					return 0, fmt.Errorf("dialogue alignment: festival cell after terminator %s", block.File)
				}
			}
			pointers = append(pointers, v+4*col)
		}
		count, err := tagDialogueAlignment(repacked, block, stats, pointers)
		if err != nil {
			return 0, err
		}
		if count > 0 && ps1.TailChecksumValid(original) {
			if err = ps1.FixTailChecksum(repacked); err != nil {
				return 0, err
			}
		}
		return count, nil
	}
	return 0, nil
}
