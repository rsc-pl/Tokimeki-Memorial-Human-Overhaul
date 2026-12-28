package fullenglish

import (
	"bytes"
	"errors"
	"fmt"
	"image/png"
	"os"
	"path/filepath"

	"tokimemo/internal/graphics"
	"tokimemo/internal/ps1"
)

// CustomGraphicSummary reports a composite PNG graphic processed during build.
type CustomGraphicSummary struct {
	ID                  string  `json:"id"`
	File                string  `json:"file"`
	SourcePath          string  `json:"source_path"`
	Applied             bool    `json:"applied"`
	ChangedPixels       int     `json:"changed_pixels"`
	OpaquePixels        int     `json:"opaque_pixels"`
	ExactMatches        int     `json:"exact_matches"`
	MappedPixels        int     `json:"mapped_pixels"`
	MeanDeltaE          float64 `json:"mean_delta_e"`
	MaxDeltaE           float64 `json:"max_delta_e"`
	ClippedOpaquePixels int     `json:"clipped_opaque_pixels,omitempty"`
}

// CustomGraphicInputPaths returns existing public custom-graphic PNG paths
// (and version.txt if present) that participate in the integrated build.
func CustomGraphicInputPaths(root string) []string {
	var paths []string
	for _, spec := range graphics.BuiltinCompositeSpecs() {
		p := filepath.Join(root, filepath.FromSlash(spec.SourcePath))
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			paths = append(paths, p)
		}
	}
	vp := filepath.Join(root, "version.txt")
	if info, err := os.Stat(vp); err == nil && !info.IsDir() {
		paths = append(paths, vp)
	}
	return paths
}

func composeCustomGraphics(root string, source fullISOReader, english map[string][]byte) ([]CustomGraphicSummary, error) {
	var summaries []CustomGraphicSummary
	for _, spec := range graphics.BuiltinCompositeSpecs() {
		fullPath := filepath.Join(root, filepath.FromSlash(spec.SourcePath))
		rawPNG, err := os.ReadFile(fullPath)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return nil, fmt.Errorf("custom graphic %s: %w", spec.ID, err)
		}
		img, err := png.Decode(bytes.NewReader(rawPNG))
		if err != nil {
			return nil, fmt.Errorf("custom graphic %s (%s): decode PNG: %w", spec.ID, spec.SourcePath, err)
		}
		original, err := source.ReadFile(spec.File)
		if err != nil {
			return nil, fmt.Errorf("custom graphic %s: read %s: %w", spec.ID, spec.File, err)
		}
		stock, err := graphics.ExportCompositeEditable(original, spec)
		if err != nil {
			return nil, fmt.Errorf("custom graphic %s: export stock baseline: %w", spec.ID, err)
		}
		clut, err := graphics.DecodePS1CLUT(original[spec.CLUTOffset : spec.CLUTOffset+graphics.PS1CLUTBytes])
		if err != nil {
			return nil, fmt.Errorf("custom graphic %s: decode CLUT: %w", spec.ID, err)
		}
		bounds := img.Bounds()
		if bounds.Dx() != spec.CanvasWidth || bounds.Dy() != spec.CanvasHeight {
			return nil, fmt.Errorf("custom graphic %s (%s): PNG must be %dx%d, got %dx%d", spec.ID, spec.SourcePath, spec.CanvasWidth, spec.CanvasHeight, bounds.Dx(), bounds.Dy())
		}
		qopts := spec.DefaultQuantizeOptions(false)
		quantized, qstats, err := graphics.QuantizeToCLUT(img, clut, qopts)
		if err != nil {
			return nil, fmt.Errorf("custom graphic %s: quantize PNG: %w", spec.ID, err)
		}
		// Keep unmodified exports byte-identical to the stock asset.
		if bytes.Equal(quantized.Pixels, stock.Pixels) {
			summaries = append(summaries, CustomGraphicSummary{
				ID:           spec.ID,
				File:         spec.File,
				SourcePath:   spec.SourcePath,
				Applied:      false,
				OpaquePixels: qstats.OpaquePixels,
				ExactMatches: qstats.ExactMatches,
				MappedPixels: qstats.MappedPixels,
				MeanDeltaE:   qstats.MeanDeltaE,
				MaxDeltaE:    qstats.MaxDeltaE,
			})
			continue
		}
		current, ok := english[spec.File]
		if !ok {
			current = append([]byte(nil), original...)
		}
		updated, stats, err := graphics.ApplyCompositePNG(original, current, img, spec, qopts)
		if err != nil {
			return nil, fmt.Errorf("custom graphic %s: %w", spec.ID, err)
		}
		if len(updated) >= 4 && updated[len(updated)-2] == 0x12 && updated[len(updated)-1] == 0x10 {
			if err := ps1.FixTailChecksum(updated); err != nil {
				return nil, fmt.Errorf("custom graphic %s: checksum: %w", spec.ID, err)
			}
		}
		english[spec.File] = updated
		summaries = append(summaries, CustomGraphicSummary{
			ID:                  spec.ID,
			File:                spec.File,
			SourcePath:          spec.SourcePath,
			Applied:             true,
			ChangedPixels:       stats.ChangedPixels,
			OpaquePixels:        stats.Quantize.OpaquePixels,
			ExactMatches:        stats.Quantize.ExactMatches,
			MappedPixels:        stats.Quantize.MappedPixels,
			MeanDeltaE:          stats.Quantize.MeanDeltaE,
			MaxDeltaE:           stats.Quantize.MaxDeltaE,
			ClippedOpaquePixels: stats.ClippedOpaquePixels,
		})
	}
	if ver, ok, err := graphics.ReadProjectVersion(root); err != nil {
		return nil, fmt.Errorf("reading version.txt: %w", err)
	} else if ok {
		label := graphics.FormatVersionBadge(ver)
		current, exists := english[graphics.PS1TitleNBNFile]
		if !exists {
			orig, err := source.ReadFile(graphics.PS1TitleNBNFile)
			if err != nil {
				return nil, fmt.Errorf("title version badge: read %s: %w", graphics.PS1TitleNBNFile, err)
			}
			current = append([]byte(nil), orig...)
		}
		updated, changed, err := graphics.ApplyPS1TitleVersionBadge(current, label)
		if err != nil {
			return nil, fmt.Errorf("title version badge: %w", err)
		}
		if changed > 0 {
			if len(updated) >= 4 && updated[len(updated)-2] == 0x12 && updated[len(updated)-1] == 0x10 {
				if err := ps1.FixTailChecksum(updated); err != nil {
					return nil, fmt.Errorf("title version badge: checksum: %w", err)
				}
			}
			english[graphics.PS1TitleNBNFile] = updated
			summaries = append(summaries, CustomGraphicSummary{
				ID:            "title-version-badge",
				File:          graphics.PS1TitleNBNFile,
				SourcePath:    "version.txt",
				Applied:       true,
				ChangedPixels: changed,
			})
		}
	}
	return summaries, nil
}
