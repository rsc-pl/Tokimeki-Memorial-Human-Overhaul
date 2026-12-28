package main

import (
	"errors"
	"flag"
	"fmt"
	"path/filepath"

	"tokimemo/internal/switchpatch"
)

func cmdSwitchValidate(root string, args []string) error {
	fs := flag.NewFlagSet("switch-validate", flag.ContinueOnError)
	fs.SetOutput(commandOutput)
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return errors.New("usage: tokimemo switch-validate")
	}
	sum, err := switchpatch.ValidateSwitchCorpus(root)
	say("Templates", fmt.Sprintf("%d translated / %d total", sum.TemplatesTranslated, sum.TemplatesTotal))
	say("Delta", fmt.Sprintf("%d translated / %d total", sum.DeltaTranslated, sum.DeltaTotal))
	if err != nil {
		for _, e := range sum.Errors {
			fmt.Fprintf(commandOutput, "  ERROR: %s\n", e)
		}
		return err
	}
	manSum, manErr := switchpatch.ValidateSwitchManual(root)
	if manSum.PagesTotal > 0 {
		say("Manual", fmt.Sprintf("%d pages / %d text boxes (translation/switch/manual.json)", manSum.PagesTotal, manSum.BoxesTotal))
	}
	if manErr != nil {
		for _, e := range manSum.Errors {
			fmt.Fprintf(commandOutput, "  ERROR: %s\n", e)
		}
		return manErr
	}
	spSum, spErr := switchpatch.ValidateSwitchSplashes(root)
	if spSum.PagesTotal > 0 {
		say("Splashes", fmt.Sprintf("%d textures / %d text boxes (translation/switch/minigame_splashes.json)", spSum.PagesTotal, spSum.BoxesTotal))
	}
	if spErr != nil {
		for _, e := range spSum.Errors {
			fmt.Fprintf(commandOutput, "  ERROR: %s\n", e)
		}
		return spErr
	}
	karSum, karErr := switchpatch.ValidateSwitchKaraoke(root)
	if karSum.SongsTotal > 0 {
		say("Karaoke", fmt.Sprintf("%d songs / %d translated of %d lines (translation/switch/karaoke.json)", karSum.SongsTotal, karSum.LinesTranslated, karSum.LinesTotal))
	}
	if karErr != nil {
		for _, e := range karSum.Errors {
			fmt.Fprintf(commandOutput, "  ERROR: %s\n", e)
		}
		return karErr
	}
	legSum, legErr := switchpatch.ValidateSwitchLegal(root)
	if legSum.Present {
		status := "empty"
		if legSum.Translated {
			status = "translated"
		}
		say("Legal", fmt.Sprintf("%s (translation/switch/legal.json)", status))
	}
	if legErr != nil {
		for _, e := range legSum.Errors {
			fmt.Fprintf(commandOutput, "  ERROR: %s\n", e)
		}
		return legErr
	}
	return nil
}

func cmdSwitchBuild(root string, args []string) error {
	fs := flag.NewFlagSet("switch-build", flag.ContinueOnError)
	fs.SetOutput(commandOutput)
	romfsDir := fs.String("romfs", "", "extracted Switch v1.1.0 RomFS directory (default .local/switch/work/romfs)")
	outDir := fs.String("out", "", "output directory for Switch mod (default .local/build/switch-english)")
	layout := fs.String("layout", "emulator", "output mod layout: emulator (romfs/ + exefs/*.pchtxt) or atmosphere")
	psFontHalf := fs.Bool("psfont-halfwidth", true, "adjust classic PSFont ASCII glyphs from 14px fullwidth to halfwidth")
	verify := fs.Bool("verify", true, "verify round-trip parsing of every generated bundle and metadata file")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return errors.New("usage: tokimemo switch-build [--romfs DIR] [--out DIR] [--layout=emulator|atmosphere] [--psfont-halfwidth=true|false] [--verify=true|false]")
	}

	opts := switchpatch.BuildOptions{
		RootDir:         root,
		RomFSDir:        *romfsDir,
		OutputDir:       *outDir,
		Layout:          *layout,
		PSFontHalfwidth: *psFontHalf,
		VerifyRoundTrip: *verify,
	}
	if opts.RomFSDir == "" {
		opts.RomFSDir = filepath.Join(root, ".local", "switch", "work", "romfs")
	}
	if opts.OutputDir == "" {
		opts.OutputDir = filepath.Join(root, ".local", "build", "switch-english")
	}

	say("Title ID", switchpatch.SwitchTitleID)
	say("Layout", opts.Layout)
	say("Switch RomFS", opts.RomFSDir)
	say("Output", opts.OutputDir)

	rep, err := switchpatch.BuildLayeredFS(opts, commandOutput)
	if err != nil {
		return err
	}
	say("LayeredFS", rep.LayeredFSRoot)
	say("Event bundles", fmt.Sprintf("%d patched / %d total", rep.EventBundlesPatched, rep.EventBundlesTotal))
	say("Event lines", fmt.Sprintf("%d patched (ps1_1to1=%d, ps1_girl_dict=%d, ps1_multiline=%d, template=%d, delta=%d; untranslated=%d)",
		rep.EventStringsPatched,
		rep.EventStringsBySrc["ps1_1to1"],
		rep.EventStringsBySrc["ps1_girl_dict"],
		rep.EventStringsBySrc["ps1_multiline"],
		rep.EventStringsBySrc["template"],
		rep.EventStringsBySrc["delta"],
		rep.EventUntranslated))
	say("UI strings", fmt.Sprintf("%d patched (UIStringTbl.strd)", rep.UIStringsPatched))
	say("PSFont VWF", fmt.Sprintf("%d glyphs adjusted (ASCII + fullwidth + quotes + spaces)", rep.PSFontGlyphsPatched))
	if rep.TTFGlyphsPatched > 0 {
		say("NewFont TTF", fmt.Sprintf("%d fullwidth glyphs remapped to halfwidth (DF-HeiSeiMaruGothic-W4)", rep.TTFGlyphsPatched))
	}
	say("MsgPack", fmt.Sprintf("%d strings patched", rep.MsgPackPatched))
	say("Metadata", fmt.Sprintf("%d literals patched (global-metadata.dat)", rep.MetadataPatched))
	say("UI prefabs", fmt.Sprintf("%d UIText strings, %d letter-spacings zeroed, %d layouts adjusted", rep.UIPrefabTextsPatched, rep.UILetterSpacingZeroed, rep.UILayoutsAdjusted))
	if rep.ExeFSPatches > 0 {
		if opts.Layout == "atmosphere" {
			say("ExeFS patches", fmt.Sprintf("%d .pchtxt compiled to Atmosphere IPS32", rep.ExeFSPatches))
		} else {
			say("ExeFS patches", fmt.Sprintf("%d .pchtxt written to exefs/", rep.ExeFSPatches))
		}
	}
	if rep.VersionBadge != "" {
		say("Version badge", fmt.Sprintf("%s (title screen bottom-right)", rep.VersionBadge))
	}
	if rep.LogosPatched > 0 {
		say("Switch UI PNGs", fmt.Sprintf("%d textures updated from graphics/switch/", rep.LogosPatched))
	}
	if rep.ManualPagesPatched > 0 {
		say("Manual pages", fmt.Sprintf("%d textures rendered from translation/switch/manual.json", rep.ManualPagesPatched))
	}
	if rep.MinigameSplashesPatched > 0 {
		say("Splashes", fmt.Sprintf("%d textures rendered from translation/switch/minigame_splashes.json", rep.MinigameSplashesPatched))
	}
	if rep.KaraokeSongsPatched > 0 {
		say("Karaoke", fmt.Sprintf("%d songs patched from translation/switch/karaoke.json", rep.KaraokeSongsPatched))
	}
	if rep.LegalPatched {
		say("Legal", "legal0000 patched from translation/switch/legal.json")
	}
	say("Files written", fmt.Sprintf("%d", rep.FilesWritten))
	return nil
}

func cmdSwitchExportGraphics(root string, args []string) error {
	fs := flag.NewFlagSet("switch-export-graphics", flag.ContinueOnError)
	fs.SetOutput(commandOutput)
	romfsDir := fs.String("romfs", "", "extracted Switch v1.1.0 RomFS directory (default .local/switch/work/romfs)")
	outDir := fs.String("out", "", "output directory for editable Switch PNGs (default graphics/switch)")
	overwrite := fs.Bool("overwrite", false, "overwrite existing PNG files in graphics/switch (default false preserves edited art)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return errors.New("usage: tokimemo switch-export-graphics [--romfs DIR] [--out DIR] [--overwrite=false|true]")
	}
	rdir := *romfsDir
	if rdir == "" {
		rdir = filepath.Join(root, ".local", "switch", "work", "romfs")
	}
	odir := *outDir
	if odir == "" {
		odir = filepath.Join(root, "graphics", "switch")
	}
	exported, skipped, err := switchpatch.ExportSwitchGraphics(rdir, odir, *overwrite)
	if err != nil {
		return err
	}
	for _, p := range exported {
		say("Exported", p)
	}
	for _, p := range skipped {
		say("Preserved", p)
	}
	extraWritten, err := switchpatch.ExportSwitchKaraokeAndLegal(rdir, root, *overwrite)
	if err != nil {
		return err
	}
	for _, p := range extraWritten {
		say("Exported", p)
	}
	return nil
}

func cmdSwitchPreviewManual(root string, args []string) error {
	fs := flag.NewFlagSet("switch-preview-manual", flag.ContinueOnError)
	fs.SetOutput(commandOutput)
	romfsDir := fs.String("romfs", "", "extracted Switch v1.1.0 RomFS directory (default .local/switch/work/romfs)")
	outDir := fs.String("out", "", "output directory for rendered manual previews (default .local/build/switch-manual-preview)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return errors.New("usage: tokimemo switch-preview-manual [--romfs DIR] [--out DIR]")
	}
	rdir := *romfsDir
	if rdir == "" {
		rdir = filepath.Join(root, ".local", "switch", "work", "romfs")
	}
	odir := *outDir
	if odir == "" {
		odir = filepath.Join(root, ".local", "build", "switch-manual-preview")
	}
	written, err := switchpatch.RenderSwitchManualPreviews(root, rdir, odir)
	if err != nil {
		return err
	}
	say("Rendered", fmt.Sprintf("%d manual previews into %s", len(written), odir))
	spDir := filepath.Join(odir, "splashes")
	spWritten, err := switchpatch.RenderSwitchSplashPreviews(root, spDir)
	if err != nil {
		return err
	}
	if len(spWritten) > 0 {
		say("Rendered", fmt.Sprintf("%d splash previews into %s", len(spWritten), spDir))
	}
	return nil
}
