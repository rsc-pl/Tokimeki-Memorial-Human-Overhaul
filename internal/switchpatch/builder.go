package switchpatch

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const (
	// SwitchTitleID is the Nintendo Switch base title ID for
	// Tokimeki Memorial: Forever with You Emotional.
	SwitchTitleID = "01005F201D534000"

	globalBundleRel  = "Data/StreamingAssets/ab/sw/070ebd75fa14728b6efa688dcaf25b3ad6b53f60122957e823ae43d0d863df47.assetbundle"
	msgPackBundleRel = "Data/StreamingAssets/ab/sw/e083facb72f4a446401f94b7aef84b7c2d98864bee69341aa59b65771d429133.assetbundle"
	metadataRel      = "Data/Managed/Metadata/global-metadata.dat"
	eventdataRel     = "Data/StreamingAssets/ab/sw/eventdata"
)

// BuildOptions controls a Switch LayeredFS patch build.
type BuildOptions struct {
	RootDir         string // Repository root containing translation/
	RomFSDir        string // Extracted v1.1.0 Switch RomFS working directory
	OutputDir       string // Base output folder
	Layout          string // Output layout: "emulator" (default: romfs/ + exefs/*.pchtxt) or "atmosphere"
	PSFontHalfwidth bool   // Convert classic PSFont ASCII glyphs from 14px fullwidth to halfwidth
	VerifyRoundTrip bool   // Re-parse every written LayeredFS asset to guarantee structural integrity
}

// BuildReport summarizes what a Switch LayeredFS build patched.
type BuildReport struct {
	LayeredFSRoot         string
	EventBundlesTotal     int
	EventBundlesPatched   int
	EventStringsPatched   int
	EventStringsBySrc     map[string]int
	EventUntranslated     int
	UIStringsPatched      int
	PSFontGlyphsPatched   int
	TTFGlyphsPatched      int
	MsgPackPatched        int
	MetadataPatched       int
	UIPrefabTextsPatched  int
	UILetterSpacingZeroed int
	UILayoutsAdjusted     int
	ExeFSPatches          int
	LogosPatched            int
	ManualPagesPatched      int
	MinigameSplashesPatched int
	KaraokeSongsPatched     int
	LegalPatched            bool
	VersionBadge            string
	FilesWritten            int
}

// BuildLayeredFS compiles a Nintendo Switch Atmosphere LayeredFS overlay from
// translation/*.json and translation/switch/{templates,delta}.json.
func BuildLayeredFS(opts BuildOptions, log io.Writer) (*BuildReport, error) {
	if log == nil {
		log = io.Discard
	}
	if opts.RomFSDir == "" {
		opts.RomFSDir = filepath.Join(opts.RootDir, ".local", "switch", "work", "romfs")
	}
	if opts.OutputDir == "" {
		opts.OutputDir = filepath.Join(opts.RootDir, ".local", "build", "switch-english")
	}
	if opts.Layout == "" {
		opts.Layout = "emulator"
	}
	if opts.Layout != "emulator" && opts.Layout != "atmosphere" {
		return nil, fmt.Errorf("unsupported Switch output layout %q (want emulator or atmosphere)", opts.Layout)
	}

	if _, err := os.Stat(filepath.Join(opts.RomFSDir, metadataRel)); err != nil {
		return nil, fmt.Errorf("Switch RomFS inputs missing at %s (expected %s): %w", opts.RomFSDir, metadataRel, err)
	}

	valSum, err := ValidateSwitchCorpus(opts.RootDir)
	if err != nil {
		for _, e := range valSum.Errors {
			fmt.Fprintf(log, "  ERROR: %s\n", e)
		}
		return nil, err
	}
	if manSum, merr := ValidateSwitchManual(opts.RootDir); merr != nil {
		for _, e := range manSum.Errors {
			fmt.Fprintf(log, "  ERROR: %s\n", e)
		}
		return nil, merr
	}
	if spSum, serr := ValidateSwitchSplashes(opts.RootDir); serr != nil {
		for _, e := range spSum.Errors {
			fmt.Fprintf(log, "  ERROR: %s\n", e)
		}
		return nil, serr
	}
	if karSum, kerr := ValidateSwitchKaraoke(opts.RootDir); kerr != nil {
		for _, e := range karSum.Errors {
			fmt.Fprintf(log, "  ERROR: %s\n", e)
		}
		return nil, kerr
	}
	if legSum, lerr := ValidateSwitchLegal(opts.RootDir); lerr != nil {
		for _, e := range legSum.Errors {
			fmt.Fprintf(log, "  ERROR: %s\n", e)
		}
		return nil, lerr
	}
	resolver, err := LoadResolver(opts.RootDir)
	if err != nil {
		return nil, err
	}

	// Stage output atomically so an interrupted build never corrupts the previous overlay.
	outParent := filepath.Dir(opts.OutputDir)
	if err := os.MkdirAll(outParent, 0o755); err != nil {
		return nil, err
	}
	stageDir, err := os.MkdirTemp(outParent, ".switch-layeredfs-stage-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(stageDir)

	var romfsOut, finalRomfsRoot string
	if opts.Layout == "atmosphere" {
		romfsOut = filepath.Join(stageDir, "atmosphere", "contents", SwitchTitleID, "romfs")
		finalRomfsRoot = filepath.Join(opts.OutputDir, "atmosphere", "contents", SwitchTitleID, "romfs")
	} else {
		romfsOut = filepath.Join(stageDir, "romfs")
		finalRomfsRoot = filepath.Join(opts.OutputDir, "romfs")
	}
	rep := &BuildReport{
		LayeredFSRoot:     finalRomfsRoot,
		EventStringsBySrc: map[string]int{},
	}

	writtenSet := map[string]bool{}
	writeLayered := func(rel string, data []byte) error {
		dst := filepath.Join(romfsOut, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(dst, data, 0o644); err != nil {
			return err
		}
		if !writtenSet[dst] {
			writtenSet[dst] = true
			rep.FilesWritten++
		}
		return nil
	}

	// 1. Patch global.assetbundle (UIStringTbl.strd, PSFont VWF, and DF-HeiSeiMaruGothic-W4 TTF).
	fmt.Fprintln(log, "Patching global.assetbundle (UIStringTbl.strd, PSFont VWF & TTF)...")
	globalRaw, err := os.ReadFile(filepath.Join(opts.RomFSDir, filepath.FromSlash(globalBundleRel)))
	if err != nil {
		return nil, err
	}
	globalBundle, err := ParseUnityFS(globalRaw)
	if err != nil {
		return nil, fmt.Errorf("parsing global.assetbundle: %w", err)
	}
	var globalResS []byte
	for ni := range globalBundle.Nodes {
		if strings.HasSuffix(globalBundle.Nodes[ni].Path, ".resS") {
			globalResS = globalBundle.Nodes[ni].Data
			break
		}
	}
	globalDirty := false
	for ni := range globalBundle.Nodes {
		if strings.HasSuffix(globalBundle.Nodes[ni].Path, ".resS") {
			continue
		}
		sf, err := ParseSerializedFile(globalBundle.Nodes[ni].Data)
		if err != nil {
			return nil, fmt.Errorf("parsing global CAB: %w", err)
		}
		var psFontTexObj []byte
		for oi := range sf.Objects {
			obj := &sf.Objects[oi]
			if obj.ClassID == unityClassTexture2D {
				if tname, ok := readUnityName(obj.Data); ok && tname == "PSFont" {
					psFontTexObj = obj.Data
					break
				}
			}
		}
		cabDirty := false
		for oi := range sf.Objects {
			obj := &sf.Objects[oi]
			if obj.ClassID == unityClassTextAsset {
				name, payload, err := DecodeTextAsset(obj.Data)
				if err != nil || name != "UIStringTbl.strd" {
					continue
				}
				entries, err := ParseSTRL(payload)
				if err != nil {
					return nil, fmt.Errorf("parsing UIStringTbl.strd: %w", err)
				}
				changed := 0
				for idx, s := range entries {
					if repl, _, ok := resolver.ResolveUIString(idx, s); ok && repl != s {
						entries[idx] = repl
						changed++
					}
				}
				if changed > 0 {
					obj.Data = EncodeTextAsset(name, MarshalSTRL(entries))
					rep.UIStringsPatched = changed
					cabDirty = true
				}
			} else if obj.ClassID == unityClassFont && opts.PSFontHalfwidth {
				fname, _ := readUnityName(obj.Data)
				switch fname {
				case "PSFont":
					patchedFont, gcnt, err := PatchPSFontVWF(obj.Data, psFontTexObj, globalResS)
					if err == nil && gcnt > 0 {
						obj.Data = patchedFont
						rep.PSFontGlyphsPatched = gcnt
						cabDirty = true
					}
				case "DF-HeiSeiMaruGothic-W4":
					patchedTTF, gcnt, err := PatchTTFHalfwidthFullwidth(obj.Data)
					if err == nil && gcnt > 0 {
						obj.Data = patchedTTF
						rep.TTFGlyphsPatched = gcnt
						cabDirty = true
					}
				}
			}
		}
		if cabDirty {
			globalBundle.Nodes[ni].Data = sf.Marshal()
			globalDirty = true
		}
	}
	if globalDirty {
		outBytes, err := globalBundle.Marshal()
		if err != nil {
			return nil, fmt.Errorf("marshaling global.assetbundle: %w", err)
		}
		if opts.VerifyRoundTrip {
			if err := verifyBundleRoundTrip(outBytes); err != nil {
				return nil, fmt.Errorf("verifying global.assetbundle: %w", err)
			}
		}
		if err := writeLayered(globalBundleRel, outBytes); err != nil {
			return nil, err
		}
	}

	// 2. Patch master .msgpack bundle.
	fmt.Fprintln(log, "Patching master MessagePack tables...")
	mpRaw, err := os.ReadFile(filepath.Join(opts.RomFSDir, filepath.FromSlash(msgPackBundleRel)))
	if err != nil {
		return nil, err
	}
	mpBundle, err := ParseUnityFS(mpRaw)
	if err != nil {
		return nil, fmt.Errorf("parsing master msgpack bundle: %w", err)
	}
	mpDirty := false
	for ni := range mpBundle.Nodes {
		if strings.HasSuffix(mpBundle.Nodes[ni].Path, ".resS") {
			continue
		}
		sf, err := ParseSerializedFile(mpBundle.Nodes[ni].Data)
		if err != nil {
			return nil, fmt.Errorf("parsing master msgpack CAB: %w", err)
		}
		cabDirty := false
		for oi := range sf.Objects {
			obj := &sf.Objects[oi]
			if obj.ClassID != unityClassTextAsset {
				continue
			}
			name, payload, err := DecodeTextAsset(obj.Data)
			if err != nil || evsSkipMsgPackTables[name] || !strings.HasSuffix(name, ".msgpack") {
				continue
			}
			patchedMP, cnt, err := PatchMsgPack(payload, func(s string) (string, bool) {
				repl, _, ok := resolver.ResolveMsgPackString(name, s)
				return repl, ok
			})
			if err != nil {
				return nil, fmt.Errorf("patching %s: %w", name, err)
			}
			if cnt > 0 {
				obj.Data = EncodeTextAsset(name, patchedMP)
				rep.MsgPackPatched += cnt
				cabDirty = true
			}
		}
		if cabDirty {
			mpBundle.Nodes[ni].Data = sf.Marshal()
			mpDirty = true
		}
	}
	if mpDirty {
		outBytes, err := mpBundle.Marshal()
		if err != nil {
			return nil, fmt.Errorf("marshaling master msgpack bundle: %w", err)
		}
		if opts.VerifyRoundTrip {
			if err := verifyBundleRoundTrip(outBytes); err != nil {
				return nil, fmt.Errorf("verifying master msgpack bundle: %w", err)
			}
		}
		if err := writeLayered(msgPackBundleRel, outBytes); err != nil {
			return nil, err
		}
	}

	// 3. Patch global-metadata.dat.
	fmt.Fprintln(log, "Patching global-metadata.dat string literals...")
	metaRaw, err := os.ReadFile(filepath.Join(opts.RomFSDir, filepath.FromSlash(metadataRel)))
	if err != nil {
		return nil, err
	}
	metaPatched, metaCnt, err := PatchMetadataLiterals(metaRaw, func(index int, s string) (string, bool) {
		repl, _, ok := resolver.ResolveMetadataString(index, s)
		return repl, ok
	})
	if err != nil {
		return nil, fmt.Errorf("patching global-metadata.dat: %w", err)
	}
	if metaCnt > 0 {
		if opts.VerifyRoundTrip {
			if _, err := ParseMetadataLiterals(metaPatched); err != nil {
				return nil, fmt.Errorf("verifying patched global-metadata.dat: %w", err)
			}
		}
		if err := writeLayered(metadataRel, metaPatched); err != nil {
			return nil, err
		}
		rep.MetadataPatched = metaCnt
	}

	// 4. Patch eventdata/*.assetbundle (EVSC4.00 scripts).
	fmt.Fprintln(log, "Patching eventdata/*.assetbundle (EVSC4.00 scripts)...")
	evRoot := filepath.Join(opts.RomFSDir, filepath.FromSlash(eventdataRel))
	var evBundles []string
	err = filepath.WalkDir(evRoot, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && strings.HasSuffix(d.Name(), ".assetbundle") {
			evBundles = append(evBundles, path)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("scanning eventdata: %w", err)
	}
	sort.Strings(evBundles)
	rep.EventBundlesTotal = len(evBundles)

	for _, bp := range evBundles {
		folder := filepath.Base(filepath.Dir(bp))
		if folder == "99" {
			continue
		}
		raw, err := os.ReadFile(bp)
		if err != nil {
			return nil, err
		}
		bundle, err := ParseUnityFS(raw)
		if err != nil {
			return nil, fmt.Errorf("parsing %s: %w", bp, err)
		}
		bundleDirty := false
		for ni := range bundle.Nodes {
			if strings.HasSuffix(bundle.Nodes[ni].Path, ".resS") {
				continue
			}
			sf, err := ParseSerializedFile(bundle.Nodes[ni].Data)
			if err != nil {
				return nil, fmt.Errorf("parsing CAB in %s: %w", bp, err)
			}
			cabDirty := false
			for oi := range sf.Objects {
				obj := &sf.Objects[oi]
				if obj.ClassID != unityClassTextAsset {
					continue
				}
				name, payload, err := DecodeTextAsset(obj.Data)
				if err != nil || len(payload) < 8 || string(payload[:8]) != evscMagic {
					continue
				}
				patchedEV, cnt, err := PatchEVSC(payload, func(ref EVSCStringRef) (string, bool) {
					repl, src, ok := resolver.ResolveEVSC(folder, ref)
					if ok {
						rep.EventStringsBySrc[src]++
						return RewriteSwitchCharaTokens(repl), true
					}
					if src == "untranslated" {
						rep.EventUntranslated++
					}
					// Even on untranslated lines, rewrite [藤崎] -> [Fujisaki] inside ｛...｝
					// so CharacterSearchUtility resolves blood type, birthday, and call-name tokens.
					if rew := RewriteSwitchCharaTokens(ref.Text); rew != ref.Text {
						return rew, true
					}
					return "", false
				})
				if err != nil {
					return nil, fmt.Errorf("patching %s in %s: %w", name, bp, err)
				}
				if cnt > 0 {
					obj.Data = EncodeTextAsset(name, patchedEV)
					rep.EventStringsPatched += cnt
					cabDirty = true
				}
			}
			if cabDirty {
				bundle.Nodes[ni].Data = sf.Marshal()
				bundleDirty = true
			}
		}
		if bundleDirty {
			outBytes, err := bundle.Marshal()
			if err != nil {
				return nil, fmt.Errorf("marshaling %s: %w", bp, err)
			}
			if opts.VerifyRoundTrip {
				if err := verifyBundleRoundTrip(outBytes); err != nil {
					return nil, fmt.Errorf("verifying %s: %w", bp, err)
				}
			}
			rel, err := filepath.Rel(opts.RomFSDir, bp)
			if err != nil {
				return nil, err
			}
			if err := writeLayered(filepath.ToSlash(rel), outBytes); err != nil {
				return nil, err
			}
			rep.EventBundlesPatched++
		}
	}

	// 5. Patch title screen version badge (version.txt) and custom Switch UI graphics (graphics/switch/*.png).
	fmt.Fprintln(log, "Patching Switch UI graphics and version badge...")
	if err := patchSwitchTitleGraphics(opts, writeLayered, rep); err != nil {
		return nil, err
	}

	fmt.Fprintln(log, "Rendering Switch in-game manual pages...")
	if err := patchSwitchManual(opts, writeLayered, rep); err != nil {
		return nil, err
	}

	fmt.Fprintln(log, "Rendering Switch minigame splashes, magazine headers & warning screen...")
	if err := patchSwitchSplashes(opts, romfsOut, writeLayered, rep); err != nil {
		return nil, err
	}

	fmt.Fprintln(log, "Patching Switch karaoke lyrics and legal notices...")
	if err := patchSwitchKaraoke(opts, writeLayered, rep); err != nil {
		return nil, err
	}
	if err := patchSwitchLegal(opts, writeLayered, rep); err != nil {
		return nil, err
	}

	// 6. Patch UI prefabs (hardcoded UIText strings, UITextLetterSpacing, speaker & name-entry layouts).
	// Reads already-staged bundles from romfsOut when present so texture and prefab edits compose cleanly.
	fmt.Fprintln(log, "Patching UI prefabs (UIText strings, letter spacing & dialogue/name layouts)...")
	uiRoot := filepath.Join(opts.RomFSDir, "Data", "StreamingAssets", "ab", "sw", "ui")
	var uiBundles []string
	err = filepath.WalkDir(uiRoot, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && strings.HasSuffix(d.Name(), ".assetbundle") {
			uiBundles = append(uiBundles, path)
		}
		return nil
	})
	if err != nil && !os.IsNotExist(err) {
		return nil, fmt.Errorf("scanning ui bundles: %w", err)
	}
	sort.Strings(uiBundles)
	for _, bp := range uiBundles {
		rel, err := filepath.Rel(opts.RomFSDir, bp)
		if err != nil {
			return nil, err
		}
		relSlash := filepath.ToSlash(rel)
		if !isSwitchUIBundle(relSlash) {
			continue
		}
		srcPath := bp
		stagedPath := filepath.Join(romfsOut, filepath.FromSlash(relSlash))
		if _, statErr := os.Stat(stagedPath); statErr == nil {
			srcPath = stagedPath
		}
		raw, err := os.ReadFile(srcPath)
		if err != nil {
			return nil, err
		}
		bundle, err := ParseUnityFS(raw)
		if err != nil {
			return nil, fmt.Errorf("parsing %s: %w", relSlash, err)
		}
		bundleDirty := false
		for ni := range bundle.Nodes {
			np := bundle.Nodes[ni].Path
			if strings.HasSuffix(np, ".resS") || strings.HasSuffix(np, ".resource") {
				continue
			}
			sf, err := ParseSerializedFile(bundle.Nodes[ni].Data)
			if err != nil {
				continue
			}
			st, dirty := PatchUIPrefabSerializedFile(sf, relSlash, resolver)
			if dirty {
				bundle.Nodes[ni].Data = sf.Marshal()
				bundleDirty = true
				rep.UIPrefabTextsPatched += st.TextsPatched
				rep.UILetterSpacingZeroed += st.LetterSpacingsZeroed
				rep.UILayoutsAdjusted += st.LayoutsAdjusted
			}
		}
		if bundleDirty {
			outBytes, err := bundle.Marshal()
			if err != nil {
				return nil, fmt.Errorf("marshaling %s: %w", relSlash, err)
			}
			if opts.VerifyRoundTrip {
				if err := verifyBundleRoundTrip(outBytes); err != nil {
					return nil, fmt.Errorf("verifying %s: %w", relSlash, err)
				}
			}
			if err := writeLayered(relSlash, outBytes); err != nil {
				return nil, err
			}
		}
	}

	// 7. Emit Switch ExeFS patches from patches/switch/*.pchtxt.
	pchPatches, err := LoadSwitchPCHTXTPatches(opts.RootDir)
	if err != nil {
		return nil, fmt.Errorf("loading patches/switch/*.pchtxt: %w", err)
	}
	for _, pp := range pchPatches {
		if opts.Layout == "atmosphere" {
			ipsData, err := pp.MarshalIPS32()
			if err != nil {
				return nil, fmt.Errorf("compiling %s to IPS32: %w", pp.SourceFile, err)
			}
			ipsDst := filepath.Join(stageDir, "atmosphere", "exefs_patches", "tokimemo_en", pp.NSOBID+".ips")
			if err := os.MkdirAll(filepath.Dir(ipsDst), 0o755); err != nil {
				return nil, err
			}
			if err := os.WriteFile(ipsDst, ipsData, 0o644); err != nil {
				return nil, err
			}
			rep.FilesWritten++
		} else {
			pchDst := filepath.Join(stageDir, "exefs", pp.SourceFile)
			if err := os.MkdirAll(filepath.Dir(pchDst), 0o755); err != nil {
				return nil, err
			}
			if err := os.WriteFile(pchDst, pp.RawText, 0o644); err != nil {
				return nil, err
			}
			rep.FilesWritten++
		}
		rep.ExeFSPatches++
	}

	// Atomically promote staged LayeredFS directory to opts.OutputDir.
	if err := os.RemoveAll(opts.OutputDir); err != nil {
		return nil, err
	}
	if err := os.Rename(stageDir, opts.OutputDir); err != nil {
		return nil, err
	}
	return rep, nil
}

func verifyBundleRoundTrip(data []byte) error {
	b, err := ParseUnityFS(data)
	if err != nil {
		return err
	}
	for _, n := range b.Nodes {
		if strings.HasSuffix(n.Path, ".resS") {
			continue
		}
		sf, err := ParseSerializedFile(n.Data)
		if err != nil {
			return err
		}
		for _, o := range sf.Objects {
			if o.ClassID == unityClassTextAsset {
				_, payload, err := DecodeTextAsset(o.Data)
				if err != nil {
					return err
				}
				if len(payload) >= 8 && string(payload[:8]) == evscMagic {
					if _, err := ParseEVSCRefs(payload); err != nil {
						return err
					}
				} else if len(payload) >= 8 && string(payload[:8]) == strlMagic {
					if _, err := ParseSTRL(payload); err != nil {
						return err
					}
				}
			}
		}
	}
	return nil
}
