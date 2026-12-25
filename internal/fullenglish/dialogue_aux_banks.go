package fullenglish

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"strings"

	"tokimemo/internal/ps1"
	"tokimemo/internal/script"
)

type auxDialogueSite struct {
	fnStart, fnEnd uint32
	loadPC         uint32
	rootInit       uint32
}

type auxDialogueBank struct {
	path       string
	overlay    string
	lba        int64
	count      int
	maxSectors int
	base       uint32
	sites      []auxDialogueSite
}

// Authenticated auxiliary dialogue banks loaded at fixed RAM addresses.
// Banks with maxSectors > count support bounded whole-sector relocation via
// verified single-overlay loaders; banks with maxSectors == count use in-bank
// marker-free literal storage recovery only.
var auxDialogueBanks = []auxDialogueBank{
	{
		path: "CDROM/SERIFU/EPILOG.BIN", overlay: "CDROM/EXEDIR/ENDING.EXN",
		lba: 0xae18, count: 9, maxSectors: 14, base: 0x80180000,
		sites: []auxDialogueSite{{0x80139d24, 0x80139d50, 0x80139d24, 0}},
	},
	{
		path: "CDROM/SERIFU/VALEN.BIN", overlay: "CDROM/EXEDIR/VALEN.EXN",
		lba: 0xafac, count: 7, maxSectors: 12, base: 0x80197000,
		sites: []auxDialogueSite{{0x8013253c, 0x80132570, 0x80132544, 0x80132000}},
	},
	{
		path: "CDROM/SERIFU/NYUBU.BIN", overlay: "CDROM/EXEDIR/KANGEI.EXN",
		lba: 0xaf3c, count: 3, maxSectors: 8, base: 0x80197000,
		sites: []auxDialogueSite{{0x801324d8, 0x8013250c, 0x801324e0, 0x80132090}},
	},
	{
		path: "CDROM/SERIFU/HAGEMASI.BIN", overlay: "CDROM/EXEDIR/OMIMAI.EXN",
		lba: 0xaf33, count: 6, maxSectors: 11, base: 0x80197000,
		sites: []auxDialogueSite{{0x801336f4, 0x80133728, 0x801336fc, 0x801331b0}},
	},
	{
		path: "CDROM/SERIFU/OMIMAI.BIN", overlay: "CDROM/EXEDIR/OMIMAI.EXN",
		lba: 0xaf3f, count: 4, maxSectors: 9, base: 0x80197000,
		sites: []auxDialogueSite{{0x801325ec, 0x80132624, 0x801325f4, 0x801320a0}},
	},
	{
		path: "CDROM/SERIFU/XMAS.BIN", overlay: "CDROM/EXEDIR/SHOUGATU.EXN",
		lba: 0xafbc, count: 14, maxSectors: 18, base: 0x80197000,
		sites: []auxDialogueSite{{0x8013d7bc, 0x8013d7f0, 0x8013d7c4, 0x8013c070}},
	},
	{
		path: "CDROM/SERIFU/WHITE.BIN", overlay: "CDROM/EXEDIR/SHOUGATU.EXN",
		lba: 0xafb3, count: 9, maxSectors: 14, base: 0x80197000,
		sites: []auxDialogueSite{{0x8013b71c, 0x8013b750, 0x8013b724, 0x8013b210}},
	},
	{
		path: "CDROM/SERIFU/G_APPEAR.BIN", overlay: "CDROM/EXEDIR/SHOUGATU.EXN",
		lba: 0xaefd, count: 16, maxSectors: 18, base: 0x80197000,
		sites: []auxDialogueSite{
			{0x80137a04, 0x80137a58, 0x80137a0c, 0x80136f90},
			{0x80137a5c, 0x80137a84, 0x80137a64, 0x80136f90},
		},
	},
	{path: "CDROM/SERIFU/SERIFU.BIN", lba: 0xaf46, count: 2, maxSectors: 2, base: 0x80197000},
	{path: "CDROM/SERIFU/GEKO.BIN", lba: 0xaec8, count: 36, maxSectors: 36, base: 0x80197000},
	{path: "CDROM/SERIFU/SHOGATU.BIN", lba: 0xaf48, count: 52, maxSectors: 52, base: 0x80197000},
	{path: "CDROM/SERIFU/SHUGAKU.BIN", lba: 0xaf7c, count: 45, maxSectors: 45, base: 0x80197000},
	{path: "CDROM/SERIFU/GASSHUKU.BIN", lba: 0xae60, count: 59, maxSectors: 59, base: 0x80197000},
	{path: "CDROM/SERIFU/GASSH_FU.BIN", lba: 0xae9b, count: 45, maxSectors: 45, base: 0x801b4400},
	{path: "CDROM/SERIFU/G_INVITE.BIN", lba: 0xaf23, count: 16, maxSectors: 16, base: 0x80197000},
	{path: "CDROM/SERIFU/G_BIRTH.BIN", lba: 0xaf0d, count: 22, maxSectors: 22, base: 0x801b0000},
	{path: "CDROM/SERIFU/GROUP_D.BIN", lba: 0xaeec, count: 17, maxSectors: 17, base: 0x80197000},
	{path: "CDROM/MASTER/TAI_MAS.BIN", lba: 0xa9c5, count: 11, maxSectors: 11, base: 0x801e8000},
	{path: "CDROM/MASTER/SUI_CON.BIN", lba: 0xa9c2, count: 3, maxSectors: 3, base: 0x801e8000},
	{path: "CDROM/MASTER/NOBEL.BIN", lba: 0xa9bf, count: 3, maxSectors: 3, base: 0x801e8000},
	{path: "CDROM/MASTER/UEKI.BIN", lba: 0xa9de, count: 3, maxSectors: 3, base: 0x801e8000},
	{path: "CDROM/MASTER/G_CON.BIN", lba: 0xa9b7, count: 3, maxSectors: 3, base: 0x801e8000},
	{path: "CDROM/MASTER/MOKUTEN.BIN", lba: 0xa9bc, count: 3, maxSectors: 3, base: 0x801e8000},
	{path: "CDROM/MASTER/EN_GP.BIN", lba: 0xa9b4, count: 3, maxSectors: 3, base: 0x801e8000},
	{path: "CDROM/MASTER/KOSIEN.BIN", lba: 0xa9ba, count: 2, maxSectors: 2, base: 0x801e8000},
	{path: "CDROM/SHIAI/SIAI_TX.BIN", lba: 0xb037, count: 7, maxSectors: 7, base: 0x801e8000},
	{path: "CDROM/TAIIKU/F_DANCE.BIN", lba: 0xb6dc, count: 2, maxSectors: 2, base: 0x801e8000},
}

func lookupAuxDialogueBank(path string) (*auxDialogueBank, bool) {
	for i := range auxDialogueBanks {
		if auxDialogueBanks[i].path == path {
			return &auxDialogueBanks[i], true
		}
	}
	return nil, false
}

func auxSiteLBAOffset(site auxDialogueSite) uint32 {
	if site.rootInit == 0 {
		return site.loadPC + 20 - dialogueOverlayBase
	}
	return site.loadPC + 16 - dialogueOverlayBase
}

func auxRecoverableOffsets(original []byte, idx *script.WordIndex, block script.DialogueBlock) map[int]bool {
	eligible := map[int]bool{}
	for _, l := range block.Lines {
		if l.Text == "" || strings.ContainsAny(l.Original+l.Text, "{}") ||
			!isPrintableLiteralRows(l.Text) || script.Structure(l.Original) != script.Structure(l.Text) ||
			strings.Count(l.Text, "\n") >= dialogueScrollRows {
			continue
		}
		ptrs := script.FindPointers(original, block.Base, uint32(l.Offset))
		if len(ptrs) == 0 || len(idx.CodeReferences(block.Base, uint32(l.Offset), 8)) != 0 {
			continue
		}
		eligible[l.Offset] = true
	}
	return eligible
}

// Verify a straight-line pointer-table initializer performs only immediate
// constructions and stores before returning, and never modifies register a2.
func verifyAuxRootPreservesA2(overlay []byte, start uint32) error {
	returned := false
	for pc := start; pc < start+0x2000; pc += 4 {
		if pc < dialogueOverlayBase || int(pc-dialogueOverlayBase)+4 > len(overlay) {
			return fmt.Errorf("aux root initializer out of bounds")
		}
		w := dialogueWord(overlay, pc)
		op := w >> 26
		rt := (w >> 16) & 31
		if returned {
			if op != 43 && w != 0 {
				return fmt.Errorf("aux root initializer return delay")
			}
			return nil
		}
		switch op {
		case 15, 13, 9:
			if rt == 6 {
				return fmt.Errorf("aux root initializer modifies a2")
			}
		case 43:
		default:
			if w == 0x03e00008 {
				returned = true
			} else if w != 0 {
				return fmt.Errorf("aux root initializer opcode %#x", w)
			}
		}
	}
	return fmt.Errorf("unterminated aux root initializer")
}

// Check that no branch, jump, or aligned pointer enters the interior of any
// modified loader function.
func verifyNoInteriorRefs(overlay []byte, lo, hi uint32) error {
	for off := 0; off+4 <= len(overlay)-4; off += 4 {
		pc := dialogueOverlayBase + uint32(off)
		w := binary.LittleEndian.Uint32(overlay[off:])
		if w > lo && w <= hi {
			return fmt.Errorf("unexpected interior pointer at %#x -> %#x", pc, w)
		}
		op := w >> 26
		var to uint32
		switch op {
		case 2, 3:
			to = (pc+4)&0xf0000000 | (w&0x3ffffff)<<2
		case 4, 5, 6, 7:
			to = pc + 4 + uint32(int32(int16(w))*4)
		case 1:
			rt := (w >> 16) & 31
			if rt == 0 || rt == 1 || rt == 16 || rt == 17 {
				to = pc + 4 + uint32(int32(int16(w))*4)
			}
		}
		if to > lo && to <= hi {
			return fmt.Errorf("unexpected interior branch at %#x -> %#x", pc, to)
		}
	}
	return nil
}

// Rewrite a verified single-overlay auxiliary bank loader to address a
// relocated extent in the high blank data-track region (LBA high half 4).
func rewriteAuxDialogueLoader(input []byte, a dialogueAllocation) ([]byte, error) {
	aux := a.aux
	if aux == nil || aux.overlay == "" || len(aux.sites) == 0 ||
		a.lba>>16 != 4 || a.count <= aux.count || a.count > aux.maxSectors {
		return nil, fmt.Errorf("invalid auxiliary dialogue allocation")
	}
	if len(input) != 96*2048 || !ps1.TailChecksumValid(input) {
		return nil, fmt.Errorf("invalid auxiliary overlay %s", aux.overlay)
	}
	out := bytes.Clone(input)
	for _, site := range aux.sites {
		if err := verifyNoInteriorRefs(input, site.fnStart, site.fnEnd); err != nil {
			return nil, fmt.Errorf("%s: %w", aux.path, err)
		}
		if site.rootInit == 0 {
			want := []uint32{
				0x27bdffd8,
				0xafbf0014,
				0x24040000 | uint32(aux.count),
				0x3c050000 | (aux.base >> 16),
				0x0c0118c6,
				0x34060000 | uint32(aux.lba),
				0x0c010a13,
				0x00000000,
				0x8fbf0014,
				0x27bd0028,
				0x03e00008,
				0x00000000,
			}
			for i, w := range want {
				if dialogueWord(input, site.loadPC+uint32(i*4)) != w {
					return nil, fmt.Errorf("%s leaf loader preimage word %d", aux.path, i)
				}
			}
			// Tail-jump to the resident leaf completion routine (0x8004284c) after
			// restoring ra; addiu sp, sp, 40 fills the jump delay slot and satisfies
			// the R3000A load delay for ra before the callee's jr ra.
			repl := []uint32{
				0x27bdffd8,
				0xafbf0014,
				0x24040000 | uint32(a.count),
				0x3c050000 | (aux.base >> 16),
				0x3c060004,
				0x0c0118c6,
				0x34c60000 | (uint32(a.lba) & 0xffff),
				0x8fbf0014,
				0x08010a13,
				0x27bd0028,
				0x00000000,
				0x00000000,
			}
			for i, w := range repl {
				dialoguePut(out, site.loadPC+uint32(i*4), w)
			}
			continue
		}
		if err := verifyAuxRootPreservesA2(input, site.rootInit); err != nil {
			return nil, fmt.Errorf("%s: %w", aux.path, err)
		}
		jalRoot := 0x0c000000 | ((site.rootInit & 0x0fffffff) >> 2)
		want := []uint32{
			0x3c050000 | (aux.base >> 16),
			0x34a50000 | (aux.base & 0xffff),
			0x24040000 | uint32(aux.count),
			0x0c0118c6,
			0x34060000 | uint32(aux.lba),
			jalRoot,
			0x00000000,
		}
		for i, w := range want {
			if dialogueWord(input, site.loadPC+uint32(i*4)) != w {
				return nil, fmt.Errorf("%s loader preimage word %d", aux.path, i)
			}
		}
		// Run the straight-line root initializer first and load the high LBA
		// half in its call delay slot; register a2 is verified preserved.
		repl := []uint32{
			jalRoot,
			0x3c060004,
			0x3c050000 | (aux.base >> 16),
			0x34a50000 | (aux.base & 0xffff),
			0x24040000 | uint32(a.count),
			0x0c0118c6,
			0x34c60000 | (uint32(a.lba) & 0xffff),
		}
		for i, w := range repl {
			dialoguePut(out, site.loadPC+uint32(i*4), w)
		}
	}
	if err := ps1.FixTailChecksum(out); err != nil {
		return nil, err
	}
	return out, nil
}
