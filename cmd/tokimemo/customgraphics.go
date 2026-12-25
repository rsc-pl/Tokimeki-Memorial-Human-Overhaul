package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"image/color"
	"image/png"
	"os"
	"path/filepath"

	"tokimemo/internal/graphics"
	"tokimemo/internal/ps1"
)

func readISOAsset(cue, isoPath string) ([]byte, error) {
	info, err := parseCue(cue)
	if err != nil {
		return nil, err
	}
	source, iso, err := openDiscISO(info.Data, info.Sectors)
	if err != nil {
		return nil, err
	}
	defer source.Close()
	entry, ok := iso.Entries[isoPath]
	if !ok || entry.IsDir {
		return nil, fmt.Errorf("ISO file %q not found in %s", isoPath, cue)
	}
	var buf bytes.Buffer
	if err := ps1.ReadFileTo(source, info.Sectors, entry.LBA, entry.Size, &buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func resolveCompositeSpecs(name string) ([]graphics.CompositeSpec, error) {
	if name == "" || name == "all" {
		return graphics.BuiltinCompositeSpecs(), nil
	}
	spec, ok := graphics.FindCompositeSpec(name)
	if !ok {
		return nil, fmt.Errorf("unknown composite graphic %q (available: title-logo)", name)
	}
	return []graphics.CompositeSpec{spec}, nil
}

func writePNGAtomic(dest string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(dest), 0755); err != nil {
		return err
	}
	tmp := dest + ".tmp"
	if err := os.WriteFile(tmp, data, 0644); err != nil {
		return err
	}
	return os.Rename(tmp, dest)
}

func cmdExportGraphics(root string, args []string) error {
	fs := flag.NewFlagSet("export-graphics", flag.ContinueOnError)
	fs.SetOutput(commandOutput)
	name := fs.String("name", "title-logo", "graphic preset to export (title-logo or all)")
	cueArg := fs.String("cue", "", "source game CUE path")
	force := fs.Bool("force", false, "overwrite existing editable PNG in graphics/")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 1 {
		return errors.New("usage: tokimemo export-graphics [--name title-logo|all] [--cue GAME.cue] [--force]")
	}
	explicit := *cueArg
	if explicit == "" && fs.NArg() == 1 {
		explicit = fs.Arg(0)
	}
	cue, err := cueChoice(root, explicit)
	if err != nil {
		return err
	}
	specs, err := resolveCompositeSpecs(*name)
	if err != nil {
		return err
	}
	workDir := filepath.Join(root, ".local", "graphics_work")
	for _, spec := range specs {
		original, err := readISOAsset(cue, spec.File)
		if err != nil {
			return err
		}
		editable, err := graphics.ExportCompositeEditable(original, spec)
		if err != nil {
			return err
		}
		clut, err := graphics.DecodePS1CLUT(original[spec.CLUTOffset : spec.CLUTOffset+graphics.PS1CLUTBytes])
		if err != nil {
			return err
		}
		guide, err := graphics.RenderCompositePreview(original, spec, color.RGBA{255, 255, 255, 255}, true)
		if err != nil {
			return err
		}
		swatch, err := graphics.RenderCLUTSwatch(clut)
		if err != nil {
			return err
		}

		editablePath := filepath.Join(root, filepath.FromSlash(spec.SourcePath))
		wroteEditable := false
		if _, statErr := os.Stat(editablePath); os.IsNotExist(statErr) || *force {
			var buf bytes.Buffer
			if err := graphics.WriteIndexed(&buf, editable); err != nil {
				return err
			}
			if err := writePNGAtomic(editablePath, buf.Bytes()); err != nil {
				return err
			}
			wroteEditable = true
		}

		guidePath := filepath.Join(workDir, spec.ID+"_guide.png")
		var guideBuf bytes.Buffer
		if err := png.Encode(&guideBuf, guide); err != nil {
			return err
		}
		if err := writePNGAtomic(guidePath, guideBuf.Bytes()); err != nil {
			return err
		}

		palettePath := filepath.Join(workDir, spec.ID+"_palette.png")
		var palBuf bytes.Buffer
		if err := png.Encode(&palBuf, swatch); err != nil {
			return err
		}
		if err := writePNGAtomic(palettePath, palBuf.Bytes()); err != nil {
			return err
		}

		if wroteEditable {
			fmt.Fprintf(commandOutput, "Exported editable PNG: %s (%dx%d, 256-color PS1 palette)\n", editablePath, spec.CanvasWidth, spec.CanvasHeight)
		} else {
			fmt.Fprintf(commandOutput, "Kept existing editable PNG: %s (pass --force to reset from ROM)\n", editablePath)
		}
		fmt.Fprintf(commandOutput, "Visual guide (red=editable, blue=locked): %s\n", guidePath)
		fmt.Fprintf(commandOutput, "PS1 CLUT swatch: %s\n", palettePath)
	}
	return nil
}

func cmdPreviewGraphics(root string, args []string) error {
	fs := flag.NewFlagSet("preview-graphics", flag.ContinueOnError)
	fs.SetOutput(commandOutput)
	name := fs.String("name", "title-logo", "graphic preset to preview (title-logo or all)")
	cueArg := fs.String("cue", "", "source game CUE path")
	dither := fs.Bool("dither", false, "enable Floyd-Steinberg dithering during PS1 CLUT conversion")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 1 {
		return errors.New("usage: tokimemo preview-graphics [--name title-logo|all] [--cue GAME.cue] [--dither]")
	}
	explicit := *cueArg
	if explicit == "" && fs.NArg() == 1 {
		explicit = fs.Arg(0)
	}
	cue, err := cueChoice(root, explicit)
	if err != nil {
		return err
	}
	specs, err := resolveCompositeSpecs(*name)
	if err != nil {
		return err
	}
	workDir := filepath.Join(root, ".local", "graphics_work")
	for _, spec := range specs {
		editablePath := filepath.Join(root, filepath.FromSlash(spec.SourcePath))
		rawPNG, err := os.ReadFile(editablePath)
		if err != nil {
			return fmt.Errorf("read %s (run export-graphics first): %w", spec.SourcePath, err)
		}
		img, err := png.Decode(bytes.NewReader(rawPNG))
		if err != nil {
			return fmt.Errorf("decode %s: %w", spec.SourcePath, err)
		}
		original, err := readISOAsset(cue, spec.File)
		if err != nil {
			return err
		}
		patched, stats, err := graphics.ApplyCompositePNG(original, original, img, spec, spec.DefaultQuantizeOptions(*dither))
		if err != nil {
			return err
		}
		preview, err := graphics.RenderCompositePreview(patched, spec, color.RGBA{255, 255, 255, 255}, false)
		if err != nil {
			return err
		}
		previewPath := filepath.Join(workDir, spec.ID+"_ps1_preview.png")
		var buf bytes.Buffer
		if err := png.Encode(&buf, preview); err != nil {
			return err
		}
		if err := writePNGAtomic(previewPath, buf.Bytes()); err != nil {
			return err
		}
		exactPct := 100.0
		if stats.Quantize.OpaquePixels > 0 {
			exactPct = float64(stats.Quantize.ExactMatches) * 100.0 / float64(stats.Quantize.OpaquePixels)
		}
		fmt.Fprintf(commandOutput, "Graphic %s (%s):\n", spec.ID, spec.SourcePath)
		fmt.Fprintf(commandOutput, "  Opaque pixels: %d (exact PS1 palette: %d [%.1f%%], mapped: %d)\n", stats.Quantize.OpaquePixels, stats.Quantize.ExactMatches, exactPct, stats.Quantize.MappedPixels)
		fmt.Fprintf(commandOutput, "  Color error (CIELAB): mean dE=%.2f, max dE=%.2f\n", stats.Quantize.MeanDeltaE, stats.Quantize.MaxDeltaE)
		fmt.Fprintf(commandOutput, "  Changed pixels in %s: %d\n", spec.File, stats.ChangedPixels)
		if stats.ClippedOpaquePixels > 0 {
			fmt.Fprintf(commandOutput, "  WARNING: %d opaque pixels lie outside editable PS1 sprite boxes (bounds %v) and will be clipped!\n", stats.ClippedOpaquePixels, stats.ClippedBounds)
		} else {
			fmt.Fprintln(commandOutput, "  Bounds check: OK (all opaque pixels are inside editable PS1 sprite boxes)")
		}
		fmt.Fprintf(commandOutput, "  PS1 preview written to: %s\n", previewPath)
	}
	return nil
}
