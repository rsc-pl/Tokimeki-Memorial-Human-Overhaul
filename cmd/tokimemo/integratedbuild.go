package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"tokimemo/internal/config"
	"tokimemo/internal/fullenglish"
	"tokimemo/internal/n20arch"
	"tokimemo/internal/patchplan"
	"tokimemo/internal/ps1"
)

// cmdIntegratedEnglishBuild is the regular CLI and TUI build path.
// It composes authenticated English and name rendering edits and writes
// validated Mode2/Form1 sectors through the native Go writer.
// It never writes source game files, translation, Git, saves or existing output
// until every in-memory input and staged image has passed validation.
func cmdIntegratedEnglishBuild(root, cue, requested string, force, preflight bool) error {
	info, err := parseCue(cue)
	if err != nil {
		return err
	}
	if _, err = auditCueForNative(cue); err != nil {
		return fmt.Errorf("game CUE authentication: %w", err)
	}
	paths, err := filepath.Glob(filepath.Join(root, "translation", "*.json"))
	if err != nil {
		return err
	}
	sort.Strings(paths)
	discInputs, err := freezeInputs(append([]string{cue}, info.Inputs...))
	if err != nil {
		return err
	}
	translationInputs, err := freezeInputs(paths)
	if err != nil {
		return err
	}
	batch, err := patchplan.Load(root, paths)
	if err != nil {
		return err
	}
	imageInputs, err := freezeInputs(append(graphicPaths(batch), fullenglish.CustomGraphicInputPaths(root)...))
	if err != nil {
		return fmt.Errorf("snapshotting translation images: %w", err)
	}
	fmt.Fprintln(commandOutput, "Step 1/3: authenticating full English, name-source relocation and N10/N20 composition")
	physical, summary, err := fullenglish.ComposeEnglishWithSummary(root, cue)
	if err != nil {
		return fmt.Errorf("full source-owned composition refused: %w", err)
	}
	printDialogueLayout(summary)
	if summary.ExtendedDialogue > 0 {
		fmt.Fprintf(commandOutput, "Expanded dialogue records: %d (%d with dynamic names, %d scrolling beyond three rows, %d regular date; up to six native body rows)\n", summary.ExtendedDialogue, summary.NamedExtendedDialogue, summary.ScrolledDialogue, summary.DateExtendedDialogue)
	}
	if summary.RecoveredDialogueBanks > 0 {
		fmt.Fprintf(commandOutput, "Dialogue storage recovery: %d banks, %d bytes saved (%d suffix bytes, %d compacted records)\n", summary.RecoveredDialogueBanks, summary.RecoveredDialogueBytes, summary.SharedDialogueSuffixBytes, summary.StorageCompactDialogue)
	}
	if summary.AutoWrappedDialogue > 0 {
		fmt.Fprintf(commandOutput, "Automatically wrapped dialogue records: %d (native row and width limits retained)\n", summary.AutoWrappedDialogue)
	}
	for _, cg := range summary.CustomGraphics {
		if cg.Applied {
			fmt.Fprintf(commandOutput, "Custom graphic %s (%s -> %s): %d pixels changed, mean dE=%.2f\n", cg.ID, cg.SourcePath, cg.File, cg.ChangedPixels, cg.MeanDeltaE)
			if cg.ClippedOpaquePixels > 0 {
				fmt.Fprintf(commandOutput, "WARNING: custom graphic %s has %d opaque pixels outside editable PS1 sprite boxes\n", cg.ID, cg.ClippedOpaquePixels)
			}
		}
	}
	if err = verifyFrozen(discInputs); err != nil {
		return err
	}
	if err = verifyFrozen(translationInputs); err != nil {
		return err
	}
	if err = verifyFrozen(imageInputs); err != nil {
		return err
	}
	var dest string
	if !preflight {
		dest = requested
		if dest == "" {
			dest, err = config.Output(root)
			if err != nil {
				return err
			}
		}
		dest, err = filepath.Abs(dest)
		if err != nil {
			return err
		}
		if err = config.SafeOutput(root, cue, dest); err != nil {
			return err
		}
		if err = guardOutputTracks(cue, dest); err != nil {
			return err
		}
	}
	source, iso, err := openDiscISO(info.Data, info.Sectors)
	if err != nil {
		return err
	}
	defer source.Close()
	relocated, err := fullenglish.PlanDialogueRelocations(iso, physical)
	if err != nil {
		return fmt.Errorf("dialogue allocation: %w", err)
	}
	plan := patchplan.Result{Files: make([]patchplan.FileResult, 0, len(physical))}
	for path, data := range physical {
		entry, ok := iso.Entries[path]
		if !ok || entry.IsDir {
			return fmt.Errorf("invalid ISO file extent: %s", path)
		}
		if entry.Size != int64(len(data)) {
			fmt.Fprintf(commandOutput, "Expanded dialogue: %s, %d → %d bytes\n", path, entry.Size, len(data))
			continue // checked by the relocation planner
		}
		var original bytes.Buffer
		if err = ps1.ReadFileTo(source, info.Sectors, entry.LBA, entry.Size, &original); err != nil {
			return err
		}
		plan.Files = append(plan.Files, patchplan.FileResult{Path: path, Size: len(data), OriginalSHA256: digest(original.Bytes()), PatchedSHA256: digest(data)})
	}
	sort.Slice(plan.Files, func(i, j int) bool { return plan.Files[i].Path < plan.Files[j].Path })
	if preflight {
		if err = verifyFrozen(discInputs); err != nil {
			return err
		}
		if err = verifyFrozen(translationInputs); err != nil {
			return err
		}
		if err = verifyFrozen(imageInputs); err != nil {
			return err
		}
		fmt.Fprintf(commandOutput, "Integrated English/N10/N20 preflight PASS: %d candidate game files; %d relocation sectors verified; gameplay RAM/DMA/IRQ safety still unverified\n", len(physical), len(relocated))
		return nil
	}
	// A TUI-created empty staging directory is allowed; an existing completed
	// image is replaced only on explicit --force and a verified prior snapshot.
	exists, err := os.Lstat(dest)
	var previous string
	emptyTarget := false
	if err == nil {
		if !exists.IsDir() || exists.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("unsafe output destination %s", dest)
		}
		contents, e := os.ReadDir(dest)
		if e != nil {
			return e
		}
		if len(contents) == 0 {
			emptyTarget = true
		} else {
			if !force {
				return fmt.Errorf("output already contains files, --force required after verification: %s", dest)
			}
			previous, e = auditCompletedBuild(cue, dest)
			if e != nil {
				return fmt.Errorf("existing build not verified; refusing replacement: %w", e)
			}
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(dest), 0700); err != nil {
		return err
	}
	stage, err := os.MkdirTemp(filepath.Dir(dest), ".tokimemo-integrated-stage-*")
	if err != nil {
		return err
	}
	stageIdentity, err := os.Lstat(stage)
	if err != nil {
		return err
	}
	defer cleanupOwnedBuildStage(stage, stageIdentity)
	fmt.Fprintln(commandOutput, "Step 2/3: copying original CUE/BIN tracks to temporary staging")
	dataTrack, err := stageCue(cue, info, stage)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(dataTrack, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	fmt.Fprintln(commandOutput, "Step 3/3: writing and verifying Form1 sectors, hashes, and prior output")
	sectors, e := writePlannedFiles(iso, f, plan, physical)
	if e == nil {
		var count int
		count, e = fullenglish.WriteDialogueRelocations(f, relocated)
		sectors += count
	}
	if e == nil {
		e = f.Sync()
	}
	if e == nil {
		e = fullenglish.VerifyDialogueRelocations(iso, f, physical)
	}
	closeErr := f.Close()
	if e != nil {
		return e
	}
	if closeErr != nil {
		return closeErr
	}
	if err = verifyFrozen(discInputs); err != nil {
		return err
	}
	if err = verifyFrozen(translationInputs); err != nil {
		return err
	}
	if err = verifyFrozen(imageInputs); err != nil {
		return err
	}
	if _, err = auditCompletedBuild(cue, stage); err != nil {
		return fmt.Errorf("staged image readback: %w", err)
	}
	// Confirm the actual staged Track 1 contains the complete, current TEL
	// greeting adapter. A source-only composition test cannot detect missing
	// or stale on-disc hooks; refuse publication on any mismatch.
	verifiedTEL, err := verifyStagedTELPAddress(dataTrack, info.Sectors, iso, physical)
	if err != nil {
		return fmt.Errorf("staged TEL greeting readback refused: %w", err)
	}
	// Bind the build log to the exact data-track bytes verified in staging.
	// The TUI may publish this staged result later; it does not change the data.
	builtTrackSHA256, err := diskSHA(dataTrack)
	if err != nil {
		return fmt.Errorf("staged Track 1 SHA-256: %w", err)
	}
	patchZipName, patchZipSize, patchZipSHA, err := writeStagedPatchBundleWithRoot(root, cue, info, stage, dataTrack)
	if err != nil {
		return fmt.Errorf("BPS patch archive: %w", err)
	}
	if previous != "" {
		current, e := auditCompletedBuild(cue, dest)
		if e != nil || current != previous {
			return errors.New("prior output changed during staging; refusing replacement")
		}
		if err = replaceBuildDirectory(stage, dest, previous, cue); err != nil {
			return err
		}
	} else if emptyTarget {
		// TUI builds inside an existing empty temporary output directory.
		// Publish the complete verified disc atomically, never file by file.
		if err = fullenglish.PublishIntoEmptyBuildDirectory(stage, dest); err != nil {
			return err
		}
	} else {
		if err = publishNativeDirectory(stage, dest); err != nil {
			return err
		}
	}
	fmt.Fprintf(commandOutput, "Verified staged TEL greeting hooks: %d\n", verifiedTEL)
	fmt.Fprintf(commandOutput, "Built Track 1 SHA-256: %s\n", builtTrackSHA256)
	fmt.Fprintf(commandOutput, "BPS patch archive: %s (%d bytes, SHA-256: %s)\n", patchZipName, patchZipSize, patchZipSHA)
	fmt.Fprintf(commandOutput, "Full English + N10/N20 Go build: %d verified files; %d rewritten sectors. No original, translation or saved-game changes. Runtime safety is NOT certified.\n", len(physical), sectors)
	return nil
}

// verifyStagedTELPAddress reads the physical staged sector data, never a
// project-side cache or synthetic planner output. The ISO extent was obtained
// from the already authenticated original source track.
func verifyStagedTELPAddress(track string, sectors int64, sourceISO *ps1.ISO, physical map[string][]byte) (int, error) {
	got, err := readStagedTELOverlay(track, sectors, sourceISO, physical)
	if err != nil {
		return 0, err
	}
	return n20arch.VerifyTELPAddressInstalled(got)
}

func readStagedTELOverlay(track string, sectors int64, sourceISO *ps1.ISO, physical map[string][]byte) ([]byte, error) {
	const telPath = "CDROM/EXEDIR/TEL.EXN"
	planned, ok := physical[telPath]
	if !ok || len(planned) != 196608 {
		return nil, errors.New("missing complete planned TEL overlay")
	}
	if sourceISO == nil {
		return nil, errors.New("missing authenticated ISO extents")
	}
	entry, ok := sourceISO.Entries[telPath]
	if !ok || entry.IsDir || entry.Size != int64(len(planned)) {
		return nil, errors.New("missing exact TEL ISO extent")
	}
	file, err := os.Open(track)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	st, err := file.Stat()
	if err != nil || !st.Mode().IsRegular() || st.Size() != sectors*ps1.SectorSize {
		return nil, errors.New("invalid staged data-track geometry")
	}
	var got bytes.Buffer
	if err = ps1.ReadFileTo(file, sectors, entry.LBA, entry.Size, &got); err != nil {
		return nil, err
	}
	if !bytes.Equal(got.Bytes(), planned) {
		return nil, errors.New("staged TEL bytes disagree with composed image")
	}
	return got.Bytes(), nil
}

// A failed replacement rollback may move the previous output image into the
// stage path. Never recursively remove a directory unless it remains the
// temporary directory created by this build.
func cleanupOwnedBuildStage(stage string, created os.FileInfo) {
	current, err := os.Lstat(stage)
	if err != nil || !os.SameFile(created, current) {
		return
	}
	_ = os.RemoveAll(stage)
}

func printDialogueLayout(summary fullenglish.CompositionSummary) {
	pairs, rows := 0, 0
	for _, l := range summary.DialogueLayouts {
		pairs += l.Pairs
		rows += len(l.CompactRows)
	}
	fmt.Fprintf(commandOutput, "Dialogue font: standard size, %d compact records, %d compact rows, %d narrow pairs (%d records for storage)\n", summary.CompactDialogue, rows, pairs, summary.StorageCompactDialogue)
}
