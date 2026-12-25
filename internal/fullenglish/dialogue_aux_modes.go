package fullenglish

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"sort"
	"strings"

	"tokimemo/internal/script"
)

const auxOverlayBase uint32 = 0x80132000

var auxModeOverlaySHA = map[string]string{
	"CDROM/EXEDIR/DATE.EXN":     "35035e4e3ebdd9b3aebf8affd049554ad6745f76dc27cd697a7b646ce3438ebc",
	"CDROM/EXEDIR/DATE2.EXN":    "650795ceb419b8261e049dd9a84d4938417a78e7b1e0b4f3e48976a5000a50c8",
	"CDROM/EXEDIR/GEKO.EXN":     "f7295203dc38417b8ff3c274833c06554dd072f5a6efcc74674cdaf38f06e5ad",
	"CDROM/EXEDIR/KANGEI.EXN":   "63bd7fb18df21bb6f1be64b8bff162b2755b3037a434bca80d2a209fc1d14ca0",
	"CDROM/EXEDIR/MASTER.EXN":   "20be135688f5614cea1e4dd15f2136c7185d58f82cb433257efd66d0f40fe712",
	"CDROM/EXEDIR/OMIMAI.EXN":   "563cd44d97e7a3cdac7bae7467084a11ef221968ee7ba34bdeef123398267893",
	"CDROM/EXEDIR/RENSYU.EXN":   "15dbab58f5b52cfe07ae48b46591cf804d530f00b93c24c494111aa486c1c385",
	"CDROM/EXEDIR/SHOUGATU.EXN": "84842bc3e8540ef9853d38ca04bb453eddb60a5a9b14786896ac618b3b84bb13",
	"CDROM/EXEDIR/SHUGAKU.EXN":  "06f885c6038811fbbf2f4081d81a18b74cfec08c244e12004e4fa91a8e54cc14",
	"CDROM/EXEDIR/TAIIKU.EXN":   "84087a69106671ebcc710091bf359bd457aac5cb10bea70ac2247a35efe37c17",
	"CDROM/EXEDIR/VALEN.EXN":    "8ac1c5db86b31d1b9e22b10fa661138d35923686442abc310e47ed4c99b312b8",
}

type auxModeSpec struct {
	path     string
	overlay  string
	initPC   uint32
	base     uint32
	parallel bool
}

// Authenticated auxiliary dialogue banks whose resident 3-row box interpreter
// uses native (text_root, flags_root, var_root) vector/control tables.
// Ordinary mode 0/1 utterances may use up to three native body rows without
// scrolling.
var auxModeSpecs = []auxModeSpec{
	{"CDROM/SERIFU/GROUP_D.BIN", "CDROM/EXEDIR/DATE2.EXN", 0x80132000, 0x80197000, true},
	{"CDROM/SERIFU/SHUGAKU.BIN", "CDROM/EXEDIR/SHUGAKU.EXN", 0x80136380, 0x80197000, true},
	{"CDROM/SERIFU/GEKO.BIN", "CDROM/EXEDIR/GEKO.EXN", 0x80132000, 0x80197000, true},
	{"CDROM/SERIFU/GASSHUKU.BIN", "CDROM/EXEDIR/KANGEI.EXN", 0x80132e74, 0x80197000, true},
	{"CDROM/SERIFU/GASSH_FU.BIN", "CDROM/EXEDIR/KANGEI.EXN", 0x80132e40, 0x801b4400, false},
	{"CDROM/SERIFU/SHOGATU.BIN", "CDROM/EXEDIR/SHOUGATU.EXN", 0x80132000, 0x80197000, true},
	{"CDROM/SERIFU/G_APPEAR.BIN", "CDROM/EXEDIR/SHOUGATU.EXN", 0x80136f90, 0x80197000, true},
	{"CDROM/SERIFU/XMAS.BIN", "CDROM/EXEDIR/SHOUGATU.EXN", 0x8013c070, 0x80197000, true},
	{"CDROM/SERIFU/G_BIRTH.BIN", "CDROM/EXEDIR/SHOUGATU.EXN", 0x80135b90, 0x801b0000, true},
	{"CDROM/SERIFU/VALEN.BIN", "CDROM/EXEDIR/VALEN.EXN", 0x80132000, 0x80197000, true},
	{"CDROM/SERIFU/WHITE.BIN", "CDROM/EXEDIR/SHOUGATU.EXN", 0x8013b210, 0x80197000, true},
	{"CDROM/SERIFU/HAGEMASI.BIN", "CDROM/EXEDIR/OMIMAI.EXN", 0x801331b0, 0x80197000, true},
	{"CDROM/SERIFU/NYUBU.BIN", "CDROM/EXEDIR/KANGEI.EXN", 0x80132090, 0x80197000, true},
	{"CDROM/SERIFU/OMIMAI.BIN", "CDROM/EXEDIR/OMIMAI.EXN", 0x801320a0, 0x80197000, true},
	{"CDROM/SERIFU/G_INVITE.BIN", "CDROM/EXEDIR/GEKO.EXN", 0x80142760, 0x80197000, true},
	{"CDROM/SERIFU/SERIFU.BIN", "CDROM/EXEDIR/DATE.EXN", 0x80140f40, 0x80197000, true},
	{"CDROM/MASTER/TAI_MAS.BIN", "CDROM/EXEDIR/MASTER.EXN", 0x801336b4, 0x801e8000, false},
	{"CDROM/MASTER/SUI_CON.BIN", "CDROM/EXEDIR/MASTER.EXN", 0x801320d0, 0x801e8000, false},
	{"CDROM/MASTER/NOBEL.BIN", "CDROM/EXEDIR/MASTER.EXN", 0x8013209c, 0x801e8000, false},
	{"CDROM/MASTER/UEKI.BIN", "CDROM/EXEDIR/MASTER.EXN", 0x80132104, 0x801e8000, false},
	{"CDROM/MASTER/G_CON.BIN", "CDROM/EXEDIR/MASTER.EXN", 0x80132034, 0x801e8000, false},
	{"CDROM/MASTER/MOKUTEN.BIN", "CDROM/EXEDIR/MASTER.EXN", 0x80132068, 0x801e8000, false},
	{"CDROM/MASTER/EN_GP.BIN", "CDROM/EXEDIR/MASTER.EXN", 0x80132000, 0x801e8000, false},
	{"CDROM/MASTER/KOSIEN.BIN", "CDROM/EXEDIR/MASTER.EXN", 0x80133680, 0x801e8000, false},
	{"CDROM/SHIAI/SIAI_TX.BIN", "CDROM/EXEDIR/RENSYU.EXN", 0x80132000, 0x801e8000, false},
	{"CDROM/TAIIKU/F_DANCE.BIN", "CDROM/EXEDIR/TAIIKU.EXN", 0x80133bf0, 0x801e8000, false},
}

func lookupAuxModeSpec(path string) (auxModeSpec, bool) {
	for _, s := range auxModeSpecs {
		if s.path == path {
			return s, true
		}
	}
	return auxModeSpec{}, false
}

func isAuxRowGrowthBank(path string) bool {
	_, ok := lookupAuxModeSpec(path)
	return ok
}

type auxInitStore struct {
	addr uint32
	val  uint32
}

func auxInitTriplets(overlay []byte, start uint32, parallel bool) ([][3]uint32, error) {
	if start < auxOverlayBase || int(start-auxOverlayBase)+12 > len(overlay) {
		return nil, fmt.Errorf("auxiliary root initializer out of bounds at %#x", start)
	}
	var regs [32]uint32
	have := [32]bool{true}
	var stores []auxInitStore
	returned := false
	for pc := start; pc < start+0x2000; pc += 4 {
		if int(pc-auxOverlayBase)+4 > len(overlay) {
			return nil, fmt.Errorf("auxiliary root initializer truncated at %#x", pc)
		}
		w := binary.LittleEndian.Uint32(overlay[pc-auxOverlayBase:])
		op, rs, rt, imm := w>>26, (w>>21)&31, (w>>16)&31, w&0xffff
		switch op {
		case 15:
			regs[rt], have[rt] = imm<<16, true
		case 9:
			if !have[rs] {
				return nil, fmt.Errorf("auxiliary root initializer unresolved addiu at %#x", pc)
			}
			regs[rt], have[rt] = regs[rs]+uint32(int32(int16(imm))), true
		case 13:
			if !have[rs] {
				return nil, fmt.Errorf("auxiliary root initializer unresolved ori at %#x", pc)
			}
			regs[rt], have[rt] = regs[rs]|imm, true
		case 43:
			if !have[rs] || !have[rt] {
				return nil, fmt.Errorf("auxiliary root initializer unresolved store at %#x", pc)
			}
			stores = append(stores, auxInitStore{regs[rs] + uint32(int32(int16(imm))), regs[rt]})
		default:
			if w == 0x03e00008 {
				returned = true
				continue
			}
			if w != 0 {
				return nil, fmt.Errorf("auxiliary root initializer opcode %#x at %#x", w, pc)
			}
		}
		if returned {
			if len(stores) == 0 || len(stores)%3 != 0 {
				return nil, fmt.Errorf("auxiliary root initializer store count %d at %#x", len(stores), start)
			}
			sort.Slice(stores, func(i, j int) bool { return stores[i].addr < stores[j].addr })
			k := len(stores) / 3
			triplets := make([][3]uint32, k)
			if parallel {
				for i := 0; i < k; i++ {
					triplets[i] = [3]uint32{stores[i].val, stores[k+i].val, stores[2*k+i].val}
				}
			} else {
				for i := 0; i < k; i++ {
					triplets[i] = [3]uint32{stores[3*i].val, stores[3*i+1].val, stores[3*i+2].val}
				}
			}
			return triplets, nil
		}
	}
	return nil, fmt.Errorf("unterminated auxiliary root initializer at %#x", start)
}

// Recover native text-vector and parallel control entries from the exact
// original overlay initializer for an auxiliary dialogue bank.
func auxOrdinarySlots(original, overlay []byte, spec auxModeSpec) (map[int]byte, error) {
	wantSHA, ok := auxModeOverlaySHA[spec.overlay]
	if !ok || len(overlay) != 96*2048 || fmt.Sprintf("%x", sha256.Sum256(overlay)) != wantSHA {
		return nil, fmt.Errorf("unrecognized original auxiliary overlay %s", spec.overlay)
	}
	triplets, err := auxInitTriplets(overlay, spec.initPC, spec.parallel)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", spec.path, err)
	}
	sz := uint32(len(original))
	read := func(off int) (int, error) {
		if off < 0 || off%4 != 0 || off+4 > len(original)-4 {
			return 0, fmt.Errorf("auxiliary pointer slot %#x in %s", off, spec.path)
		}
		addr := binary.LittleEndian.Uint32(original[off:])
		if addr < spec.base || addr-spec.base >= uint32(len(original)-4) {
			return 0, fmt.Errorf("auxiliary pointer target %#x in %s", addr, spec.path)
		}
		return int(addr - spec.base), nil
	}
	modes := map[int]byte{}
	for _, t := range triplets {
		rv, fv, vv := t[0], t[1], t[2]
		if rv < spec.base || fv <= rv || vv <= fv || vv-spec.base >= sz {
			return nil, fmt.Errorf("invalid auxiliary roots %s", spec.path)
		}
		root, flags := int(rv-spec.base), int(fv-spec.base)
		firstControl, err := read(flags)
		if err != nil {
			return nil, err
		}
		if firstControl <= root || firstControl > flags || (firstControl-root)%4 != 0 {
			return nil, fmt.Errorf("invalid auxiliary control root %s", spec.path)
		}
		groups := (firstControl - root) / 4
		if groups <= 0 || groups > 2000 || flags+4*groups > len(original)-4 {
			return nil, fmt.Errorf("invalid auxiliary group count %d in %s", groups, spec.path)
		}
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
			for c := 0; c < 256; c++ {
				if ctl+c >= len(original)-4 {
					return nil, fmt.Errorf("auxiliary mode range in %s", spec.path)
				}
				mode := original[ctl+c]
				if mode == 0xff {
					done = true
					break
				}
				if mode > 31 {
					return nil, fmt.Errorf("unknown auxiliary mode %d in %s", mode, spec.path)
				}
				slot := vec + 4*c
				if _, err = read(slot); err != nil {
					return nil, err
				}
				if old, exists := modes[slot]; exists && old != mode {
					return nil, fmt.Errorf("conflicting auxiliary slot mode in %s", spec.path)
				}
				modes[slot] = mode
			}
			if !done {
				return nil, fmt.Errorf("unterminated auxiliary control vector in %s", spec.path)
			}
		}
	}
	return modes, nil
}

func auxOrdinaryOffset(original []byte, base uint32, idx *script.WordIndex, modes map[int]byte, offset int) bool {
	if offset < 0 {
		return false
	}
	ptrs := script.FindPointers(original, base, uint32(offset))
	if len(ptrs) == 0 || len(idx.CodeReferences(base, uint32(offset), 8)) != 0 {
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

func planAuxDialogueRecord(path, original, text string, limit int, ordinary bool) (extendedDialoguePlan, bool) {
	if !isAuxRowGrowthBank(path) || !ordinary {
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

func compactAuxRecord(path, original, text string, limit int, ordinary bool) bool {
	if !isAuxRowGrowthBank(path) || !ordinary || strings.Count(text, "\n") >= dialogueBodyRows {
		return false
	}
	_, _, _, ok := compactBankWire(original, text, limit)
	return ok
}
