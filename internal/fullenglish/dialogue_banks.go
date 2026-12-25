package fullenglish

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"strings"

	"tokimemo/internal/patchplan"
	"tokimemo/internal/ps1"
	"tokimemo/internal/script"
)

const dialogueBase uint32 = 0x80198000
const firstDialogueSector int64 = 298369
const lastDialogueSector int64 = 298498
const maxDialogueDonorSectors = int(lastDialogueSector - firstDialogueSector + 1)
const eventDialogueMaxSectors = 7
const dateDialogueMaxSectors = 24

// These event banks share the same four native dispatch tables and destination.
// The largest admitted extent is seven sectors; larger allocations are rejected
// even if there is enough space on disc.
type dialogueBank struct {
	path            string
	lba             int64
	count, selector int
}

func dialogueBankMaxSectors(bank dialogueBank, event bool) int {
	cap := dateDialogueMaxSectors
	if event {
		cap = eventDialogueMaxSectors
	}
	if bank.count > cap {
		return bank.count
	}
	return cap
}

var dialogueBanks = []dialogueBank{
	{"CDROM/SERIFU/EVENT_FU.BIN", 0xae25, 6, 0},
	{"CDROM/SERIFU/EVENT_KI.BIN", 0xae39, 3, 1},
	{"CDROM/SERIFU/EVENT_HI.BIN", 0xae2b, 4, 2},
	{"CDROM/SERIFU/EVENT_KA.BIN", 0xae2f, 5, 3},
	{"CDROM/SERIFU/EVENT_NI.BIN", 0xae4c, 7, 4},
	{"CDROM/SERIFU/EVENT_KO.BIN", 0xae3c, 5, 5},
	{"CDROM/SERIFU/EVENT_KY.BIN", 0xae41, 6, 6},
	{"CDROM/SERIFU/EVENT_KG.BIN", 0xae34, 5, 7},
	{"CDROM/SERIFU/EVENT_AS.BIN", 0xae21, 4, 8},
	{"CDROM/SERIFU/EVENT_MI.BIN", 0xae47, 5, 9},
	{"CDROM/SERIFU/EVENT_SA.BIN", 0xae5a, 6, 10},
	{"CDROM/SERIFU/EVENT_OT.BIN", 0xae53, 7, 11},
}

func lookupDialogueBank(path string) (dialogueBank, bool) {
	for _, b := range dialogueBanks {
		if b.path == path {
			return b, true
		}
	}
	return dialogueBank{}, false
}

// Only take over a block when the ordinary packer reports an actual storage
// capacity problem. Invalid source text, controls and display widths are
// never converted into expansion requests. Other edits to the same bank
// would require a separately defined merge rule.
func separateExpandedDialogue(source fullISOReader, batch patchplan.Batch) (patchplan.Batch, map[string][]byte, error) {
	remaining := batch
	remaining.Dialogue = make([]script.DialogueBlock, 0, len(batch.Dialogue))
	grown := map[string][]byte{}
	countByPath := map[string]int{}
	other := map[string]bool{}
	for _, b := range batch.Dialogue {
		countByPath[b.File]++
	}
	for _, b := range batch.Strings {
		other[b.File] = true
	}
	for _, b := range batch.Bytes {
		other[b.File] = true
	}
	for _, b := range batch.Images {
		other[b.File] = true
	}
	for _, block := range batch.Dialogue {
		bank, known := lookupDialogueBank(block.File)
		if !known || bank.count >= eventDialogueMaxSectors || countByPath[block.File] != 1 || other[block.File] || block.Base != dialogueBase {
			remaining.Dialogue = append(remaining.Dialogue, block)
			continue
		}
		entry, exists := source.iso.Entries[bank.path]
		if !exists || entry.IsDir || entry.LBA != bank.lba || entry.Size != int64(bank.count*ps1.DataSize) {
			return batch, nil, fmt.Errorf("dialogue extent mismatch: %s", bank.path)
		}
		original, err := source.ReadFile(bank.path)
		if err != nil {
			return batch, nil, err
		}
		probe := bytes.Clone(original)
		stats, err := script.ApplyDialogue(original, probe, block, nil)
		if err == nil {
			remaining.Dialogue = append(remaining.Dialogue, block)
			continue
		}
		if stats.Failure == nil || (stats.Failure.Reason != "total_capacity" && stats.Failure.Reason != "fragmented_or_strategy") {
			return batch, nil, err
		}
		var last error
		for sectors := bank.count + 1; sectors <= eventDialogueMaxSectors; sectors++ {
			data, e := expandedDialogueInput(original, sectors)
			if e != nil {
				return batch, nil, e
			}
			if _, e = applyExpandedDialogue(original, data, block, nil); e == nil {
				grown[bank.path] = data
				break
			}
			last = e
		}
		if _, ok := grown[bank.path]; !ok {
			return batch, nil, fmt.Errorf("%s: expanded dialogue storage exhausted: %w", bank.path, last)
		}
	}
	return remaining, grown, nil
}

type dialogueAllocation struct {
	bank  dialogueBank
	event bool
	aux   *auxDialogueBank
	lba   int64
	count int
}

// Deterministic disjoint allocation in the authenticated blank tail of the
// data track. The preceding 19 sectors remain reserved, and the terminal
// sector is excluded.
func dialogueAllocations(iso *ps1.ISO, physical map[string][]byte) ([]dialogueAllocation, error) {
	if iso == nil {
		return nil, fmt.Errorf("missing ISO")
	}
	var allocations []dialogueAllocation
	next := firstDialogueSector
	checkOverlap := func(count int) error {
		for _, e := range iso.Entries {
			if ps1.IsExternalTrackAudio(e) {
				continue
			}
			end := e.LBA + (e.Size+ps1.DataSize-1)/ps1.DataSize
			if next < end && e.LBA < next+int64(count) {
				return fmt.Errorf("dialogue allocation overlaps %s", e.Path)
			}
		}
		return nil
	}
	assign := func(list []dialogueBank, event bool) error {
		for _, bank := range list {
			data, exists := physical[bank.path]
			if !exists || len(data) == bank.count*ps1.DataSize {
				continue
			}
			ent, ok := iso.Entries[bank.path]
			count := len(data) / ps1.DataSize
			maxCap := dialogueBankMaxSectors(bank, event)
			if !ok || ent.IsDir || ent.LBA != bank.lba || ent.Size != int64(bank.count*ps1.DataSize) ||
				len(data)%ps1.DataSize != 0 || count <= bank.count || count > maxCap || !ps1.TailChecksumValid(data) ||
				next+int64(count)-1 > lastDialogueSector || iso.Sectors != 298500 {
				return fmt.Errorf("invalid larger dialogue extent: %s", bank.path)
			}
			if err := checkOverlap(count); err != nil {
				return err
			}
			allocations = append(allocations, dialogueAllocation{bank: bank, event: event, lba: next, count: count})
			next += int64(count)
		}
		return nil
	}
	if err := assign(dialogueBanks, true); err != nil {
		return nil, err
	}
	if err := assign(dateDialogueBanks, false); err != nil {
		return nil, err
	}
	for i := range auxDialogueBanks {
		aux := &auxDialogueBanks[i]
		if aux.maxSectors <= aux.count {
			continue
		}
		data, exists := physical[aux.path]
		if !exists || len(data) == aux.count*ps1.DataSize {
			continue
		}
		ent, ok := iso.Entries[aux.path]
		count := len(data) / ps1.DataSize
		if !ok || ent.IsDir || ent.LBA != aux.lba || ent.Size != int64(aux.count*ps1.DataSize) ||
			len(data)%ps1.DataSize != 0 || count <= aux.count || count > aux.maxSectors || !ps1.TailChecksumValid(data) ||
			next+int64(count)-1 > lastDialogueSector || iso.Sectors != 298500 {
			return nil, fmt.Errorf("invalid larger auxiliary dialogue extent: %s", aux.path)
		}
		if err := checkOverlap(count); err != nil {
			return nil, err
		}
		allocations = append(allocations, dialogueAllocation{
			bank:  dialogueBank{path: aux.path, lba: aux.lba, count: aux.count, selector: -1},
			aux:   aux,
			lba:   next,
			count: count,
		})
		next += int64(count)
	}
	for path, data := range physical {
		entry, ok := iso.Entries[path]
		if !ok || entry.IsDir {
			return nil, fmt.Errorf("unrecognized resource %s", path)
		}
		if int64(len(data)) != entry.Size {
			found := false
			for _, a := range allocations {
				if a.bank.path == path {
					found = true
					break
				}
			}
			if !found {
				return nil, fmt.Errorf("unexpected changed extent: %s", path)
			}
		}
	}
	return allocations, nil
}

type dialogueDispatch struct {
	name        string
	site, table uint32
}

var dialogueDispatches = []dialogueDispatch{
	{"DATE", 0x8014c920, 0x8015b400}, {"GEKO", 0x801390a0, 0x80144948},
	{"SHOUGATU", 0x8013d4d8, 0x80143904}, {"SHUGAKU", 0x80137824, 0x8013ade0},
}

const dialogueOverlayBase uint32 = 0x80132000

func dialogueWord(b []byte, a uint32) uint32 {
	return binary.LittleEndian.Uint32(b[a-dialogueOverlayBase:])
}
func dialoguePut(b []byte, a, w uint32) { binary.LittleEndian.PutUint32(b[a-dialogueOverlayBase:], w) }

// All 14 indexed cases and the out-of-range path must retain their exact
// signatures. Only selected cases preserve the new high LBA half. Every
// unchanged case overwrites it before the native call.
func rewriteDialogueDispatch(input []byte, r dialogueDispatch, alloc []dialogueAllocation) ([]byte, error) {
	if len(input) != 96*2048 || !ps1.TailChecksumValid(input) {
		return nil, fmt.Errorf("invalid dispatch image %s", r.name)
	}
	start := r.site - 0x124
	first := r.site - 0xf0
	want := []uint32{0x3c0e800e, 0x91ce71df, 0x27bdffd8, 0x2dc1000e, 0x1020005c, 0xafbf0014, 0x000e7080, 0x3c010000 | ((r.table + 0x8000) >> 16), 0x002e0821, 0x8c2e0000 | (r.table & 0xffff), 0, 0x01c00008, 0}
	for i, w := range want {
		if dialogueWord(input, start+uint32(i*4)) != w {
			return nil, fmt.Errorf("%s dispatch signature %d", r.name, i)
		}
	}
	for i := 0; i < 14; i++ {
		k := i
		if k > 11 {
			k = 11
		}
		a := first + uint32(k*28)
		b := dialogueBanks[k]
		if dialogueWord(input, r.table+uint32(i*4)) != a {
			return nil, fmt.Errorf("%s dispatch table %d", r.name, i)
		}
		words := []uint32{0x3c058019, 0x34a58000, 0x24040000 | uint32(b.count), 0x0c0118c6, 0x34060000 | uint32(b.lba), 0x10000000 | ((r.site + 0x68 - (a + 24)) / 4), 0}
		for j, w := range words {
			if dialogueWord(input, a+uint32(j*4)) != w {
				return nil, fmt.Errorf("%s dispatch case %d word %d", r.name, i, j)
			}
		}
	}
	if dialogueWord(input, r.site+0x60) != 0x0c011940 || dialogueWord(input, r.site+0x64) != 0 {
		return nil, fmt.Errorf("%s default dispatch", r.name)
	}
	selected := map[int]dialogueAllocation{}
	for _, a := range alloc {
		if !a.event || a.bank.selector < 0 || a.bank.selector > 11 || a.lba>>16 != 4 || a.count <= a.bank.count || a.count > eventDialogueMaxSectors {
			return nil, fmt.Errorf("invalid dispatch allocation")
		}
		if _, ok := selected[a.bank.selector]; ok {
			return nil, fmt.Errorf("duplicate dispatch selector")
		}
		selected[a.bank.selector] = a
	}
	// No direct branch may bypass the common high-half initialization and enter
	// a changed instruction. The dispatch table is the authorized entry point.
	target := func(a uint32) bool {
		if a == first-4 {
			return true
		}
		for i := range selected {
			v := first + uint32(i*28)
			if a >= v && a <= v+16 {
				return true
			}
		}
		return false
	}
	hits := map[int]int{}
	for off := 0; off+4 <= len(input)-4; off += 4 {
		pc := dialogueOverlayBase + uint32(off)
		w := binary.LittleEndian.Uint32(input[off:])
		op := w >> 26
		if target(w) {
			matched := false
			for i := range selected {
				v := first + uint32(i*28)
				if pc == r.table+uint32(i*4) && w == v {
					hits[i]++
					matched = true
				}
			}
			if !matched {
				return nil, fmt.Errorf("%s unexpected dispatch pointer at %#x", r.name, pc)
			}
		}
		var to uint32
		switch op {
		case 2, 3:
			to = (pc+4)&0xf0000000 | (w&0x3ffffff)<<2
		case 4, 5, 6, 7:
			to = pc + 4 + uint32(int32(int16(w))*4)
		case 1:
			rt := w >> 16 & 31
			if rt == 0 || rt == 1 || rt == 16 || rt == 17 {
				to = pc + 4 + uint32(int32(int16(w))*4)
			}
		}
		if target(to) {
			return nil, fmt.Errorf("%s unexpected dispatch branch at %#x", r.name, pc)
		}
	}
	for i := range selected {
		if hits[i] != 1 {
			return nil, fmt.Errorf("%s dispatch pointer count %d", r.name, i)
		}
	}
	out := bytes.Clone(input)
	dialoguePut(out, first-4, 0x3c060004)
	for i, a := range selected {
		at := first + uint32(i*28)
		dialoguePut(out, at+8, 0x24040000|uint32(a.count))
		dialoguePut(out, at+16, 0x34c60000|(uint32(a.lba)&0xffff))
	}
	if err := ps1.FixTailChecksum(out); err != nil {
		return nil, err
	}
	return out, nil
}

const (
	dateDispatchEntry    uint32 = 0x8013e7b0
	dateDispatchTable    uint32 = 0x8015afe4
	dateDispatchFirst    uint32 = 0x8013e7e4
	dateDispatchEpilogue uint32 = 0x8013e968
)

// All 11 regular date bank cases retain their exact native signatures. Each
// selected case loads the high LBA half in the delay slot of its straight-line
// root initializer after verifying that initializer never writes register a2.
// Unchanged cases remain byte-identical.
func rewriteDateDialogueDispatch(input []byte, alloc []dialogueAllocation) ([]byte, error) {
	if len(input) != 96*2048 || !ps1.TailChecksumValid(input) {
		return nil, fmt.Errorf("invalid date dispatch image")
	}
	wantPrologue := []uint32{
		0x3c0e800e, 0x91ce69dd, 0x27bdffd8, 0x2dc1000a,
		0x10200062, 0xafbf0014, 0x000e7080, 0x3c018016,
		0x002e0821, 0x8c2eafe4, 0x00000000, 0x01c00008, 0x00000000,
	}
	for i, w := range wantPrologue {
		if dialogueWord(input, dateDispatchEntry+uint32(i*4)) != w {
			return nil, fmt.Errorf("date dispatch signature %d", i)
		}
	}
	for i := 0; i < len(dateDialogueBanks); i++ {
		casePC := dateDispatchFirst + uint32(i*36)
		b := dateDialogueBanks[i]
		if i < 10 && dialogueWord(input, dateDispatchTable+uint32(i*4)) != casePC {
			return nil, fmt.Errorf("date dispatch table %d", i)
		}
		words := []uint32{
			0x0c000000 | ((dateRootInitializers[i] & 0x0fffffff) >> 2),
			0x00000000,
			0x3c058019,
			0x34a58000,
			0x24040000 | uint32(b.count),
			0x0c0118c6,
			0x34060000 | uint32(b.lba),
		}
		if i < 10 {
			words = append(words, 0x10000000|((dateDispatchEpilogue-(casePC+32))/4), 0x00000000)
		}
		for j, w := range words {
			if dialogueWord(input, casePC+uint32(j*4)) != w {
				return nil, fmt.Errorf("date dispatch case %d word %d", i, j)
			}
		}
	}
	wantEpilogue := []uint32{0x0c010a13, 0x00000000, 0x8fbf0014, 0x27bd0028, 0x03e00008, 0x00000000}
	for i, w := range wantEpilogue {
		if dialogueWord(input, dateDispatchEpilogue+uint32(i*4)) != w {
			return nil, fmt.Errorf("date dispatch epilogue %d", i)
		}
	}
	selected := map[int]dialogueAllocation{}
	for _, a := range alloc {
		if a.event || a.bank.selector < 0 || a.bank.selector >= len(dateDialogueBanks) || a.lba>>16 != 4 || a.count <= a.bank.count || a.count > dateDialogueMaxSectors {
			return nil, fmt.Errorf("invalid date dispatch allocation")
		}
		if _, ok := selected[a.bank.selector]; ok {
			return nil, fmt.Errorf("duplicate date dispatch selector")
		}
		stores, written, err := dialogueRootStoresChecked(input, dateRootInitializers[a.bank.selector], 0x8015bdc0, 27)
		if err != nil || (len(stores) != 81 && len(stores) != 78) || (written&(1<<6)) != 0 {
			return nil, fmt.Errorf("date root initializer a2 preservation %d", a.bank.selector)
		}
		selected[a.bank.selector] = a
	}
	target := func(a uint32) bool {
		for i := range selected {
			v := dateDispatchFirst + uint32(i*36)
			if a >= v && a <= v+24 {
				return true
			}
		}
		return false
	}
	hits := map[int]int{}
	for off := 0; off+4 <= len(input)-4; off += 4 {
		pc := dialogueOverlayBase + uint32(off)
		w := binary.LittleEndian.Uint32(input[off:])
		op := w >> 26
		if target(w) {
			matched := false
			for i := range selected {
				v := dateDispatchFirst + uint32(i*36)
				if i < 10 && pc == dateDispatchTable+uint32(i*4) && w == v {
					hits[i]++
					matched = true
				}
			}
			if !matched {
				return nil, fmt.Errorf("date unexpected dispatch pointer at %#x", pc)
			}
		}
		var to uint32
		switch op {
		case 2, 3:
			to = (pc+4)&0xf0000000 | (w&0x3ffffff)<<2
		case 4, 5, 6, 7:
			to = pc + 4 + uint32(int32(int16(w))*4)
		case 1:
			rt := w >> 16 & 31
			if rt == 0 || rt == 1 || rt == 16 || rt == 17 {
				to = pc + 4 + uint32(int32(int16(w))*4)
			}
		}
		if target(to) {
			if _, ok := selected[10]; ok && pc == dateDispatchEntry+16 && to == dateDispatchFirst+uint32(10*36) {
				hits[10]++
				continue
			}
			return nil, fmt.Errorf("date unexpected dispatch branch at %#x", pc)
		}
	}
	for i := range selected {
		if hits[i] != 1 {
			return nil, fmt.Errorf("date dispatch entry count %d", i)
		}
	}
	out := bytes.Clone(input)
	for i, a := range selected {
		at := dateDispatchFirst + uint32(i*36)
		dialoguePut(out, at+4, 0x3c060004)
		dialoguePut(out, at+16, 0x24040000|uint32(a.count))
		dialoguePut(out, at+24, 0x34c60000|(uint32(a.lba)&0xffff))
	}
	if err := ps1.FixTailChecksum(out); err != nil {
		return nil, err
	}
	return out, nil
}

// Verify the direct immediate references for every allocated bank against
// the complete resident/overlay source, not merely the changed overlays.
func verifyDialogueReaders(source fullISOReader, alloc []dialogueAllocation) error {
	expected := map[uint32]map[string]bool{}
	for _, a := range alloc {
		lit := uint32(a.bank.lba)
		if expected[lit] == nil {
			expected[lit] = map[string]bool{}
		}
		if a.aux != nil {
			for _, site := range a.aux.sites {
				off := auxSiteLBAOffset(site)
				expected[lit][fmt.Sprintf("%s:%x", a.aux.overlay, off)] = true
			}
		} else if a.event {
			for _, r := range dialogueDispatches {
				off := r.site - 0xf0 + uint32(a.bank.selector*28) + 16 - dialogueOverlayBase
				expected[lit][fmt.Sprintf("CDROM/EXEDIR/%s.EXN:%x", r.name, off)] = true
			}
		} else {
			off := dateDispatchFirst + uint32(a.bank.selector*36) + 24 - dialogueOverlayBase
			expected[lit][fmt.Sprintf("CDROM/EXEDIR/DATE.EXN:%x", off)] = true
		}
	}
	for path, e := range source.iso.Entries {
		if e.IsDir || (path != "SLPM_86.053" && !(strings.HasPrefix(path, "CDROM/EXEDIR/") && strings.HasSuffix(path, ".EXN"))) {
			continue
		}
		data, err := source.ReadFile(path)
		if err != nil {
			return err
		}
		for off := 0; off+4 <= len(data); off += 4 {
			w := binary.LittleEndian.Uint32(data[off:])
			if w>>16 != 0x3406 && w>>16 != 0x2406 {
				continue
			}
			if set, ok := expected[w&0xffff]; ok {
				k := fmt.Sprintf("%s:%x", path, off)
				if !set[k] {
					return fmt.Errorf("unrecognized dialogue reader %s", k)
				}
				delete(set, k)
			}
		}
	}
	for _, set := range expected {
		if len(set) != 0 {
			return fmt.Errorf("missing dialogue reader")
		}
	}
	return nil
}

func installExpandedDialogue(source fullISOReader, physical, grown map[string][]byte) error {
	if len(grown) == 0 {
		return nil
	}
	combined := make(map[string][]byte, len(physical)+len(grown))
	for p, b := range physical {
		combined[p] = b
	}
	for p, b := range grown {
		if _, ok := combined[p]; ok {
			return fmt.Errorf("duplicate dialogue composition: %s", p)
		}
		combined[p] = b
	}
	alloc, err := dialogueAllocations(source.iso, combined)
	if err != nil {
		return err
	}
	if len(alloc) != len(grown) {
		return fmt.Errorf("missing dialogue allocation")
	}
	if err = verifyDialogueReaders(source, alloc); err != nil {
		return err
	}
	var eventAlloc, dateAlloc, auxAlloc []dialogueAllocation
	for _, a := range alloc {
		if a.aux != nil {
			auxAlloc = append(auxAlloc, a)
		} else if a.event {
			eventAlloc = append(eventAlloc, a)
		} else {
			dateAlloc = append(dateAlloc, a)
		}
	}
	if len(eventAlloc) > 0 {
		for _, r := range dialogueDispatches {
			p := "CDROM/EXEDIR/" + r.name + ".EXN"
			b, ok := combined[p]
			if !ok {
				return fmt.Errorf("missing dialogue overlay %s", p)
			}
			v, e := rewriteDialogueDispatch(b, r, eventAlloc)
			if e != nil {
				return e
			}
			combined[p] = v
		}
	}
	if len(dateAlloc) > 0 {
		const p = "CDROM/EXEDIR/DATE.EXN"
		b, ok := combined[p]
		if !ok {
			return fmt.Errorf("missing dialogue overlay %s", p)
		}
		v, e := rewriteDateDialogueDispatch(b, dateAlloc)
		if e != nil {
			return e
		}
		combined[p] = v
	}
	for _, a := range auxAlloc {
		p := a.aux.overlay
		b, ok := combined[p]
		if !ok {
			return fmt.Errorf("missing auxiliary dialogue overlay %s", p)
		}
		v, e := rewriteAuxDialogueLoader(b, a)
		if e != nil {
			return e
		}
		combined[p] = v
	}
	// Plan and reopen all relocated files against the actual ISO before exposing
	// the new map to the rest of the build.
	if _, err = PlanDialogueRelocations(source.iso, combined); err != nil {
		return err
	}
	for p, b := range combined {
		physical[p] = b
	}
	return nil
}
