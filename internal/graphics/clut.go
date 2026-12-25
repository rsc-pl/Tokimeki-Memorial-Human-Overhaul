package graphics

import (
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"math"
)

// PS1CLUTBytes is the byte length of one 256-entry 15-bit BGR PlayStation CLUT.
const PS1CLUTBytes = 512

// CLUT stores a decoded 256-entry PlayStation 15-bit BGR color lookup table.
type CLUT struct {
	Palette [][3]uint8
	Alpha   []uint8
	Raw     []uint16
}

// QuantizeOptions controls PNG-to-CLUT color conversion.
// When HasMatte is set, semi-transparent pixels (0 < A < 255) are composited
// against MatteRGB before CLUT matching so anti-aliased edges map cleanly onto
// the CLUT's lightened blend ramps; if the matte color itself is perceptually
// closer than any opaque CLUT entry, transparent index 0 is chosen instead.
// When AllowedRanges is non-empty, only CLUT indices inside those inclusive
// [min, max] ranges are considered for opaque pixels.
type QuantizeOptions struct {
	Dither         bool
	AlphaThreshold uint8
	HasMatte       bool
	MatteRGB       [3]uint8
	AllowedRanges  [][2]uint8
}

// QuantizeStats summarizes how faithfully an image mapped onto a PS1 CLUT.
type QuantizeStats struct {
	OpaquePixels      int
	TransparentPixels int
	ExactMatches      int
	MappedPixels      int
	MeanDeltaE        float64
	MaxDeltaE         float64
}

type labColor struct {
	l, a, b float64
}

// DecodePS1CLUT decodes a 256-color little-endian 15-bit BGR PlayStation CLUT.
// Color value 0x0000 and index 0 are treated as transparent.
func DecodePS1CLUT(raw []byte) (CLUT, error) {
	if len(raw) < PS1CLUTBytes {
		return CLUT{}, fmt.Errorf("CLUT data truncated: need %d bytes, got %d", PS1CLUTBytes, len(raw))
	}
	out := CLUT{
		Palette: make([][3]uint8, 256),
		Alpha:   make([]uint8, 256),
		Raw:     make([]uint16, 256),
	}
	for i := 0; i < 256; i++ {
		c := binary.LittleEndian.Uint16(raw[i*2 : i*2+2])
		out.Raw[i] = c
		r := uint8(((int(c&31) * 255) + 15) / 31)
		g := uint8(((int((c>>5)&31) * 255) + 15) / 31)
		b := uint8(((int((c>>10)&31) * 255) + 15) / 31)
		out.Palette[i] = [3]uint8{r, g, b}
		if i == 0 || c == 0 {
			out.Alpha[i] = 0
		} else {
			out.Alpha[i] = 255
		}
	}
	return out, nil
}

func srgbToLinear(v uint8) float64 {
	c := float64(v) / 255.0
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func labPivot(t float64) float64 {
	const eps = 216.0 / 24389.0
	const kappa = 24389.0 / 27.0
	if t > eps {
		return math.Cbrt(t)
	}
	return (kappa*t + 16.0) / 116.0
}

func rgbToLab(r, g, b uint8) labColor {
	rl := srgbToLinear(r)
	gl := srgbToLinear(g)
	bl := srgbToLinear(b)
	x := (0.4124564*rl + 0.3575761*gl + 0.1804375*bl) / 0.95047
	y := 0.2126729*rl + 0.7151522*gl + 0.0721750*bl
	z := (0.0193339*rl + 0.1191920*gl + 0.9503041*bl) / 1.08883
	fx := labPivot(x)
	fy := labPivot(y)
	fz := labPivot(z)
	return labColor{
		l: 116.0*fy - 16.0,
		a: 500.0 * (fx - fy),
		b: 200.0 * (fy - fz),
	}
}

func deltaE(x, y labColor) float64 {
	dl := x.l - y.l
	da := x.a - y.a
	db := x.b - y.b
	return math.Sqrt(dl*dl + da*da + db*db)
}

func clampByte(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(math.Round(v))
}

// QuantizeToCLUT converts any Go image (RGB, RGBA, grayscale, or indexed) into
// an 8-bit indexed image using the exact colors of a PlayStation CLUT.
// Transparent pixels map to index 0; opaque pixels prefer exact palette matches
// and otherwise choose the closest perceptual CIELAB entry.
func QuantizeToCLUT(img image.Image, clut CLUT, opts QuantizeOptions) (Indexed, QuantizeStats, error) {
	if img == nil {
		return Indexed{}, QuantizeStats{}, fmt.Errorf("nil image")
	}
	if len(clut.Palette) != 256 || len(clut.Alpha) != 256 || len(clut.Raw) != 256 {
		return Indexed{}, QuantizeStats{}, fmt.Errorf("CLUT must have 256 entries")
	}
	threshold := opts.AlphaThreshold
	if threshold == 0 {
		if opts.HasMatte {
			threshold = 1
		} else {
			threshold = 128
		}
	}
	var matteLab labColor
	if opts.HasMatte {
		matteLab = rgbToLab(opts.MatteRGB[0], opts.MatteRGB[1], opts.MatteRGB[2])
	}
	blendMatte := func(c color.NRGBA) (uint8, uint8, uint8) {
		if !opts.HasMatte || c.A == 255 {
			return c.R, c.G, c.B
		}
		a := uint32(c.A)
		inv := 255 - a
		r := uint8((uint32(c.R)*a + uint32(opts.MatteRGB[0])*inv + 127) / 255)
		g := uint8((uint32(c.G)*a + uint32(opts.MatteRGB[1])*inv + 127) / 255)
		b := uint8((uint32(c.B)*a + uint32(opts.MatteRGB[2])*inv + 127) / 255)
		return r, g, b
	}
	bounds := img.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	if w <= 0 || h <= 0 || w > 32768 || h > 32768 || int64(w)*int64(h) > 128<<20 {
		return Indexed{}, QuantizeStats{}, fmt.Errorf("invalid image dimensions %dx%d", w, h)
	}

	var allowed [256]bool
	if len(opts.AllowedRanges) == 0 {
		for i := 1; i < 256; i++ {
			allowed[i] = true
		}
	} else {
		for _, r := range opts.AllowedRanges {
			lo, hi := int(r[0]), int(r[1])
			if lo > hi {
				lo, hi = hi, lo
			}
			for i := lo; i <= hi; i++ {
				if i > 0 && i < 256 {
					allowed[i] = true
				}
			}
		}
	}

	exact := make(map[[3]uint8]byte, 256)
	opaqueIndices := make([]byte, 0, 256)
	opaqueLab := make([]labColor, 0, 256)
	for i := 1; i < 256; i++ {
		if !allowed[i] || clut.Alpha[i] == 0 {
			continue
		}
		rgb := clut.Palette[i]
		if _, exists := exact[rgb]; !exists {
			exact[rgb] = byte(i)
		}
		opaqueIndices = append(opaqueIndices, byte(i))
		opaqueLab = append(opaqueLab, rgbToLab(rgb[0], rgb[1], rgb[2]))
	}
	if len(opaqueIndices) == 0 {
		return Indexed{}, QuantizeStats{}, fmt.Errorf("CLUT contains no opaque colors")
	}

	paletted, isPaletted := img.(*image.Paletted)
	var palRGBA []color.NRGBA
	if isPaletted {
		palRGBA = make([]color.NRGBA, len(paletted.Palette))
		for i, c := range paletted.Palette {
			palRGBA[i] = color.NRGBAModel.Convert(c).(color.NRGBA)
		}
	}

	pixels := make([]byte, w*h)
	var stats QuantizeStats
	var sumDeltaE float64

	labCache := make(map[[3]uint8]struct {
		idx byte
		de  float64
	}, 1024)

	nearest := func(r, g, b uint8) (byte, float64, bool) {
		key := [3]uint8{r, g, b}
		if idx, ok := exact[key]; ok {
			return idx, 0, true
		}
		if hit, ok := labCache[key]; ok {
			return hit.idx, hit.de, false
		}
		target := rgbToLab(r, g, b)
		bestIdx := opaqueIndices[0]
		bestDE := math.MaxFloat64
		for i, candidate := range opaqueLab {
			d := deltaE(target, candidate)
			if d < bestDE {
				bestDE = d
				bestIdx = opaqueIndices[i]
			}
		}
		labCache[key] = struct {
			idx byte
			de  float64
		}{idx: bestIdx, de: bestDE}
		return bestIdx, bestDE, false
	}

	// Extract floating-point sRGB buffers when dithering is enabled.
	var rBuf, gBuf, bBuf []float64
	var opaqueMask []bool
	if opts.Dither {
		rBuf = make([]float64, w*h)
		gBuf = make([]float64, w*h)
		bBuf = make([]float64, w*h)
		opaqueMask = make([]bool, w*h)
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				c := color.NRGBAModel.Convert(img.At(bounds.Min.X+x, bounds.Min.Y+y)).(color.NRGBA)
				pos := y*w + x
				if c.A >= threshold {
					r, g, b := blendMatte(c)
					if opts.HasMatte && c.A < 255 {
						_, de, isExact := nearest(r, g, b)
						if !isExact && deltaE(rgbToLab(r, g, b), matteLab) < de {
							continue
						}
					}
					opaqueMask[pos] = true
					rBuf[pos] = float64(r)
					gBuf[pos] = float64(g)
					bBuf[pos] = float64(b)
				}
			}
		}
	}

	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			pos := y*w + x
			if opts.Dither {
				if !opaqueMask[pos] {
					pixels[pos] = 0
					stats.TransparentPixels++
					continue
				}
				stats.OpaquePixels++
				cr := clampByte(rBuf[pos])
				cg := clampByte(gBuf[pos])
				cb := clampByte(bBuf[pos])
				idx, de, isExact := nearest(cr, cg, cb)
				pixels[pos] = idx
				if isExact {
					stats.ExactMatches++
				} else {
					stats.MappedPixels++
					sumDeltaE += de
					if de > stats.MaxDeltaE {
						stats.MaxDeltaE = de
					}
				}
				chosen := clut.Palette[idx]
				er := rBuf[pos] - float64(chosen[0])
				eg := gBuf[pos] - float64(chosen[1])
				eb := bBuf[pos] - float64(chosen[2])
				spread := func(nx, ny int, weight float64) {
					if nx < 0 || nx >= w || ny < 0 || ny >= h {
						return
					}
					np := ny*w + nx
					if !opaqueMask[np] {
						return
					}
					rBuf[np] += er * weight
					gBuf[np] += eg * weight
					bBuf[np] += eb * weight
				}
				spread(x+1, y, 7.0/16.0)
				spread(x-1, y+1, 3.0/16.0)
				spread(x, y+1, 5.0/16.0)
				spread(x+1, y+1, 1.0/16.0)
				continue
			}

			// Fast lossless preservation when an indexed PNG already uses matching CLUT indices.
			if isPaletted {
				srcIdx := paletted.Pix[y*paletted.Stride+x]
				if int(srcIdx) < len(palRGBA) {
					c := palRGBA[srcIdx]
					if c.A < threshold {
						pixels[pos] = 0
						stats.TransparentPixels++
						continue
					}
					stats.OpaquePixels++
					if srcIdx != 0 && allowed[srcIdx] && clut.Alpha[srcIdx] == 255 && clut.Palette[srcIdx] == [3]uint8{c.R, c.G, c.B} {
						pixels[pos] = srcIdx
						stats.ExactMatches++
						continue
					}
					idx, de, isExact := nearest(c.R, c.G, c.B)
					pixels[pos] = idx
					if isExact {
						stats.ExactMatches++
					} else {
						stats.MappedPixels++
						sumDeltaE += de
						if de > stats.MaxDeltaE {
							stats.MaxDeltaE = de
						}
					}
					continue
				}
			}

			c := color.NRGBAModel.Convert(img.At(bounds.Min.X+x, bounds.Min.Y+y)).(color.NRGBA)
			if c.A < threshold {
				pixels[pos] = 0
				stats.TransparentPixels++
				continue
			}
			r, g, b := blendMatte(c)
			idx, de, isExact := nearest(r, g, b)
			if opts.HasMatte && c.A < 255 && !isExact && deltaE(rgbToLab(r, g, b), matteLab) < de {
				pixels[pos] = 0
				stats.TransparentPixels++
				continue
			}
			stats.OpaquePixels++
			pixels[pos] = idx
			if isExact {
				stats.ExactMatches++
			} else {
				stats.MappedPixels++
				sumDeltaE += de
				if de > stats.MaxDeltaE {
					stats.MaxDeltaE = de
				}
			}
		}
	}

	if stats.OpaquePixels > 0 {
		stats.MeanDeltaE = sumDeltaE / float64(stats.OpaquePixels)
	}
	palCopy := append([][3]uint8(nil), clut.Palette...)
	alphaCopy := append([]uint8(nil), clut.Alpha...)
	return Indexed{
		Width:   w,
		Height:  h,
		Pixels:  pixels,
		Palette: palCopy,
		Alpha:   alphaCopy,
	}, stats, nil
}

// RenderCLUTSwatch renders a 256x256 visual grid (16x16 tiles) of a 256-color CLUT.
func RenderCLUTSwatch(clut CLUT) (*image.RGBA, error) {
	if len(clut.Palette) != 256 || len(clut.Alpha) != 256 {
		return nil, fmt.Errorf("CLUT must have 256 entries")
	}
	const cell = 16
	out := image.NewRGBA(image.Rect(0, 0, 16*cell, 16*cell))
	for i := 0; i < 256; i++ {
		cx := (i % 16) * cell
		cy := (i / 16) * cell
		rgb := clut.Palette[i]
		opaque := clut.Alpha[i] != 0
		for dy := 0; dy < cell; dy++ {
			for dx := 0; dx < cell; dx++ {
				if dx == 0 || dy == 0 {
					out.SetRGBA(cx+dx, cy+dy, color.RGBA{40, 40, 40, 255})
					continue
				}
				if !opaque {
					chk := uint8(190)
					if ((dx/4)+(dy/4))&1 == 1 {
						chk = 130
					}
					out.SetRGBA(cx+dx, cy+dy, color.RGBA{chk, chk, chk, 255})
					continue
				}
				out.SetRGBA(cx+dx, cy+dy, color.RGBA{rgb[0], rgb[1], rgb[2], 255})
			}
		}
	}
	return out, nil
}
