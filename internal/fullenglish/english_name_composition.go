package fullenglish

// Composes the source-authored English name tables with saved-name rendering.
// Substitute name data does not replace live translated
// names. All supported GEKO layouts must validate independently; layout
// selection does not authorize a translation or establish runtime RAM safety.
import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"

	"tokimemo/internal/graphics"
	n "tokimemo/internal/n20arch"
	nametables "tokimemo/internal/namepatch"
	"tokimemo/internal/patchplan"
	"tokimemo/internal/ps1"
	"tokimemo/internal/script"
)

// English name tables are read from the supplied translated executable.
// Substitute name tables do not supersede source names, and an unidentified speaker
// label (such as Girl) must not be replaced by a named character here.
func readEnglishSourceNames(retail []byte, english []byte) ([]string, []string, error) {
	short, err := namePoolLayoutReadNameSlots(english, retail, namePoolLayoutShortPointer, namePoolLayoutShortPoolStart, namePoolLayoutShortPointer)
	if err != nil {
		return nil, nil, fmt.Errorf("source name composition live short names: %w", err)
	}
	full, err := namePoolLayoutReadNameSlots(english, retail, namePoolLayoutFullPointer, namePoolLayoutFullPoolStart, namePoolLayoutFullPointer)
	if err != nil {
		return nil, nil, fmt.Errorf("source name composition live full names: %w", err)
	}
	sh, fu := make([]string, nametables.Entries), make([]string, nametables.Entries)
	for i := range sh {
		sh[i], fu[i] = short[i].value, full[i].value
	}
	if err := namePoolLayoutConfirmNameOwnership(retail, english, sh, fu); err != nil {
		return nil, nil, err
	}
	return sh, fu, nil
}

// buildEnglishNameInput stages verbatim live EN names, never a substitute surname table. Its
// authenticated retail original is used only for physical instruction checks;
// all game-visible label decisions come from the translated EXE.
func buildEnglishNameInput(retail []byte, overlays map[string][]byte, policy string, currentShort, currentFull []string) (nametables.N10OfflineTransaction, error) {
	if policy != nametables.N10GEKOBare && policy != nametables.N10GEKOSan {
		return nametables.N10OfflineTransaction{}, errors.New("source name composition requires named GEKO policy")
	}
	if len(currentShort) != nametables.Entries || len(currentFull) != nametables.Entries {
		return nametables.N10OfflineTransaction{}, errors.New("source name composition requires 16 source-authored names of both kinds")
	}
	stage, err := graphics.InstallRenderer(retail)
	if err != nil {
		return nametables.N10OfflineTransaction{}, err
	}
	clear(stage[nametables.ShortStart:nametables.ShortEnd])
	pos := nametables.ShortStart
	for i, value := range currentShort {
		raw, e := (&script.PairEncoder{}).Encode(value)
		if e != nil {
			return nametables.N10OfflineTransaction{}, fmt.Errorf("source name composition source short %d: %w", i, e)
		}
		if len(raw) == 0 || pos+len(raw)+1 > nametables.ShortEnd {
			return nametables.N10OfflineTransaction{}, fmt.Errorf("source name composition current English names exceed short staging capacity at index %d", i)
		}
		copy(stage[pos:], raw)
		stage[pos+len(raw)] = 0
		binary.LittleEndian.PutUint32(stage[nametables.PointerTable+4*i:], nametables.Base+uint32(pos))
		pos += len(raw) + 1
	}
	originals := map[string][]byte{"SLPM_86.053": retail}
	for _, name := range []string{"GEKO.EXN", "SHUGAKU.EXN", "SHOUGATU.EXN"} {
		v, ok := overlays[name]
		if !ok {
			return nametables.N10OfflineTransaction{}, fmt.Errorf("source name composition missing original %s", name)
		}
		originals[name] = v
	}
	return nametables.N10OfflineTransaction{Originals: originals, StagedEXE: stage, StagedEXESHA: sha256.Sum256(stage),
		CurrentShort: append([]string(nil), currentShort...), TargetShort: append([]string(nil), currentShort...),
		TargetFull: append([]string(nil), currentFull...), GEKOG2Policy: policy}, nil
}

// long-name source: N10 source-authored surnames may be longer than the old 8-byte slots.
// Keep the original short-stage labels to authenticate the legacy tables, but
// transfer the actual selected final labels separately (without global rename).
func longNameInput(retail []byte, overlays map[string][]byte, policy string, stageShort, desiredShort, desiredFull []string) (nametables.N10OfflineTransaction, error) {
	tx, err := buildEnglishNameInput(retail, overlays, policy, stageShort, desiredFull)
	if err != nil {
		return tx, err
	}
	if len(desiredShort) != nametables.Entries {
		return tx, errors.New("long-name source requires 16 source-owned NPC surnames")
	}
	tx.TargetShort = append([]string(nil), desiredShort...)
	return tx, nil
}

type imageCompositionPolicyResult struct {
	PrivateCUE          string         `json:"private_cue,omitempty"`
	ImageBuilt          bool           `json:"image_built"`
	Policy              string         `json:"geko_policy"`
	Status              string         `json:"status"`
	Blocker             string         `json:"blocker,omitempty"`
	ConflictBytes       int            `json:"conflict_bytes"`
	ConflictExamples    []fullConflict `json:"conflict_examples,omitempty"`
	EnglishContentFiles int            `json:"english_content_files"`
	EnglishContentBytes int            `json:"english_content_bytes"`
	MergedFiles         int            `json:"merged_files"`
	PlannedSectors      int            `json:"planned_sectors"`
	GuardedLoops        int            `json:"n10_manual_loops"`
	N10BIOSCalls        int            `json:"n10_bios_calls"`
	N20Overlays         int            `json:"n20_overlay_count"`
	NPCLabelGeometry    string         `json:"npc_label_geometry,omitempty"`
	NPCFormatterScratch string         `json:"npc_formatter_scratch,omitempty"`
}

type imageCompositionReport struct {
	DialogueLayouts           []DialogueLayout               `json:"dialogue_layouts,omitempty"`
	Schema                    int                            `json:"schema"`
	Status                    string                         `json:"status"`
	SafeToPatch               bool                           `json:"safe_to_patch"`
	RuntimePass               bool                           `json:"runtime_pass"`
	ImageBuilt                bool                           `json:"image_built"`
	SourceCUE                 string                         `json:"source_cue"`
	CorpusJSONs               int                            `json:"corpus_jsons"`
	CorpusSHA256              string                         `json:"corpus_sha256"`
	CorpusStrings             int                            `json:"corpus_strings"`
	CorpusDialogue            int                            `json:"corpus_dialogue"`
	NamedExtendedDialogue     int                            `json:"named_extended_dialogue"`
	ExtendedDialogue          int                            `json:"extended_dialogue"`
	ScrolledDialogue          int                            `json:"scrolled_dialogue"`
	DateExtendedDialogue      int                            `json:"date_extended_dialogue"`
	CompactDialogue           int                            `json:"compact_dialogue"`
	RecoveredDialogueBanks    int                            `json:"recovered_dialogue_banks"`
	StorageCompactDialogue    int                            `json:"storage_compact_dialogue"`
	RecoveredDialogueBytes    int                            `json:"recovered_dialogue_bytes"`
	SharedDialogueSuffixBytes int                            `json:"shared_dialogue_suffix_bytes"`
	AutoWrappedDialogue       int                            `json:"auto_wrapped_dialogue"`
	DeferredLongNames         int                            `json:"n10_deferred_long_names"`
	EndingShadowOffset        int                            `json:"ending_shadow_offset_px,omitempty"`
	EndingShadowOffsets       [][2]int                       `json:"ending_shadow_offsets"`
	NameEntryLabels           string                         `json:"name_entry_labels"`
	AlignmentPads             int                            `json:"alignment_pads,omitempty"`
	CustomGraphics            []CustomGraphicSummary         `json:"custom_graphics,omitempty"`
	RendererInstalled         bool                           `json:"renderer_installed"`
	SourceFallbackUsed        bool                           `json:"n10_source_fallback_used"`
	EditorialWarning          string                         `json:"editorial_warning"`
	GekoDecision              string                         `json:"geko_policy_decision"`
	RuntimeBlocker            string                         `json:"runtime_blocker"`
	Policies                  []imageCompositionPolicyResult `json:"policies"`
}

// composeFullEnglishPlan validates both name-layout policies and provides the
// complete, checked production edit plan. No diagnostic image-write mode is
// reachable through this API.
func composeFullEnglishPlan(root, cuePath string, w io.Writer, selected *map[string][]byte) error {
	report := imageCompositionReport{Schema: 1, Status: "NOT_CHECKED", SafeToPatch: false, RuntimePass: false, ImageBuilt: false, SourceCUE: cuePath, SourceFallbackUsed: false,
		EditorialWarning: "long-name source conversion: labels are taken from the live English EXE or exact authenticated NPC name records (including the two GEKO event_words.json literals), never from substitute surname tables. GEKO branches remain diagnostic; source text does not select the policy.", GekoDecision: "PENDING",
		RuntimeBlocker: "No exclusive overlay-local C10 code RAM/CPU/DMA/IRQ ownership proof, complete parser NUL/alias proof or in-game GPU/layout QA. Offline validation does not establish runtime safety; image generation is permitted by the builder but gameplay safety remains unverified."}
	out := func() error { return json.NewEncoder(w).Encode(report) }
	paths, digest, err := fullCorpusFiles(root)
	if err != nil {
		report.Status = "CORPUS_BLOCKED"
		report.RuntimeBlocker = err.Error()
		return out()
	}
	report.CorpusJSONs = len(paths)
	report.CorpusSHA256 = digest
	cue, err := parseRetailCue(cuePath)
	if err != nil {
		report.Status = "DISC_BLOCKED"
		report.RuntimeBlocker = err.Error()
		return out()
	}
	file, err := os.Open(cue.Track1)
	if err != nil {
		return err
	}
	defer file.Close()
	st, err := file.Stat()
	if err != nil {
		return err
	}
	if !st.Mode().IsRegular() || st.Size() != 298500*ps1.SectorSize {
		report.Status = "DISC_BLOCKED"
		report.RuntimeBlocker = "wrong source Track1 geometry"
		return out()
	}
	sectors := st.Size() / ps1.SectorSize
	iso, err := ps1.OpenISO(file, sectors)
	if err != nil {
		report.Status = "DISC_BLOCKED"
		report.RuntimeBlocker = err.Error()
		return out()
	}
	source := fullISOReader{file, sectors, iso}
	return composeFullEnglishSource(root, source, paths, digest, report, w, selected)
}

func composeFullEnglishSource(root string, source fullISOReader, paths []string, digest string, report imageCompositionReport, w io.Writer, selected *map[string][]byte) error {
	out := func() error { return json.NewEncoder(w).Encode(report) }
	shadowOffsets, err := endingShadowOffsets(root)
	if err != nil {
		report.Status = "STYLE_CONFIG_BLOCKED"
		report.RuntimeBlocker = err.Error()
		return out()
	}
	report.EndingShadowOffsets = shadowOffsets
	if len(shadowOffsets) == 1 && shadowOffsets[0][0] == shadowOffsets[0][1] {
		report.EndingShadowOffset = shadowOffsets[0][0]
	}
	marker, err := source.ReadFile("SYSTEM.CNF")
	if err != nil || !bytes.Contains(marker, []byte("cdrom:SLPM_86.053")) {
		report.Status = "DISC_BLOCKED"
		report.RuntimeBlocker = "unknown original boot marker"
		return out()
	}
	batch, err := patchplan.Load(root, paths)
	if err != nil {
		report.Status = "CORPUS_BLOCKED"
		report.RuntimeBlocker = err.Error()
		return out()
	}
	return composeLoadedEnglishSource(root, source, paths, digest, report, w, selected, batch, shadowOffsets)
}

// The loaded batch is composed independently of file decoding. The caller
// keeps the original corpus identity for the final frozen-input recheck.
func composeLoadedEnglishSource(root string, source fullISOReader, paths []string, digest string, report imageCompositionReport, w io.Writer, selected *map[string][]byte, batch patchplan.Batch, shadowOffsets [][2]int) error {
	out := func() error { return json.NewEncoder(w).Encode(report) }
	var err error
	report.CorpusStrings = len(batch.Strings)
	report.CorpusDialogue = len(batch.Dialogue)
	// Name-entry labels are loaded from translation/ only, with no hidden
	// filesystem inputs or automatic imports from alternate directories.
	batch, report.NameEntryLabels, err = nameEntryLabelsAddNameLabels(root, batch)
	if err != nil {
		report.Status = "GRAPHICS_SOURCE_BLOCKED"
		report.RuntimeBlocker = err.Error()
		return out()
	}
	// long-name source allows ONLY authenticated N10-owned long name slots to be
	// deferred. The public fixed-slot planner remains unmodified.
	originalEXE, err := source.ReadFile("SLPM_86.053")
	if err != nil {
		report.Status = "DISC_BLOCKED"
		report.RuntimeBlocker = err.Error()
		return out()
	}
	originalGEKO, err := source.ReadFile("CDROM/EXEDIR/GEKO.EXN")
	if err != nil {
		report.Status = "DISC_BLOCKED"
		report.RuntimeBlocker = err.Error()
		return out()
	}
	nameBatch, deferredNames, err := longNameSeparateLongNames(originalEXE, originalGEKO, batch)
	if err != nil {
		report.Status = "CORPUS_BLOCKED"
		report.RuntimeBlocker = err.Error()
		return out()
	}
	// dialogue name pool: a name dialogue pool may exceed its TOTAL 124-byte budget even
	// when long-name source already deferred individual fixed-slot overruns (132/124).
	// Defer only wholly authenticated N10 short/full pools, not other text.
	nameBatch, dialogueNames, err := npcDialogueNamesSeparateNPCNameDialogue(originalEXE, nameBatch)
	if err != nil {
		report.Status = "CORPUS_BLOCKED"
		report.RuntimeBlocker = err.Error()
		return out()
	}
	deferredNames = append(deferredNames, dialogueNames...)
	report.DeferredLongNames = len(deferredNames)
	nameBatch, report.AutoWrappedDialogue, err = autoWrapDialogueBatch(nameBatch)
	if err != nil {
		report.Status = "CORPUS_BLOCKED"
		report.RuntimeBlocker = err.Error()
		return out()
	}
	var dateReplyWrapped, bunkaAlignPads int
	nameBatch, compactSame, compactGrown, compactRows, err := prepareReportedDialogueWithMode2(source, nameBatch, deferredNames, &dateReplyWrapped, &report.DialogueLayouts, &report.ExtendedDialogue, &report.NamedExtendedDialogue, &report.ScrolledDialogue, &report.DateExtendedDialogue, &report.RecoveredDialogueBanks, &report.StorageCompactDialogue, &report.RecoveredDialogueBytes, &report.SharedDialogueSuffixBytes, &bunkaAlignPads)
	if err != nil {
		report.Status = "CORPUS_BLOCKED"
		report.RuntimeBlocker = err.Error()
		return out()
	}
	report.AutoWrappedDialogue += dateReplyWrapped
	report.CompactDialogue = compactRows
	nameBatch, expandedDialogue, err := separateExpandedDialogue(source, nameBatch)
	if err != nil {
		report.Status = "CORPUS_BLOCKED"
		report.RuntimeBlocker = err.Error()
		return out()
	}
	for path, data := range compactGrown {
		if _, exists := expandedDialogue[path]; exists {
			report.Status = "CORPUS_BLOCKED"
			report.RuntimeBlocker = "duplicate larger dialogue bank"
			return out()
		}
		expandedDialogue[path] = data
	}
	engReport, english, err := patchplan.PlanBytes(source, nameBatch)
	if err != nil {
		report.Status = "CORPUS_BLOCKED"
		report.RuntimeBlocker = err.Error()
		return out()
	}
	if _, err = composeTelephoneReflow(source, nameBatch, english); err != nil {
		report.Status = "CORPUS_BLOCKED"
		report.RuntimeBlocker = err.Error()
		return out()
	}
	report.AlignmentPads, err = composeDialogueAlignment(source, nameBatch, english)
	if err != nil {
		report.Status = "CORPUS_BLOCKED"
		report.RuntimeBlocker = err.Error()
		return out()
	}
	report.AlignmentPads += bunkaAlignPads
	customGfx, err := composeCustomGraphics(root, source, english)
	if err != nil {
		report.Status = "CORPUS_BLOCKED"
		report.RuntimeBlocker = err.Error()
		return out()
	}
	report.CustomGraphics = customGfx
	report.RendererInstalled = engReport.RendererInstalled
	if !report.RendererInstalled {
		report.Status = "CORPUS_BLOCKED"
		report.RuntimeBlocker = "production English renderer missing"
		return out()
	}
	exe, err := source.ReadFile("SLPM_86.053")
	if err != nil {
		return err
	}
	overlays := map[string][]byte{}
	for name := range n.OverlaySHA {
		v, e := source.ReadFile("CDROM/EXEDIR/" + name)
		if e != nil {
			return e
		}
		overlays[name] = v
	}
	// Fail closed if the English build has a missing, ambiguous, unrecognized,
	// or malformed 16-entry name table. There is NO fallback to English image composition names.
	liveEXE, ok := english["SLPM_86.053"]
	if !ok {
		report.Status = "CORPUS_BLOCKED"
		report.RuntimeBlocker = "source name composition translated EXE missing; refusing fallback name data"
		return out()
	}
	if err := longNameApplyNameStage(liveEXE, deferredNames); err != nil {
		report.Status = "CORPUS_BLOCKED"
		report.RuntimeBlocker = err.Error()
		return out()
	}
	liveShort, _, targetShort, targetFull, err := longNameSourceNames(exe, liveEXE, deferredNames)
	if err != nil {
		report.Status = "INTEGRATION_BLOCKED"
		report.RuntimeBlocker = err.Error()
		return out()
	}
	// Preserve the native six-site NPC speaker-X geometry: the alternate
	// layout increases overlap for long surnames.
	// The source-owned N10 long names remain, but no speaker geometry-only length gate
	// or unverified label movement is allowed in the composed image.
	formatterBridgeStage, err := n.PlanFormatterIntegratedOffline(exe, overlays)
	if err != nil {
		report.Status = "INTEGRATION_BLOCKED"
		report.RuntimeBlocker = "formatter bridge: " + err.Error()
		return out()
	}
	results := make([]imageCompositionPolicyResult, 0, 2)

	for _, policy := range []string{nametables.N10GEKOBare, nametables.N10GEKOSan} {
		item := imageCompositionPolicyResult{Policy: policy, Status: "INTEGRATION_BLOCKED"}
		tx, e := longNameInput(exe, overlays, policy, liveShort, targetShort, targetFull)
		if e != nil {
			item.Blocker = e.Error()
			results = append(results, item)
			continue
		}
		manualCopyStage, e := n.PlanAllManualLoopsOffline(exe, overlays, tx)
		if e != nil {
			item.Blocker = e.Error()
			results = append(results, item)
			continue
		}
		if manualCopyStage.SafeToPatch || manualCopyStage.RuntimePass || manualCopyStage.ImageBuilt || manualCopyStage.TotalGuardedManualLoops != 22 || manualCopyStage.PatchedCalls != 32 || !bytes.Equal(formatterBridgeStage.EnglishEXE[int(n.C10EXEGuardF1-0x80040800):int(n.C10EXEGuardF1-0x80040800)+n.C10EXEGuardTailBytes], manualCopyStage.EnglishRendererEXE[int(n.C10EXEGuardF1-0x80040800):int(n.C10EXEGuardF1-0x80040800)+n.C10EXEGuardTailBytes]) {
			item.Blocker = "loop guards safety or N20 guard preservation drift"
			results = append(results, item)
			continue
		}
		mergedCandidate := formatterBridgeStage.CombinedQACandidate
		mergedCandidate.EnglishEXE = manualCopyStage.EnglishRendererEXE
		mergedCandidate.Overlays = manualCopyStage.Overlays
		// Direct name hooks use 15 dynamic surname/given/nickname
		// sites in four existing overlay carriers. A future source/merge drift
		// must abort before any output ISO write, rather than silently show kana.
		if hookErr := n.VerifyDirectSavedNameHooks(overlays, mergedCandidate.Overlays); hookErr != nil {
			item.Blocker = "direct name hooks existing player-name route integrity: " + hookErr.Error()
			results = append(results, item)
			continue
		}
		mergedCandidate.ExactSurnameCallsites = 19
		// The combined romanization merger predates N10's authenticated relocation into the
		// English renderer's previously zero-filled HOOK spare. Its strict
		// validator is kept for every other caller: pool ownership authorizes only
		// 132 pool bytes and the 308-byte guarded parser proven by loop guards.
		const namePoolGuardPoolAndGuardStart = int(n.ShortHookSpareRAM - n.Base)
		const namePoolGuardPoolAndGuardBytes = n.ShortHookSpareBytes + 308
		if manualCopyStage.GuardCodeBytes != 308 || namePoolGuardPoolAndGuardStart+namePoolGuardPoolAndGuardBytes > len(manualCopyStage.EnglishRendererEXE) {
			item.Blocker = "pool ownership authenticated N10 renderer reservation footprint changed"
			results = append(results, item)
			continue
		}
		mergeN10 := func(retail, translated, physical []byte) ([]byte, int, []fullConflict, error) {
			return fullMergeN10Names(retail, translated, physical, manualCopyStage.EnglishRendererEXE,
				namePoolGuardPoolAndGuardStart, namePoolGuardPoolAndGuardStart+namePoolGuardPoolAndGuardBytes,
				liveShort, targetFull, deferredNames...)
		}
		physical, clashes, examples, e := fullComposeCombinedWithEXEMerge(source, english, mergedCandidate, mergeN10)
		item.ConflictBytes = clashes
		item.ConflictExamples = examples
		if e != nil {
			item.Blocker = e.Error()
			results = append(results, item)
			continue
		}
		if clashes > 0 {
			item.Status = "BYTE_CONFLICTS"
			item.Blocker = "current English bytes and N10/N20 code modify the same locations differently"
			results = append(results, item)
			continue
		}
		// layout restoration: preserve the pre-speaker geometry NPC X instructions byte-for-byte.
		// This verification rejects reapplication of the incompatible
		// layout, including partial writes. It does not assert that the
		// original long-surname label geometry is visually correct.
		labelStage, ok := physical["SLPM_86.053"]
		if !ok {
			item.Blocker = "layout restoration: no composed English EXE"
			results = append(results, item)
			continue
		}
		if e = n.VerifyNPCLabelGeometryBaseline(exe, labelStage); e != nil {
			item.Blocker = "layout restoration rejected speaker geometry geometry still active: " + e.Error()
			results = append(results, item)
			continue
		}
		item.NPCLabelGeometry = "rejected_npc_geometry_restored_layout_still_fails"
		// NPC scratch buffer candidate: isolate six NPC-A sprintf temporary strings
		// from the adjacent sp+0x74 scratch. This does not alter layout restoration label X,
		// parser-body layout, the source names, or the public image builder.
		// The destination and synchronous queue pointer must move together.
		scratchEXE, scratchErr := n.PlanNPCScratch(exe, labelStage, targetShort)
		if scratchErr != nil {
			item.Blocker = "NPC scratch buffer NPC temporary scratch ownership: " + scratchErr.Error()
			results = append(results, item)
			continue
		}
		// formatted length: read label length from the same formatted N10-A source used
		// by the queue, not a possibly stale pre-relocation strlen buffer.
		// No speaker-X/body relocation and no additional runtime storage.
		coherentEXE, lengthErr := n.PlanNPCFormattedLength(exe, scratchEXE)
		if lengthErr != nil {
			item.Blocker = "formatted length NPC formatted-name count ownership: " + lengthErr.Error()
			results = append(results, item)
			continue
		}
		// NPC coordinates unverified first-line alternative: keeps retail NPC speaker X;
		// moves quotation prefix and parser together to a conservative
		// max-16-pixel pair-font edge derived from formatted length's actual formatted
		// byte length. No code cave, no public builder changes. This cannot
		// certify right-edge wrapping or in-game VRAM placement.
		coordinatedEXE, layoutErr := n.PlanCoordinatedNPCAFirstLine(exe, coherentEXE, targetShort)
		if layoutErr != nil {
			item.Blocker = "NPC first-line parser and label placement gate: " + layoutErr.Error()
			results = append(results, item)
			continue
		}
		// NPC frame spacing adjustment: speaker +3,
		// quotation AND parser -1, six NPC-A routes only. Phone and other
		// speaker consumers remain separate. Runtime remains unverified.
		balancedEXE, balanceErr := n.PlanNPCModerateBalance(exe, coordinatedEXE, targetShort)
		if balanceErr != nil {
			item.Blocker = "NPC label/quotation spacing gate: " + balanceErr.Error()
			results = append(results, item)
			continue
		}
		// NPC frame alignment: the left-border frame lip can touch the
		// surname. Translate BOTH label and prefix/body RIGHT by +3 relative
		// to tested NPC spacing, keeping their mutual ink clearance unchanged.
		// Right-edge wrapping and on-screen placement remain unverified by static checks.
		insetEXE, insetErr := n.PlanNPCFrameInset(exe, balancedEXE, targetShort)
		if insetErr != nil {
			item.Blocker = "NPC frame inset gate: " + insetErr.Error()
			results = append(results, item)
			continue
		}
		literalEXE, literalErr := n.PlanLiteralSpeakerGeometry(exe, insetEXE, targetShort[0])
		if literalErr != nil {
			item.Blocker = "literal speaker geometry gate: " + literalErr.Error()
			results = append(results, item)
			continue
		}
		physical["SLPM_86.053"] = literalEXE
		// ETC exam-label hooks are runtime-unverified: the original exam table
		// calls retail strncat on saved CP932 name fields.
		// Extend the ALREADY-COMPOSED suffix punctuation/N6 ETC carrier (same overlay/guard
		// lifetime), not a second stand-alone module. The lower caption uses
		// the existing N6 surname stub. No save, translation, or public code
		// is mutated; a code/translation conflict is a hard refusal.
		etcPath := "CDROM/EXEDIR/ETC.EXN"
		mergedETC, present := physical[etcPath]
		if !present {
			item.Blocker = "exam labels ETC integration: merged English ETC.EXN absent"
			results = append(results, item)
			continue
		}
		etcIntegration, etcErr := n.PlanETCExamOverlay(exe, overlays["ETC.EXN"], mergedETC)
		if etcErr != nil || etcIntegration.SafeToPatch || etcIntegration.RuntimePass {
			item.Blocker = fmt.Sprintf("exam labels ETC join/caption hooks: %v", etcErr)
			results = append(results, item)
			continue
		}
		physical[etcPath] = etcIntegration.Overlay
		// exam integrity: fail closed if either required exam hook, the
		// complete local module or an unrelated translated byte drifts.
		// Compare the actual assembled image against the authenticated
		// pre-exam labels English source, never a hardcoded player name.
		if gateErr := n.VerifyFrozenETC(exe, overlays["ETC.EXN"], mergedETC, physical[etcPath]); gateErr != nil {
			item.Blocker = "exam integrity: verified ETC image mismatch: " + gateErr.Error()
			results = append(results, item)
			continue
		}
		// The battle overlay has separate saved-surname copy and status-name
		// draw calls. Both use its existing verifier-covered local window,
		// leaving the neighbouring character draw and C10 carrier unchanged.
		rpgPath := "CDROM/EXEDIR/RPG_BAT.EXN"
		mergedRPG, rpgPresent := physical[rpgPath]
		if !rpgPresent {
			item.Blocker = "battle surname RPG adapter: English RPG_BAT.EXN absent"
			results = append(results, item)
			continue
		}
		rpgIntegration, rpgErr := n.PlanRPGSurnameOverlay(overlays["RPG_BAT.EXN"], mergedRPG)
		if rpgErr != nil || rpgIntegration.SafeToPatch || rpgIntegration.RuntimePass {
			item.Blocker = fmt.Sprintf("battle surname RPG saved-surname hook: %v", rpgErr)
			results = append(results, item)
			continue
		}
		physical[rpgPath] = rpgIntegration.Overlay
		// School-festival full-name JOIN: retail builds two independently saved
		// player fields into sp+0x38 (24 B) and uses their original kana lengths
		// for horizontal centering. Compose both in the same overlay's guarded
		// N6 module, validating the complete packed output before writing and
		// keeping the retail strcat route on every failed precondition.
		bunkaPath := "CDROM/EXEDIR/BUNKA_SD.EXN"
		mergedBUNKA, bunkaPresent := physical[bunkaPath]
		if !bunkaPresent {
			item.Blocker = "school festival saved full name: English BUNKA_SD.EXN absent"
			results = append(results, item)
			continue
		}
		bunkaIntegration, bunkaErr := n.PlanBUNKASavedFullName(overlays["BUNKA_SD.EXN"], mergedBUNKA)
		if bunkaErr != nil || bunkaIntegration.SafeToPatch || bunkaIntegration.RuntimePass {
			item.Blocker = fmt.Sprintf("school festival saved full name: %v", bunkaErr)
			results = append(results, item)
			continue
		}
		physical[bunkaPath] = bunkaIntegration.Overlay
		if e = composeDATEActivitySurname(exe, overlays, physical); e != nil {
			item.Blocker = "DATE activity surname integration: " + e.Error()
			results = append(results, item)
			continue
		}
		datePath := "CDROM/EXEDIR/DATE.EXN"
		if physical[datePath], e = n.PlanDATEContextSpeaker(exe, physical["SLPM_86.053"], overlays["DATE.EXN"], physical[datePath]); e != nil {
			item.Blocker = "DATE contextual label integration: " + e.Error()
			results = append(results, item)
			continue
		}
		contextCurrent := make(map[string][]byte, len(overlays))
		for name := range overlays {
			contextCurrent[name] = physical["CDROM/EXEDIR/"+name]
		}
		contextLabels, contextErr := n.PlanContextSpeakers(exe, physical["SLPM_86.053"], overlays, contextCurrent)
		if contextErr != nil {
			item.Blocker = "contextual label integration: " + contextErr.Error()
			results = append(results, item)
			continue
		}
		for name, data := range contextLabels {
			physical["CDROM/EXEDIR/"+name] = data
		}
		endingPath := "CDROM/EXEDIR/ENDING.EXN"
		if physical[endingPath], e = n.PlanEndingSubtitles(overlays["ENDING.EXN"], physical[endingPath]); e != nil {
			item.Blocker = "ending subtitle visibility integration: " + e.Error()
			results = append(results, item)
			continue
		}
		if e = composeDialogueNickname(overlays, physical); e != nil {
			item.Blocker = "dialogue nickname integration: " + e.Error()
			results = append(results, item)
			continue
		}
		tripPath := "CDROM/EXEDIR/SHUGAKU.EXN"
		if physical[tripPath], e = n.PlanSchoolTripSurname(exe, physical["SLPM_86.053"], overlays["SHUGAKU.EXN"], physical[tripPath]); e != nil {
			item.Blocker = "school trip surname label integration: " + e.Error()
			results = append(results, item)
			continue
		}
		festivalPath := "CDROM/EXEDIR/BUNKASAI.EXN"
		if physical[festivalPath], e = n.PlanFestivalActivitySurnameWithNickname(overlays, physical[festivalPath]); e != nil {
			item.Blocker = "festival activity surname integration: " + e.Error()
			results = append(results, item)
			continue
		}
		answeringPath := "CDROM/EXEDIR/TEL.EXN"
		if physical[answeringPath], e = n.PlanAnsweringMachineSurname(overlays["TEL.EXN"], physical[answeringPath]); e != nil {
			item.Blocker = "answering machine surname integration: " + e.Error()
			results = append(results, item)
			continue
		}
		schoolPath := "CDROM/EXEDIR/ETC.EXN"
		if physical[schoolPath], e = n.PlanYearThreeSurname(overlays["ETC.EXN"], physical[schoolPath]); e != nil {
			item.Blocker = "school narrator surname integration: " + e.Error()
			results = append(results, item)
			continue
		}
		entryPath := "CDROM/EXEDIR/NAME_ENT.EXN"
		if physical[entryPath], e = n.PlanNameEntrySummary(overlays["NAME_ENT.EXN"], physical[entryPath]); e != nil {
			item.Blocker = "name confirmation integration: " + e.Error()
			results = append(results, item)
			continue
		}
		if physical["SLPM_86.053"], e = n.PlanPTerminalPunctuation(exe, physical["SLPM_86.053"]); e != nil {
			item.Blocker = "terminal name punctuation integration: " + e.Error()
			results = append(results, item)
			continue
		}
		if physical["SLPM_86.053"], e = n.PlanFTerminalPeriod(exe, physical["SLPM_86.053"]); e != nil {
			item.Blocker = "terminal full name period integration: " + e.Error()
			results = append(results, item)
			continue
		}
		if physical["SLPM_86.053"], e = n.PlanGSuffixJoin(exe, physical["SLPM_86.053"]); e != nil {
			item.Blocker = "dynamic surname suffix integration: " + e.Error()
			results = append(results, item)
			continue
		}
		if physical["SLPM_86.053"], e = n.PlanGPInnerPunctuation(exe, physical["SLPM_86.053"]); e != nil {
			item.Blocker = "dynamic name punctuation integration: " + e.Error()
			results = append(results, item)
			continue
		}
		if physical["SLPM_86.053"], e = n.PlanLowercasePJoin(exe, physical["SLPM_86.053"]); e != nil {
			item.Blocker = "lowercase p native punctuation integration: " + e.Error()
			results = append(results, item)
			continue
		}
		if physical[tripPath], e = n.PlanSchoolTripNarratorGeometryWithNickname(exe, physical["SLPM_86.053"], overlays["SHUGAKU.EXN"], physical[tripPath]); e != nil {
			item.Blocker = "school trip narrator geometry integration: " + e.Error()
			results = append(results, item)
			continue
		}
		// The N20 ancestor has already installed the authenticated phone
		// callsites and its owned renderer. Validate the final output without
		// applying the same binary patch a second time.
		if e = verifyTELNPCInlineLayout(exe, overlays, physical); e != nil {
			item.Blocker = "telephone final dialogue integrity: " + e.Error()
			results = append(results, item)
			continue
		}
		if e = composeParkSuffix(exe, overlays, physical); e != nil {
			item.Blocker = "park name suffix integration: " + e.Error()
			results = append(results, item)
			continue
		}
		if report.AlignmentPads > 0 {
			physical["SLPM_86.053"], e = n.PlanDialogueAlignment(exe, physical["SLPM_86.053"])
			if e != nil {
				item.Blocker = e.Error()
				results = append(results, item)
				continue
			}
		}
		if physical[entryPath], e = n.PlanProloguePresentation(exe, physical["SLPM_86.053"], overlays["NAME_ENT.EXN"], physical[entryPath]); e != nil {
			item.Blocker = "prologue presentation integration: " + e.Error()
			results = append(results, item)
			continue
		}
		if physical[entryPath], e = n.PlanFixedNameSummary(exe, physical["SLPM_86.053"], overlays["NAME_ENT.EXN"], physical[entryPath]); e != nil {
			item.Blocker = "fixed confirmation integration: " + e.Error()
			results = append(results, item)
			continue
		}
		if physical[entryPath], e = n.PlanTypedNamePreview(exe, overlays["NAME_ENT.EXN"], physical[entryPath]); e != nil {
			item.Blocker = "typed name preview integration: " + e.Error()
			results = append(results, item)
			continue
		}
		if physical[entryPath], e = n.PlanNameEntrySummaryBlank(overlays["NAME_ENT.EXN"], physical[entryPath]); e != nil {
			item.Blocker = "nickname confirmation integration: " + e.Error()
			results = append(results, item)
			continue
		}
		if physical[entryPath], e = n.PlanPrologueScrollPresentation(exe, physical["SLPM_86.053"], overlays["NAME_ENT.EXN"], physical[entryPath]); e != nil {
			item.Blocker = "prologue scroll presentation integration: " + e.Error()
			results = append(results, item)
			continue
		}
		if physical[entryPath], e = n.PlanPrologueSurnamePresentation(exe, physical["SLPM_86.053"], overlays["NAME_ENT.EXN"], physical[entryPath]); e != nil {
			item.Blocker = "prologue surname presentation integration: " + e.Error()
			results = append(results, item)
			continue
		}
		if physical[entryPath], e = n.PlanNameEntryGeometry(exe, overlays["NAME_ENT.EXN"], physical[entryPath]); e != nil {
			item.Blocker = "keyboard geometry integration: " + e.Error()
			results = append(results, item)
			continue
		}
		if physical[entryPath], e = n.PlanLoadScreenNameLayout(exe, overlays["NAME_ENT.EXN"], physical[entryPath]); e != nil {
			item.Blocker = "load screen name layout integration: " + e.Error()
			results = append(results, item)
			continue
		}
		if physical["SLPM_86.053"], e = n.PlanEndingShadowLayers(exe, physical["SLPM_86.053"], shadowOffsets); e != nil {
			item.Blocker = "ending shadow integration: " + e.Error()
			results = append(results, item)
			continue
		}
		if e = composeFullNameSeparator(exe, overlays, physical); e != nil {
			item.Blocker = "full name separator integration: " + e.Error()
			results = append(results, item)
			continue
		}
		if e = composeOrdinaryDialogueNickname(overlays, physical); e != nil {
			item.Blocker = "dialogue nickname carrier integration: " + e.Error()
			results = append(results, item)
			continue
		}
		if physical["SLPM_86.053"], e = n.PlanProtagonistLabelClearance(exe, physical["SLPM_86.053"]); e != nil {
			item.Blocker = "protagonist label clearance integration: " + e.Error()
			results = append(results, item)
			continue
		}
		if report.AlignmentPads > 0 {
			if physical["SLPM_86.053"], e = n.PlanOddPrefixMarkerSpacing(exe, physical["SLPM_86.053"]); e != nil {
				item.Blocker = "odd-prefix marker spacing integration: " + e.Error()
				results = append(results, item)
				continue
			}
		}
		if physical["SLPM_86.053"], e = n.PlanOddMarkerTrailingSpace(exe, physical["SLPM_86.053"]); e != nil {
			item.Blocker = "odd-marker trailing space integration: " + e.Error()
			results = append(results, item)
			continue
		}
		if physical[answeringPath], e = n.PlanTELScrollLineClearance(exe, overlays["TEL.EXN"], physical[answeringPath]); e != nil {
			item.Blocker = "TEL scroll line clearance integration: " + e.Error()
			results = append(results, item)
			continue
		}
		item.NPCLabelGeometry = "npc_frame_inset_runtime_not_proven"
		item.NPCFormatterScratch = "npc_scratch_formatted_length_load_delay_runtime_not_proven"
		if report.NamedExtendedDialogue > 0 {
			if e = verifyNamedDialogueBudget(physical["SLPM_86.053"]); e != nil {
				item.Blocker = e.Error()
				results = append(results, item)
				continue
			}
		}
		if e = installCompactDialogue(physical, compactSame, compactRows); e != nil {
			item.Blocker = "compact dialogue: " + e.Error()
			results = append(results, item)
			continue
		}
		if e = installExpandedDialogue(source, physical, expandedDialogue); e != nil {
			item.Blocker = "dialogue allocation: " + e.Error()
			results = append(results, item)
			continue
		}
		files, edited, e := fullEnglishContentProof(source, english, physical)
		if e != nil {
			item.Status = "ENGLISH_CONTENT_BLOCKED"
			item.Blocker = e.Error()
			results = append(results, item)
			continue
		}
		deltas, e := fullSectorDeltas(source, physical)
		if e != nil {
			item.Status = "DISC_BLOCKED"
			item.Blocker = e.Error()
			results = append(results, item)
			continue
		}
		item.EnglishContentFiles = files
		item.EnglishContentBytes = edited
		item.MergedFiles = len(physical)
		item.PlannedSectors = len(deltas)
		item.GuardedLoops = manualCopyStage.TotalGuardedManualLoops
		item.N10BIOSCalls = manualCopyStage.PatchedCalls
		item.N20Overlays = len(manualCopyStage.Overlays)
		item.Status = "COMPLETE_EN_N10_N20_PLAN_PASS_OFFLINE_ONLY"
		if selected != nil && policy == nametables.N10GEKOBare {
			// The validated test image uses the bare diagnostic branch;
			// no new GEKO editorial decision is inferred by this transfer.
			copyMap := make(map[string][]byte, len(physical))
			for file, b := range physical {
				copyMap[file] = bytes.Clone(b)
			}
			*selected = copyMap
		}

		results = append(results, item)
	}
	report.Policies = results
	report.Status = "COMPLETE_EN_N10_N20_INTEGRATION_BLOCKED"
	if len(results) == 2 && results[0].Status == "COMPLETE_EN_N10_N20_PLAN_PASS_OFFLINE_ONLY" && results[1].Status == "COMPLETE_EN_N10_N20_PLAN_PASS_OFFLINE_ONLY" {
		report.Status = "TWO_GEKO_POLICIES_PASS_OFFLINE_NOT_RUNTIME"
	}
	check, digestAfter, e := fullCorpusFiles(root)
	if e != nil || len(check) != len(paths) || digestAfter != digest {
		return errors.New("translation corpus changed while processing English image composition")
	}
	return out()
}

// The plan does not write a disc image or establish runtime safety.

// Run after all executable and overlay composition stages.
func composeParkSuffix(retail []byte, originals, physical map[string][]byte) error {
	overlays := make(map[string][]byte, len(n.OverlaySHA))
	for name := range n.OverlaySHA {
		original, present := originals[name]
		data, ok := physical["CDROM/EXEDIR/"+name]
		// The merged map contains only files that differ from the source.
		if !ok {
			if fullHash(original) != n.OverlaySHA[name] {
				return fmt.Errorf("park name suffix: original overlay identity %s", name)
			}
			data = original
		}
		if !present || len(original) == 0 || len(data) != len(original) {
			return fmt.Errorf("park name suffix: overlay size or coverage %s", name)
		}
		overlays[name] = data
	}
	out, err := n.PlanParkSuffixJoin(retail, physical["SLPM_86.053"], overlays)
	if err != nil {
		return err
	}
	physical["SLPM_86.053"] = out
	return nil
}

// Validate the composed overlay set before changing the resident name join.
func composeFullNameSeparator(retail []byte, originals, physical map[string][]byte) error {
	overlays := make(map[string][]byte, len(n.OverlaySHA))
	for name, expected := range n.OverlaySHA {
		original, present := originals[name]
		if !present || fullHash(original) != expected {
			return fmt.Errorf("full name separator: original overlay identity %s", name)
		}
		data, ok := physical["CDROM/EXEDIR/"+name]
		if !ok {
			data = original
		}
		if len(data) != len(original) {
			return fmt.Errorf("full name separator: overlay size %s", name)
		}
		overlays[name] = data
	}
	out, e := n.PlanFullNameSeparator(retail, physical["SLPM_86.053"], overlays)
	if e != nil {
		return e
	}
	physical["SLPM_86.053"] = out
	return nil
}
