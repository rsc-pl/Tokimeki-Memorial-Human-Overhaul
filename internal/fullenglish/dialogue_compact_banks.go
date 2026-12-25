package fullenglish

import (
	"bytes"
	"fmt"
	"sort"
	"tokimemo/internal/patchplan"
	"tokimemo/internal/ps1"
	"tokimemo/internal/script"
)

type dialogueBankCandidate struct {
	data      []byte
	sectors   int
	recovered bool
	recovery  dialogueStorageRecovery
	layouts   []DialogueLayout
}

type pendingDialogueBank struct {
	order         int
	file          string
	event         bool
	stockSectors  int
	n, extras     int
	named         int
	scrolled      int
	mode2Wrapped  int
	mode2Extra    int
	stockRec      *dialogueBankCandidate
	grownClean    *dialogueBankCandidate
	grownRec      *dialogueBankCandidate
	chosen        *dialogueBankCandidate
}

// Validate the full authenticated bank before publishing any layout changes.
// Stock packing and lossless recovery precede authorized extent growth and
// compact storage recovery, respecting the shared donor sector budget.
func prepareCompactDialogue(source fullISOReader, batch patchplan.Batch, extendedCount ...*int) (patchplan.Batch, map[string][]byte, map[string][]byte, int, error) {
	return prepareReportedDialogue(source, batch, nil, extendedCount...)
}

func prepareReportedDialogue(source fullISOReader, batch patchplan.Batch, layouts *[]DialogueLayout, extendedCount ...*int) (patchplan.Batch, map[string][]byte, map[string][]byte, int, error) {
	return prepareReportedDialogueWithMode2(source, batch, nil, nil, layouts, extendedCount...)
}

func prepareReportedDialogueWithMode2(source fullISOReader, batch patchplan.Batch, deferred []longNameDeferredName, autoWrapped *int, layouts *[]DialogueLayout, extendedCount ...*int) (patchplan.Batch, map[string][]byte, map[string][]byte, int, error) {
	result := batch
	result.Dialogue = make([]script.DialogueBlock, 0, len(batch.Dialogue))
	same, grown := map[string][]byte{}, map[string][]byte{}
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
	rows := 0
	extraRows, namedRows, scrolledRows, dateRows := 0, 0, 0, 0
	recoveredBanks, storageCompact, recoveredBytes, suffixBytes := 0, 0, 0, 0
	var overlay []byte
	bunkaOverlays := map[string][]byte{}
	bunkaAlignPads := 0
	var pending []*pendingDialogueBank

	commit := func(file string, event bool, stockSectors, n, extras, named, scrolled, mode2Wrapped, mode2Extra int, cand *dialogueBankCandidate) {
		if cand.sectors == stockSectors {
			same[file] = cand.data
		} else {
			grown[file] = cand.data
		}
		if layouts != nil && len(cand.layouts) > 0 {
			*layouts = append(*layouts, cand.layouts...)
		}
		rows += n + cand.recovery.CompactRecords
		extraRows += extras + mode2Extra
		namedRows += named
		scrolledRows += scrolled
		if !event {
			dateRows += extras + mode2Extra
		}
		if autoWrapped != nil {
			*autoWrapped += mode2Wrapped
		}
		if cand.recovered {
			recoveredBanks++
			storageCompact += cand.recovery.CompactRecords
			recoveredBytes += cand.recovery.SavedBytes
			suffixBytes += cand.recovery.SuffixBytes
		}
	}

	for blockIdx, b := range batch.Dialogue {
		bank, known, event := lookupDialogueLayoutBank(b.File)
		if !known {
			if bunka, isBunka := lookupBunkaDialogueBank(b.File); isBunka {
				if countByPath[b.File] != 1 || other[b.File] || b.Base != bunkaDialogueBase {
					result.Dialogue = append(result.Dialogue, b)
					continue
				}
				max := b.MaxCells
				if max == 0 {
					max = script.MaxCells
				}
				potential := false
				for _, l := range b.Lines {
					if _, ok := planBunkaDialogueRecord(b.File, l.Original, l.Text, max, true); ok || compactBunkaRecord(b.File, l.Original, l.Text, max, true) {
						potential = true
						break
					}
				}
				entry, exists := source.iso.Entries[b.File]
				if !exists || entry.IsDir || entry.LBA != bunka.lba || entry.Size != int64(bunka.count*ps1.DataSize) {
					return batch, nil, nil, 0, fmt.Errorf("festival dialogue bank extent mismatch %s", b.File)
				}
				original, e := source.ReadFile(b.File)
				if e != nil {
					return batch, nil, nil, 0, e
				}
				if !potential {
					probe := bytes.Clone(original)
					stats, err := script.ApplyDialogue(original, probe, b, nil)
					if err == nil || !dialogueCapacityFailure(stats) {
						result.Dialogue = append(result.Dialogue, b)
						continue
					}
				}
				ovData, ok := bunkaOverlays[bunka.overlay]
				if !ok {
					ovData, e = source.ReadFile(bunka.overlay)
					if e != nil {
						return batch, nil, nil, 0, e
					}
					bunkaOverlays[bunka.overlay] = ovData
				}
				modes, e := bunkaOrdinarySlots(original, ovData, bunka)
				if e != nil {
					return batch, nil, nil, 0, fmt.Errorf("%s: %w", b.File, e)
				}
				idx := script.NewWordIndex(original)
				ordinary := map[int]bool{}
				n, extras, named := 0, 0, 0
				for _, l := range b.Lines {
					candidate, extra := planBunkaDialogueRecord(b.File, l.Original, l.Text, max, true)
					fixedCompact := compactBunkaRecord(b.File, l.Original, l.Text, max, true)
					if !extra && !fixedCompact {
						continue
					}
					ordinary[l.Offset] = bunkaOrdinaryOffset(original, idx, modes, l.Offset)
					if !ordinary[l.Offset] {
						return batch, nil, nil, 0, fmt.Errorf("%s: %s @ %#x: additional rows or compact glyphs require ordinary festival dialogue pointers (mode 0/1) without direct code references", b.Source, b.File, l.Offset)
					}
					if extra {
						extras++
						if candidate.named {
							named++
						}
						if candidate.compact {
							n++
						}
					} else if compactBunkaRecord(b.File, l.Original, l.Text, max, ordinary[l.Offset]) {
						n++
					}
				}
				commitBunka := func(data []byte, stats script.PlanStats, recovered bool, rec dialogueStorageRecovery, candLayouts []DialogueLayout) error {
					pads, tagErr := tagBunkaAlignmentIfListed(original, data, b, stats)
					if tagErr != nil {
						return tagErr
					}
					bunkaAlignPads += pads
					commit(b.File, true, bunka.count, n, extras, named, 0, 0, 0, &dialogueBankCandidate{
						data:      data,
						sectors:   bunka.count,
						recovered: recovered,
						recovery:  rec,
						layouts:   candLayouts,
					})
					return nil
				}
				if n > 0 || extras > 0 {
					stockData := bytes.Clone(original)
					var stockLayouts []DialogueLayout
					stats, err := applyDialogueBankFull(original, stockData, b, nil, true, ordinary, nil, nil, nil, &stockLayouts)
					if err == nil {
						if err = commitBunka(stockData, stats, false, dialogueStorageRecovery{}, stockLayouts); err != nil {
							return batch, nil, nil, 0, err
						}
						continue
					}
					if !dialogueCapacityFailure(stats) {
						return batch, nil, nil, 0, err
					}
				}
				for _, l := range b.Lines {
					ordinary[l.Offset] = bunkaOrdinaryOffset(original, idx, modes, l.Offset)
				}
				losslessData := bytes.Clone(original)
				var losslessLayouts []DialogueLayout
				losslessRec := dialogueStorageRecovery{LosslessOnly: true}
				if stats, err := applyDialogueBankFull(original, losslessData, b, nil, true, ordinary, nil, nil, &losslessRec, &losslessLayouts); err == nil {
					if err = commitBunka(losslessData, stats, true, losslessRec, losslessLayouts); err != nil {
						return batch, nil, nil, 0, err
					}
					continue
				}
				stockRecData := bytes.Clone(original)
				var stockRecLayouts []DialogueLayout
				var stockRec dialogueStorageRecovery
				stats, err := applyDialogueBankFull(original, stockRecData, b, nil, true, ordinary, nil, nil, &stockRec, &stockRecLayouts)
				if err != nil {
					return batch, nil, nil, 0, fmt.Errorf("festival dialogue bank storage exhausted %s: %w", b.File, err)
				}
				if err = commitBunka(stockRecData, stats, true, stockRec, stockRecLayouts); err != nil {
					return batch, nil, nil, 0, err
				}
				continue
			}
			aux, isAux := lookupAuxDialogueBank(b.File)
			if !isAux || countByPath[b.File] != 1 || other[b.File] || b.Base != aux.base {
				result.Dialogue = append(result.Dialogue, b)
				continue
			}
			entry, exists := source.iso.Entries[b.File]
			if !exists || entry.IsDir || entry.LBA != aux.lba || entry.Size != int64(aux.count*ps1.DataSize) {
				return batch, nil, nil, 0, fmt.Errorf("auxiliary dialogue bank extent mismatch %s", b.File)
			}
			original, e := source.ReadFile(b.File)
			if e != nil {
				return batch, nil, nil, 0, e
			}
			max := b.MaxCells
			if max == 0 {
				max = script.MaxCells
			}
			auxSpec, hasAuxModes := lookupAuxModeSpec(b.File)
			potential := false
			if hasAuxModes {
				for _, l := range b.Lines {
					if _, ok := planAuxDialogueRecord(b.File, l.Original, l.Text, max, true); ok || compactAuxRecord(b.File, l.Original, l.Text, max, true) {
						potential = true
						break
					}
				}
			}
			var last error
			if !potential {
				probe := bytes.Clone(original)
				stats, err := script.ApplyDialogue(original, probe, b, nil)
				if err == nil || !dialogueCapacityFailure(stats) {
					result.Dialogue = append(result.Dialogue, b)
					continue
				}
				last = err
			}
			idx := script.NewWordIndex(original)
			n, extras, named := 0, 0, 0
			ordinary := map[int]bool{}
			if hasAuxModes {
				ovData, ok := bunkaOverlays[auxSpec.overlay]
				if !ok {
					ovData, e = source.ReadFile(auxSpec.overlay)
					if e != nil {
						return batch, nil, nil, 0, e
					}
					bunkaOverlays[auxSpec.overlay] = ovData
				}
				modes, e := auxOrdinarySlots(original, ovData, auxSpec)
				if e != nil {
					return batch, nil, nil, 0, fmt.Errorf("%s: %w", b.File, e)
				}
				for _, l := range b.Lines {
					candidate, extra := planAuxDialogueRecord(b.File, l.Original, l.Text, max, true)
					fixedCompact := compactAuxRecord(b.File, l.Original, l.Text, max, true)
					if !extra && !fixedCompact {
						continue
					}
					ordinary[l.Offset] = auxOrdinaryOffset(original, aux.base, idx, modes, l.Offset)
					if !ordinary[l.Offset] {
						return batch, nil, nil, 0, fmt.Errorf("%s: %s @ %#x: additional rows or compact glyphs require ordinary dialogue pointers (mode 0/1) without direct code references", b.Source, b.File, l.Offset)
					}
					if extra {
						extras++
						if candidate.named {
							named++
						}
						if candidate.compact {
							n++
						}
					} else if compactAuxRecord(b.File, l.Original, l.Text, max, ordinary[l.Offset]) {
						n++
					}
				}
				if n > 0 || extras > 0 {
					stockData := bytes.Clone(original)
					var stockLayouts []DialogueLayout
					stats, err := applyDialogueBankFull(original, stockData, b, nil, true, ordinary, nil, nil, nil, &stockLayouts)
					if err == nil {
						commit(b.File, true, aux.count, n, extras, named, 0, 0, 0, &dialogueBankCandidate{
							data:    stockData,
							sectors: aux.count,
							layouts: stockLayouts,
						})
						continue
					}
					if !dialogueCapacityFailure(stats) {
						return batch, nil, nil, 0, err
					}
					last = err
				}
				for _, l := range b.Lines {
					if auxOrdinaryOffset(original, aux.base, idx, modes, l.Offset) {
						ordinary[l.Offset] = true
					}
				}
				if n == 0 && extras == 0 {
					for off := range auxRecoverableOffsets(original, idx, b) {
						ordinary[off] = true
					}
				}
			} else {
				ordinary = auxRecoverableOffsets(original, idx, b)
			}

			losslessData := bytes.Clone(original)
			var losslessLayouts []DialogueLayout
			losslessRec := dialogueStorageRecovery{LosslessOnly: true}
			if _, err := applyDialogueBankFull(original, losslessData, b, nil, true, ordinary, nil, nil, &losslessRec, &losslessLayouts); err == nil {
				commit(b.File, true, aux.count, n, extras, named, 0, 0, 0, &dialogueBankCandidate{
					data:      losslessData,
					sectors:   aux.count,
					recovered: true,
					recovery:  losslessRec,
					layouts:   losslessLayouts,
				})
				continue
			}

			pb := &pendingDialogueBank{
				order:        blockIdx,
				file:         b.File,
				event:        true,
				stockSectors: aux.count,
				n:            n,
				extras:       extras,
				named:        named,
			}
			for sectors := aux.count + 1; sectors <= aux.maxSectors; sectors++ {
				data, err := expandedDialogueInput(original, sectors)
				if err != nil {
					return batch, nil, nil, 0, err
				}
				var candLayouts []DialogueLayout
				var stats script.PlanStats
				if n > 0 || extras > 0 {
					stats, err = applyDialogueBankFull(original, data, b, nil, true, ordinary, nil, nil, nil, &candLayouts)
				} else {
					stats, err = applyExpandedDialogue(original, data, b, nil)
				}
				if err == nil {
					pb.grownClean = &dialogueBankCandidate{data: data, sectors: sectors, layouts: candLayouts}
					break
				}
				if !dialogueCapacityFailure(stats) {
					return batch, nil, nil, 0, err
				}
				last = err
			}
			stockRecData := bytes.Clone(original)
			var stockRecLayouts []DialogueLayout
			var stockRec dialogueStorageRecovery
			if _, err := applyDialogueBankFull(original, stockRecData, b, nil, true, ordinary, nil, nil, &stockRec, &stockRecLayouts); err == nil {
				pb.stockRec = &dialogueBankCandidate{
					data:      stockRecData,
					sectors:   aux.count,
					recovered: true,
					recovery:  stockRec,
					layouts:   stockRecLayouts,
				}
			} else {
				last = err
			}
			if pb.grownClean == nil && pb.stockRec == nil {
				for sectors := aux.count + 1; sectors <= aux.maxSectors; sectors++ {
					data, err := expandedDialogueInput(original, sectors)
					if err != nil {
						return batch, nil, nil, 0, err
					}
					var candLayouts []DialogueLayout
					var rec dialogueStorageRecovery
					_, err = applyDialogueBankFull(original, data, b, nil, true, ordinary, nil, nil, &rec, &candLayouts)
					if err == nil {
						pb.grownRec = &dialogueBankCandidate{
							data:      data,
							sectors:   sectors,
							recovered: true,
							recovery:  rec,
							layouts:   candLayouts,
						}
						break
					}
					last = err
				}
			}
			if pb.grownClean == nil && pb.stockRec == nil && pb.grownRec == nil {
				return batch, nil, nil, 0, fmt.Errorf("auxiliary dialogue bank storage exhausted %s: %w", b.File, last)
			}
			pending = append(pending, pb)
			continue
		}
		if countByPath[b.File] != 1 || other[b.File] || b.Base != dialogueBase {
			result.Dialogue = append(result.Dialogue, b)
			continue
		}
		max := b.MaxCells
		if max == 0 {
			max = script.MaxCells
		}
		potential := false
		for _, l := range b.Lines {
			if _, ok := planBankDialogueRecord(b.File, l.Original, l.Text, max, true); ok || compactBankRecord(b.File, l.Original, l.Text, max, true) {
				potential = true
				break
			}
		}
		entry, exists := source.iso.Entries[b.File]
		if !exists || entry.IsDir || entry.LBA != bank.lba || entry.Size != int64(bank.count*ps1.DataSize) {
			return batch, nil, nil, 0, fmt.Errorf("compact dialogue bank extent mismatch %s", b.File)
		}
		original, e := source.ReadFile(b.File)
		if e != nil {
			return batch, nil, nil, 0, e
		}
		n, extras, named, scrolled := 0, 0, 0, 0
		ordinary := map[int]bool{}
		var modes map[int]byte
		idx := script.NewWordIndex(original)
		loadModes := func() (map[int]byte, error) {
			if modes != nil {
				return modes, nil
			}
			if overlay == nil {
				var err error
				overlay, err = source.ReadFile("CDROM/EXEDIR/DATE.EXN")
				if err != nil {
					return nil, err
				}
			}
			loaded, err := dialogueOrdinarySlots(original, overlay, bank, event)
			if err != nil {
				return nil, err
			}
			modes = loaded
			return modes, nil
		}
		var dateAuth *dateReplyAuthorization
		mode2Wrapped, mode2Extra := 0, 0
		if !event {
			dateAuth, mode2Wrapped, mode2Extra = planDateReplyBank(original, bank, b, deferred, idx, loadModes)
		}
		if potential {
			for _, l := range b.Lines {
				candidate, extra := planBankDialogueRecord(b.File, l.Original, l.Text, max, true)
				fixedCompact := compactBankRecord(b.File, l.Original, l.Text, max, true)
				if !extra && !fixedCompact {
					continue
				}
				if _, e = loadModes(); e != nil {
					return batch, nil, nil, 0, fmt.Errorf("%s: %w", b.File, e)
				}
				ordinary[l.Offset] = ordinaryDialogueOffset(original, idx, modes, l.Offset)
				if !ordinary[l.Offset] {
					return batch, nil, nil, 0, fmt.Errorf("%s: %s @ %#x: additional rows or compact glyphs require ordinary dialogue pointers (mode 0/1) without direct code references", b.Source, b.File, l.Offset)
				}
				if extra {
					extras++
					if candidate.named {
						named++
					}
					if candidate.compact {
						n++
					}
					if len(candidate.widths) > dialogueBodyRows {
						scrolled++
					}
				} else if compactBankRecord(b.File, l.Original, l.Text, max, ordinary[l.Offset]) {
					n++
				}
			}
		}
		special := n > 0 || extras > 0 || dateAuth != nil
		var last error
		if !special {
			probe := bytes.Clone(original)
			stats, err := script.ApplyDialogue(original, probe, b, nil)
			if err == nil || !dialogueCapacityFailure(stats) {
				result.Dialogue = append(result.Dialogue, b)
				continue
			}
			last = err
		} else {
			stockData := bytes.Clone(original)
			var stockLayouts []DialogueLayout
			stats, err := applyDialogueBankFull(original, stockData, b, nil, true, ordinary, dateAuth, nil, nil, &stockLayouts)
			if err == nil {
				commit(b.File, event, bank.count, n, extras, named, scrolled, mode2Wrapped, mode2Extra, &dialogueBankCandidate{
					data:    stockData,
					sectors: bank.count,
					layouts: stockLayouts,
				})
				continue
			}
			if !dialogueCapacityFailure(stats) {
				return batch, nil, nil, 0, err
			}
			last = err
		}

		// Stock packing failed due to capacity or fragmentation. Authenticate all
		// ordinary and mode-2 records in this bank for lossless/compact recovery.
		if modes, e = loadModes(); e != nil {
			return batch, nil, nil, 0, fmt.Errorf("%s: %w", b.File, e)
		}
		for _, l := range b.Lines {
			ordinary[l.Offset] = ordinaryDialogueOffset(original, idx, modes, l.Offset)
		}
		var mode2Rec map[int]bool
		if !event {
			mode2Rec = authenticateMode2Recoverable(original, bank, b, idx, modes)
		}

		// Try stock extent with lossless suffix sharing before consuming donor
		// sectors or introducing compact glyphs.
		losslessData := bytes.Clone(original)
		var losslessLayouts []DialogueLayout
		losslessRec := dialogueStorageRecovery{LosslessOnly: true}
		if _, err := applyDialogueBankFull(original, losslessData, b, nil, true, ordinary, dateAuth, mode2Rec, &losslessRec, &losslessLayouts); err == nil {
			commit(b.File, event, bank.count, n, extras, named, scrolled, mode2Wrapped, mode2Extra, &dialogueBankCandidate{
				data:      losslessData,
				sectors:   bank.count,
				recovered: true,
				recovery:  losslessRec,
				layouts:   losslessLayouts,
			})
			continue
		}

		maxCap := dialogueBankMaxSectors(bank, event)
		pb := &pendingDialogueBank{
			order:        blockIdx,
			file:         b.File,
			event:        event,
			stockSectors: bank.count,
			n:            n,
			extras:       extras,
			named:        named,
			scrolled:     scrolled,
			mode2Wrapped: mode2Wrapped,
			mode2Extra:   mode2Extra,
		}

		// Candidate 1: smallest authorized whole-sector growth without compact recovery.
		for sectors := bank.count + 1; sectors <= maxCap; sectors++ {
			data, err := expandedDialogueInput(original, sectors)
			if err != nil {
				return batch, nil, nil, 0, err
			}
			var candLayouts []DialogueLayout
			var stats script.PlanStats
			if special {
				stats, err = applyDialogueBankFull(original, data, b, nil, true, ordinary, dateAuth, nil, nil, &candLayouts)
			} else {
				stats, err = applyExpandedDialogue(original, data, b, nil)
			}
			if err == nil {
				pb.grownClean = &dialogueBankCandidate{
					data:    data,
					sectors: sectors,
					layouts: candLayouts,
				}
				break
			}
			if !dialogueCapacityFailure(stats) {
				return batch, nil, nil, 0, err
			}
			last = err
		}

		// Candidate 2: stock extent with storage recovery (zero donor sectors).
		stockRecData := bytes.Clone(original)
		var stockRecLayouts []DialogueLayout
		var stockRec dialogueStorageRecovery
		if _, err := applyDialogueBankFull(original, stockRecData, b, nil, true, ordinary, dateAuth, mode2Rec, &stockRec, &stockRecLayouts); err == nil {
			pb.stockRec = &dialogueBankCandidate{
				data:      stockRecData,
				sectors:   bank.count,
				recovered: true,
				recovery:  stockRec,
				layouts:   stockRecLayouts,
			}
		} else {
			last = err
		}

		// Candidate 3: if neither clean growth nor stock recovery fit, try
		// authorized sector growth combined with storage recovery.
		if pb.grownClean == nil && pb.stockRec == nil {
			for sectors := bank.count + 1; sectors <= maxCap; sectors++ {
				data, err := expandedDialogueInput(original, sectors)
				if err != nil {
					return batch, nil, nil, 0, err
				}
				var candLayouts []DialogueLayout
				var rec dialogueStorageRecovery
				_, err = applyDialogueBankFull(original, data, b, nil, true, ordinary, dateAuth, mode2Rec, &rec, &candLayouts)
				if err == nil {
					pb.grownRec = &dialogueBankCandidate{
						data:      data,
						sectors:   sectors,
						recovered: true,
						recovery:  rec,
						layouts:   candLayouts,
					}
					break
				}
				last = err
			}
		}

		if pb.grownClean == nil && pb.stockRec == nil && pb.grownRec == nil {
			return batch, nil, nil, 0, fmt.Errorf("dialogue bank storage exhausted %s: %w", b.File, last)
		}
		pending = append(pending, pb)
	}

	// Allocate the shared blank donor sector pool deterministically:
	// Pass 1 reserves sectors for banks that cannot fit at stock extent.
	// Pass 2 upgrades banks with stock recovery to uncompacted growth while
	// donor sectors remain.
	remainingDonor := maxDialogueDonorSectors
	var upgradable []*pendingDialogueBank
	for _, pb := range pending {
		if pb.stockRec == nil {
			plan := pb.grownClean
			if plan == nil {
				plan = pb.grownRec
			}
			if plan.sectors > remainingDonor {
				return batch, nil, nil, 0, fmt.Errorf("dialogue donor sector capacity exhausted at %s (%d needed, %d remaining)", pb.file, plan.sectors, remainingDonor)
			}
			pb.chosen = plan
			remainingDonor -= plan.sectors
		} else if pb.grownClean != nil {
			upgradable = append(upgradable, pb)
		} else {
			pb.chosen = pb.stockRec
		}
	}
	sort.Slice(upgradable, func(i, j int) bool {
		if upgradable[i].grownClean.sectors != upgradable[j].grownClean.sectors {
			return upgradable[i].grownClean.sectors < upgradable[j].grownClean.sectors
		}
		return upgradable[i].order < upgradable[j].order
	})
	for _, pb := range upgradable {
		if pb.grownClean.sectors <= remainingDonor {
			pb.chosen = pb.grownClean
			remainingDonor -= pb.grownClean.sectors
		} else {
			pb.chosen = pb.stockRec
		}
	}
	for _, pb := range pending {
		commit(pb.file, pb.event, pb.stockSectors, pb.n, pb.extras, pb.named, pb.scrolled, pb.mode2Wrapped, pb.mode2Extra, pb.chosen)
	}
	if len(extendedCount) >= 1 && extendedCount[0] != nil {
		*extendedCount[0] = extraRows
	}
	if len(extendedCount) >= 2 && extendedCount[1] != nil {
		*extendedCount[1] = namedRows
	}
	if len(extendedCount) >= 3 && extendedCount[2] != nil {
		*extendedCount[2] = scrolledRows
	}
	if len(extendedCount) >= 4 && extendedCount[3] != nil {
		*extendedCount[3] = dateRows
	}
	if len(extendedCount) >= 5 && extendedCount[4] != nil {
		*extendedCount[4] = recoveredBanks
	}
	if len(extendedCount) >= 6 && extendedCount[5] != nil {
		*extendedCount[5] = storageCompact
	}
	if len(extendedCount) >= 7 && extendedCount[6] != nil {
		*extendedCount[6] = recoveredBytes
	}
	if len(extendedCount) >= 8 && extendedCount[7] != nil {
		*extendedCount[7] = suffixBytes
	}
	if len(extendedCount) >= 9 && extendedCount[8] != nil {
		*extendedCount[8] = bunkaAlignPads
	}
	return result, same, grown, rows, nil
}

func dialogueCapacityFailure(stats script.PlanStats) bool {
	return stats.Failure != nil && (stats.Failure.Reason == "total_capacity" || stats.Failure.Reason == "fragmented_or_strategy")
}

func installCompactDialogue(physical, same map[string][]byte, rows int) error {
	if rows == 0 && len(same) == 0 {
		return nil
	}
	for path := range same {
		if _, exists := physical[path]; exists {
			return fmt.Errorf("duplicate compact bank composition %s", path)
		}
	}
	if rows > 0 {
		exe, ok := physical["SLPM_86.053"]
		if !ok {
			return fmt.Errorf("missing compact dialogue font executable")
		}
		patched, e := InstallDialogueCompactFont(exe)
		if e != nil {
			return e
		}
		physical["SLPM_86.053"] = patched
	}
	for p, data := range same {
		physical[p] = data
	}
	return nil
}
