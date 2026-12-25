package graphics

import (
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"strings"
)

// CompositePart maps one 8bpp raw sprite sub-rectangle inside a game asset onto
// its assembled screen position.
type CompositePart struct {
	Label         string
	ScreenX       int
	ScreenY       int
	ChunkOffset   int
	Stride        int
	U, V, W, H    int
	Editable      bool
	OriginalCRC32 uint32
}

// CompositeSpec describes an assembled screen graphic composed from one or more
// 8bpp sprite parts sharing a single PlayStation CLUT.
type CompositeSpec struct {
	ID            string
	Description   string
	File          string
	SourcePath    string
	CLUTOffset    int
	CanvasWidth   int
	CanvasHeight  int
	HasMatte      bool
	MatteRGB      [3]uint8
	AllowedRanges [][2]uint8
	Parts         []CompositePart
}

// DefaultQuantizeOptions returns the recommended PS1 CLUT conversion options for spec.
func (s CompositeSpec) DefaultQuantizeOptions(dither bool) QuantizeOptions {
	return QuantizeOptions{
		Dither:        dither,
		HasMatte:      s.HasMatte,
		MatteRGB:      s.MatteRGB,
		AllowedRanges: s.AllowedRanges,
	}
}

// CompositeApplyStats reports conversion fidelity and bounds checks when
// applying a composite PNG back into its target game asset.
type CompositeApplyStats struct {
	Quantize            QuantizeStats
	ClippedOpaquePixels int
	ClippedBounds       image.Rectangle
	ChangedPixels       int
}

// BuiltinCompositeSpecs returns the supported editable composite game graphics.
func BuiltinCompositeSpecs() []CompositeSpec {
	return []CompositeSpec{
		{
			ID:           "title-logo",
			Description:  "Main title screen Japanese logo in CDROM/FUKUTEST/TITLE.NBN",
			File:         "CDROM/FUKUTEST/TITLE.NBN",
			SourcePath:   "graphics/title_logo.png",
			CLUTOffset:   0x4E000,
			CanvasWidth:  320,
			CanvasHeight: 240,
			HasMatte: true,
			MatteRGB: [3]uint8{255, 255, 255},
			// Restrict title-logo quantization to the logo's own CLUT #13 ramps
			// (cyan/purple, outline purple, pink/purple, green swoosh, and AA blends),
			// excluding unrelated menu blues, charcoal grays, and copyright shades.
			AllowedRanges: [][2]uint8{
				{32, 81},
				{96, 96},
				{104, 193},
				{194, 223},
				{233, 237},
				{240, 255},
			},
			Parts: []CompositePart{
				{Label: "lower-left", ScreenX: 40, ScreenY: 76, ChunkOffset: 0x5A200, Stride: 128, U: 0, V: 0, W: 128, H: 56, Editable: true, OriginalCRC32: 0xb07209de},
				{Label: "lower-tail-upper", ScreenX: 24, ScreenY: 132, ChunkOffset: 0x5A200, Stride: 128, U: 0, V: 112, W: 48, H: 16, Editable: true, OriginalCRC32: 0x4790eb13},
				{Label: "lower-tail-tip", ScreenX: 32, ScreenY: 148, ChunkOffset: 0x52200, Stride: 128, U: 96, V: 72, W: 16, H: 8, Editable: true, OriginalCRC32: 0x43000e23},
				{Label: "subtitle-left", ScreenX: 80, ScreenY: 134, ChunkOffset: 0x52200, Stride: 128, U: 0, V: 0, W: 128, H: 16, Editable: false, OriginalCRC32: 0x0bab6d23},
				{Label: "subtitle-f-top", ScreenX: 88, ScreenY: 126, ChunkOffset: 0x52200, Stride: 128, U: 72, V: 16, W: 16, H: 8, Editable: false, OriginalCRC32: 0x2a7950ca},
				{Label: "subtitle-right", ScreenX: 208, ScreenY: 134, ChunkOffset: 0x52200, Stride: 128, U: 0, V: 16, W: 72, H: 16, Editable: false, OriginalCRC32: 0x4940a79b},
				{Label: "subtitle-f-desc", ScreenX: 69, ScreenY: 150, ChunkOffset: 0x52200, Stride: 128, U: 88, V: 16, W: 16, H: 16, Editable: false, OriginalCRC32: 0xcbb878c3},
				{Label: "subtitle-th-top", ScreenX: 201, ScreenY: 126, ChunkOffset: 0x52200, Stride: 128, U: 72, V: 24, W: 16, H: 8, Editable: false, OriginalCRC32: 0x8247073f},
				{Label: "subtitle-h-top", ScreenX: 217, ScreenY: 126, ChunkOffset: 0x52200, Stride: 128, U: 104, V: 16, W: 8, H: 8, Editable: false, OriginalCRC32: 0xc4b1210f},
				{Label: "subtitle-y-desc", ScreenX: 225, ScreenY: 150, ChunkOffset: 0x52200, Stride: 128, U: 112, V: 16, W: 16, H: 16, Editable: false, OriginalCRC32: 0x697c73fb},
				{Label: "swoosh-mid", ScreenX: 176, ScreenY: 64, ChunkOffset: 0x52200, Stride: 128, U: 0, V: 48, W: 96, H: 16, Editable: true, OriginalCRC32: 0x85d625ae},
				{Label: "lower-right", ScreenX: 168, ScreenY: 76, ChunkOffset: 0x5A200, Stride: 128, U: 0, V: 56, W: 128, H: 56, Editable: true, OriginalCRC32: 0x3c7a0b4a},
				{Label: "upper-left", ScreenX: 16, ScreenY: 28, ChunkOffset: 0x52200, Stride: 128, U: 0, V: 80, W: 128, H: 48, Editable: true, OriginalCRC32: 0x11267ab5},
				{Label: "upper-right-top", ScreenX: 144, ScreenY: 28, ChunkOffset: 0x52200, Stride: 128, U: 0, V: 32, W: 32, H: 16, Editable: true, OriginalCRC32: 0x7c28fd7f},
				{Label: "upper-right-mid", ScreenX: 144, ScreenY: 44, ChunkOffset: 0x52200, Stride: 128, U: 32, V: 32, W: 32, H: 16, Editable: true, OriginalCRC32: 0xa955cd0c},
				{Label: "upper-right-bot", ScreenX: 144, ScreenY: 60, ChunkOffset: 0x52200, Stride: 128, U: 64, V: 32, W: 32, H: 16, Editable: true, OriginalCRC32: 0x1874ba7e},
				{Label: "swoosh-tip", ScreenX: 272, ScreenY: 59, ChunkOffset: 0x52200, Stride: 128, U: 96, V: 32, W: 32, H: 16, Editable: true, OriginalCRC32: 0x7563745d},
				{Label: "copyright-left", ScreenX: 64, ScreenY: 166, ChunkOffset: 0x52200, Stride: 128, U: 96, V: 48, W: 32, H: 8, Editable: false, OriginalCRC32: 0x22d61eb6},
				{Label: "copyright-mid", ScreenX: 96, ScreenY: 166, ChunkOffset: 0x52200, Stride: 128, U: 0, V: 64, W: 128, H: 8, Editable: false, OriginalCRC32: 0xb60b1c75},
				{Label: "copyright-right", ScreenX: 224, ScreenY: 166, ChunkOffset: 0x52200, Stride: 128, U: 96, V: 56, W: 32, H: 8, Editable: false, OriginalCRC32: 0x5525591c},
			},
		},
	}
}

// FindCompositeSpec looks up a built-in composite graphic specification by ID.
func FindCompositeSpec(id string) (CompositeSpec, bool) {
	needle := strings.ToLower(strings.TrimSpace(id))
	for _, spec := range BuiltinCompositeSpecs() {
		if spec.ID == needle {
			return spec, true
		}
	}
	return CompositeSpec{}, false
}

func validateCompositePart(data []byte, p CompositePart, checkCRC bool) error {
	if p.ChunkOffset < 0 || p.Stride <= 0 || p.U < 0 || p.V < 0 || p.W <= 0 || p.H <= 0 || p.U+p.W > p.Stride {
		return fmt.Errorf("composite part %q has invalid geometry", p.Label)
	}
	end := p.ChunkOffset + (p.V+p.H-1)*p.Stride + p.U + p.W
	if end > len(data) {
		return fmt.Errorf("composite part %q exceeds asset length %d", p.Label, len(data))
	}
	if !checkCRC || p.OriginalCRC32 == 0 {
		return nil
	}
	buf := make([]byte, 0, p.W*p.H)
	for y := 0; y < p.H; y++ {
		off := p.ChunkOffset + (p.V+y)*p.Stride + p.U
		buf = append(buf, data[off:off+p.W]...)
	}
	if got := crc32.ChecksumIEEE(buf); got != p.OriginalCRC32 {
		return fmt.Errorf("composite part %q original CRC32 %08x does not match expected %08x", p.Label, got, p.OriginalCRC32)
	}
	return nil
}

// ExportCompositeEditable assembles only the editable parts of spec from the
// unmodified game asset into an 8-bit indexed image carrying the real PS1 CLUT.
func ExportCompositeEditable(original []byte, spec CompositeSpec) (Indexed, error) {
	if spec.CLUTOffset < 0 || spec.CLUTOffset+PS1CLUTBytes > len(original) {
		return Indexed{}, fmt.Errorf("%s: CLUT offset 0x%x out of range", spec.ID, spec.CLUTOffset)
	}
	clut, err := DecodePS1CLUT(original[spec.CLUTOffset : spec.CLUTOffset+PS1CLUTBytes])
	if err != nil {
		return Indexed{}, err
	}
	pixels := make([]byte, spec.CanvasWidth*spec.CanvasHeight)
	for _, p := range spec.Parts {
		if err := validateCompositePart(original, p, true); err != nil {
			return Indexed{}, err
		}
		if !p.Editable {
			continue
		}
		for y := 0; y < p.H; y++ {
			sy := p.ScreenY + y
			if sy < 0 || sy >= spec.CanvasHeight {
				continue
			}
			srcRow := original[p.ChunkOffset+(p.V+y)*p.Stride+p.U : p.ChunkOffset+(p.V+y)*p.Stride+p.U+p.W]
			for x := 0; x < p.W; x++ {
				sx := p.ScreenX + x
				if sx < 0 || sx >= spec.CanvasWidth {
					continue
				}
				idx := srcRow[x]
				if idx != 0 && clut.Alpha[idx] != 0 {
					pixels[sy*spec.CanvasWidth+sx] = idx
				}
			}
		}
	}
	return Indexed{
		Width:   spec.CanvasWidth,
		Height:  spec.CanvasHeight,
		Pixels:  pixels,
		Palette: clut.Palette,
		Alpha:   clut.Alpha,
	}, nil
}

// RenderCompositePreview renders all parts of spec (editable and locked) over
// bg using the asset's real PS1 CLUT. When drawGuides is true, editable boxes
// are outlined in red and locked parts in blue.
func RenderCompositePreview(asset []byte, spec CompositeSpec, bg color.RGBA, drawGuides bool) (*image.RGBA, error) {
	if spec.CLUTOffset < 0 || spec.CLUTOffset+PS1CLUTBytes > len(asset) {
		return nil, fmt.Errorf("%s: CLUT offset 0x%x out of range", spec.ID, spec.CLUTOffset)
	}
	clut, err := DecodePS1CLUT(asset[spec.CLUTOffset : spec.CLUTOffset+PS1CLUTBytes])
	if err != nil {
		return nil, err
	}
	canvas := image.NewRGBA(image.Rect(0, 0, spec.CanvasWidth, spec.CanvasHeight))
	for y := 0; y < spec.CanvasHeight; y++ {
		for x := 0; x < spec.CanvasWidth; x++ {
			canvas.SetRGBA(x, y, bg)
		}
	}
	for _, p := range spec.Parts {
		if err := validateCompositePart(asset, p, false); err != nil {
			return nil, err
		}
		for y := 0; y < p.H; y++ {
			sy := p.ScreenY + y
			if sy < 0 || sy >= spec.CanvasHeight {
				continue
			}
			srcRow := asset[p.ChunkOffset+(p.V+y)*p.Stride+p.U : p.ChunkOffset+(p.V+y)*p.Stride+p.U+p.W]
			for x := 0; x < p.W; x++ {
				sx := p.ScreenX + x
				if sx < 0 || sx >= spec.CanvasWidth {
					continue
				}
				idx := srcRow[x]
				if idx == 0 || clut.Alpha[idx] == 0 {
					continue
				}
				rgb := clut.Palette[idx]
				canvas.SetRGBA(sx, sy, color.RGBA{rgb[0], rgb[1], rgb[2], 255})
			}
		}
	}
	if drawGuides {
		drawBox := func(x0, y0, w, h int, c color.RGBA) {
			x1, y1 := x0+w-1, y0+h-1
			for x := x0; x <= x1; x++ {
				if x >= 0 && x < spec.CanvasWidth {
					if y0 >= 0 && y0 < spec.CanvasHeight {
						canvas.SetRGBA(x, y0, c)
					}
					if y1 >= 0 && y1 < spec.CanvasHeight {
						canvas.SetRGBA(x, y1, c)
					}
				}
			}
			for y := y0; y <= y1; y++ {
				if y >= 0 && y < spec.CanvasHeight {
					if x0 >= 0 && x0 < spec.CanvasWidth {
						canvas.SetRGBA(x0, y, c)
					}
					if x1 >= 0 && x1 < spec.CanvasWidth {
						canvas.SetRGBA(x1, y, c)
					}
				}
			}
		}
		for _, p := range spec.Parts {
			if !p.Editable {
				drawBox(p.ScreenX, p.ScreenY, p.W, p.H, color.RGBA{0, 120, 235, 255})
			}
		}
		for _, p := range spec.Parts {
			if p.Editable {
				drawBox(p.ScreenX, p.ScreenY, p.W, p.H, color.RGBA{225, 30, 30, 255})
			}
		}
	}
	return canvas, nil
}

// ApplyCompositePNG quantizes img onto the PS1 CLUT from original and writes
// every editable part of spec into a copy of current without modifying any
// non-editable parts or unrelated bytes.
func ApplyCompositePNG(original, current []byte, img image.Image, spec CompositeSpec, opts QuantizeOptions) ([]byte, CompositeApplyStats, error) {
	if len(original) != len(current) {
		return nil, CompositeApplyStats{}, fmt.Errorf("%s: current asset size %d differs from original %d", spec.ID, len(current), len(original))
	}
	if spec.CLUTOffset < 0 || spec.CLUTOffset+PS1CLUTBytes > len(original) {
		return nil, CompositeApplyStats{}, fmt.Errorf("%s: CLUT offset 0x%x out of range", spec.ID, spec.CLUTOffset)
	}
	if img == nil {
		return nil, CompositeApplyStats{}, fmt.Errorf("%s: nil image", spec.ID)
	}
	bounds := img.Bounds()
	if bounds.Dx() != spec.CanvasWidth || bounds.Dy() != spec.CanvasHeight {
		return nil, CompositeApplyStats{}, fmt.Errorf("%s: PNG must be %dx%d, got %dx%d", spec.ID, spec.CanvasWidth, spec.CanvasHeight, bounds.Dx(), bounds.Dy())
	}
	for _, p := range spec.Parts {
		if err := validateCompositePart(original, p, true); err != nil {
			return nil, CompositeApplyStats{}, err
		}
	}
	clut, err := DecodePS1CLUT(original[spec.CLUTOffset : spec.CLUTOffset+PS1CLUTBytes])
	if err != nil {
		return nil, CompositeApplyStats{}, err
	}
	quantized, qstats, err := QuantizeToCLUT(img, clut, opts)
	if err != nil {
		return nil, CompositeApplyStats{}, err
	}

	// Assign each editable canvas coordinate to the topmost editable part in draw
	// order so overlapping editable regions do not leak hidden pixels underneath.
	topPart := make([]int, spec.CanvasWidth*spec.CanvasHeight)
	for i := range topPart {
		topPart[i] = -1
	}
	for pi, p := range spec.Parts {
		if !p.Editable {
			continue
		}
		for y := 0; y < p.H; y++ {
			sy := p.ScreenY + y
			if sy < 0 || sy >= spec.CanvasHeight {
				continue
			}
			for x := 0; x < p.W; x++ {
				sx := p.ScreenX + x
				if sx < 0 || sx >= spec.CanvasWidth {
					continue
				}
				topPart[sy*spec.CanvasWidth+sx] = pi
			}
		}
	}

	var stats CompositeApplyStats
	stats.Quantize = qstats
	minX, minY := spec.CanvasWidth, spec.CanvasHeight
	maxX, maxY := -1, -1
	for y := 0; y < spec.CanvasHeight; y++ {
		for x := 0; x < spec.CanvasWidth; x++ {
			pos := y*spec.CanvasWidth + x
			if quantized.Pixels[pos] != 0 && topPart[pos] == -1 {
				stats.ClippedOpaquePixels++
				if x < minX {
					minX = x
				}
				if y < minY {
					minY = y
				}
				if x > maxX {
					maxX = x
				}
				if y > maxY {
					maxY = y
				}
			}
		}
	}
	if stats.ClippedOpaquePixels > 0 {
		stats.ClippedBounds = image.Rect(minX, minY, maxX+1, maxY+1)
	}

	result := append([]byte(nil), current...)
	for pi, p := range spec.Parts {
		if !p.Editable {
			continue
		}
		for y := 0; y < p.H; y++ {
			sy := p.ScreenY + y
			dstRow := p.ChunkOffset + (p.V+y)*p.Stride + p.U
			for x := 0; x < p.W; x++ {
				sx := p.ScreenX + x
				var val byte
				if sx >= 0 && sx < spec.CanvasWidth && sy >= 0 && sy < spec.CanvasHeight {
					pos := sy*spec.CanvasWidth + sx
					if topPart[pos] == pi {
						val = quantized.Pixels[pos]
					}
				}
				if result[dstRow+x] != val {
					stats.ChangedPixels++
					result[dstRow+x] = val
				}
			}
		}
	}
	return result, stats, nil
}
