package graphics

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"strings"
)

const (
	// PS1TitleNBNFile is the ISO9660 path of the PS1 title screen asset archive.
	PS1TitleNBNFile = "CDROM/FUKUTEST/TITLE.NBN"

	ps1TitleBGCLUTOffset = 0x4C000
	ps1TitleBGStride     = 128
	ps1TitleBGWidth      = 320
	ps1TitleBGHeight     = 240
)

type ps1TitleBGTile struct {
	offset     int
	screenX    int
	screenY    int
	width      int
	height     int
}

var ps1TitleBGTiles = []ps1TitleBGTile{
	{offset: 0x34000, screenX: 0, screenY: 0, width: 128, height: 128},
	{offset: 0x38000, screenX: 128, screenY: 0, width: 128, height: 128},
	{offset: 0x3C000, screenX: 256, screenY: 0, width: 64, height: 128},
	{offset: 0x40000, screenX: 0, screenY: 128, width: 128, height: 112},
	{offset: 0x44000, screenX: 128, screenY: 128, width: 128, height: 112},
	{offset: 0x48000, screenX: 256, screenY: 128, width: 64, height: 112},
}

// ReadProjectVersion reads the single-line version string from <root>/version.txt.
// Returns ("", false, nil) when version.txt does not exist or is blank.
func ReadProjectVersion(root string) (string, bool, error) {
	raw, err := os.ReadFile(filepath.Join(root, "version.txt"))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", false, nil
		}
		return "", false, err
	}
	v := strings.TrimSpace(string(raw))
	if idx := strings.IndexAny(v, "\r\n"); idx >= 0 {
		v = strings.TrimSpace(v[:idx])
	}
	if v == "" {
		return "", false, nil
	}
	return v, true, nil
}

// FormatVersionBadge normalizes a raw version.txt value into a concise badge
// label suitable for title screen display (for example "0.5.2" -> "unburger v0.5.2").
func FormatVersionBadge(version string) string {
	v := strings.TrimSpace(version)
	if v == "" {
		return ""
	}
	low := strings.ToLower(v)
	if strings.HasPrefix(low, "unburger") {
		return v
	}
	if strings.HasPrefix(v, "v") || strings.HasPrefix(v, "V") {
		return "unburger " + v
	}
	return "unburger v" + v
}

// Compact 5x7 pixel font for crisp title-screen version badges (rows top-to-bottom,
// bit 4 = leftmost pixel, bit 0 = rightmost pixel).
var badgeFont5x7 = map[rune][7]uint8{
	'0': {0x0E, 0x11, 0x13, 0x15, 0x19, 0x11, 0x0E},
	'1': {0x04, 0x0C, 0x04, 0x04, 0x04, 0x04, 0x0E},
	'2': {0x0E, 0x11, 0x01, 0x06, 0x08, 0x10, 0x1F},
	'3': {0x1E, 0x01, 0x01, 0x0E, 0x01, 0x01, 0x1E},
	'4': {0x02, 0x06, 0x0A, 0x12, 0x1F, 0x02, 0x02},
	'5': {0x1F, 0x10, 0x1E, 0x01, 0x01, 0x11, 0x0E},
	'6': {0x0E, 0x10, 0x1E, 0x11, 0x11, 0x11, 0x0E},
	'7': {0x1F, 0x01, 0x02, 0x04, 0x08, 0x08, 0x08},
	'8': {0x0E, 0x11, 0x11, 0x0E, 0x11, 0x11, 0x0E},
	'9': {0x0E, 0x11, 0x11, 0x0F, 0x01, 0x02, 0x0C},
	'A': {0x0E, 0x11, 0x11, 0x1F, 0x11, 0x11, 0x11},
	'B': {0x1E, 0x11, 0x11, 0x1E, 0x11, 0x11, 0x1E},
	'C': {0x0E, 0x11, 0x10, 0x10, 0x10, 0x11, 0x0E},
	'D': {0x1C, 0x12, 0x11, 0x11, 0x11, 0x12, 0x1C},
	'E': {0x1F, 0x10, 0x10, 0x1E, 0x10, 0x10, 0x1F},
	'F': {0x1F, 0x10, 0x10, 0x1E, 0x10, 0x10, 0x10},
	'G': {0x0E, 0x11, 0x10, 0x17, 0x11, 0x11, 0x0E},
	'H': {0x11, 0x11, 0x11, 0x1F, 0x11, 0x11, 0x11},
	'I': {0x0E, 0x04, 0x04, 0x04, 0x04, 0x04, 0x0E},
	'J': {0x07, 0x02, 0x02, 0x02, 0x12, 0x12, 0x0C},
	'K': {0x11, 0x12, 0x14, 0x18, 0x14, 0x12, 0x11},
	'L': {0x10, 0x10, 0x10, 0x10, 0x10, 0x10, 0x1F},
	'M': {0x11, 0x1B, 0x15, 0x15, 0x11, 0x11, 0x11},
	'N': {0x11, 0x19, 0x15, 0x13, 0x11, 0x11, 0x11},
	'O': {0x0E, 0x11, 0x11, 0x11, 0x11, 0x11, 0x0E},
	'P': {0x1E, 0x11, 0x11, 0x1E, 0x10, 0x10, 0x10},
	'Q': {0x0E, 0x11, 0x11, 0x11, 0x15, 0x12, 0x0D},
	'R': {0x1E, 0x11, 0x11, 0x1E, 0x14, 0x12, 0x11},
	'S': {0x0F, 0x10, 0x10, 0x0E, 0x01, 0x01, 0x1E},
	'T': {0x1F, 0x04, 0x04, 0x04, 0x04, 0x04, 0x04},
	'U': {0x11, 0x11, 0x11, 0x11, 0x11, 0x11, 0x0E},
	'V': {0x11, 0x11, 0x11, 0x11, 0x11, 0x0A, 0x04},
	'W': {0x11, 0x11, 0x11, 0x15, 0x15, 0x1B, 0x11},
	'X': {0x11, 0x11, 0x0A, 0x04, 0x0A, 0x11, 0x11},
	'Y': {0x11, 0x11, 0x0A, 0x04, 0x04, 0x04, 0x04},
	'Z': {0x1F, 0x01, 0x02, 0x04, 0x08, 0x10, 0x1F},
	'b': {0x10, 0x10, 0x1E, 0x11, 0x11, 0x11, 0x1E},
	'e': {0x00, 0x00, 0x0E, 0x11, 0x1F, 0x10, 0x0E},
	'g': {0x00, 0x0E, 0x11, 0x11, 0x0F, 0x01, 0x0E},
	'n': {0x00, 0x00, 0x1E, 0x11, 0x11, 0x11, 0x11},
	'r': {0x00, 0x00, 0x16, 0x19, 0x10, 0x10, 0x10},
	'u': {0x00, 0x00, 0x11, 0x11, 0x11, 0x11, 0x0F},
	'v': {0x00, 0x00, 0x11, 0x11, 0x11, 0x0A, 0x04},
	'.': {0x00, 0x00, 0x00, 0x00, 0x00, 0x0C, 0x0C},
	'-': {0x00, 0x00, 0x00, 0x0E, 0x00, 0x00, 0x00},
	'_': {0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x1F},
	'+': {0x00, 0x04, 0x04, 0x1F, 0x04, 0x04, 0x00},
	'/': {0x01, 0x02, 0x02, 0x04, 0x08, 0x08, 0x10},
	' ': {0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00},
}

func badgeGlyph(r rune) [7]uint8 {
	if g, ok := badgeFont5x7[r]; ok {
		return g
	}
	if r >= 'a' && r <= 'z' {
		if g, ok := badgeFont5x7[r-'a'+'A']; ok {
			return g
		}
	}
	return badgeFont5x7[' ']
}

func glyphWidth(r rune) int {
	switch r {
	case '.':
		return 3
	case ' ':
		return 3
	case '1', 'I', 'i':
		return 4
	default:
		return 5
	}
}

func rasterizeBadge(label string) (w, h int, fill, outline []bool) {
	runes := []rune(label)
	if len(runes) == 0 {
		return 0, 0, nil, nil
	}
	totalW := 0
	for i, r := range runes {
		totalW += glyphWidth(r)
		if i+1 < len(runes) {
			totalW++
		}
	}
	w = totalW + 2
	h = 9 // 7px glyph + 1px outline top & bottom
	fill = make([]bool, w*h)
	outline = make([]bool, w*h)

	curX := 1
	for _, r := range runes {
		g := badgeGlyph(r)
		gw := glyphWidth(r)
		// Shift narrow glyphs left when bit 4 is unused.
		startCol := 0
		if gw == 3 && r == '.' {
			startCol = 1
		}
		for gy := 0; gy < 7; gy++ {
			for gx := 0; gx < gw; gx++ {
				bit := 4 - (startCol + gx)
				if bit < 0 {
					continue
				}
				if (g[gy]>>bit)&1 != 0 {
					px := curX + gx
					py := 1 + gy
					fill[py*w+px] = true
				}
			}
		}
		curX += gw + 1
	}

	// Build 1px 8-connected outline around filled glyph pixels.
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if fill[y*w+x] {
				continue
			}
			for dy := -1; dy <= 1; dy++ {
				for dx := -1; dx <= 1; dx++ {
					nx, ny := x+dx, y+dy
					if nx >= 0 && nx < w && ny >= 0 && ny < h && fill[ny*w+nx] {
						outline[y*w+x] = true
						break
					}
				}
				if outline[y*w+x] {
					break
				}
			}
		}
	}
	return w, h, fill, outline
}

// ApplyPS1TitleVersionBadge draws a crisp version badge in the bottom-right
// corner of the static 320x240 PS1 title screen background in TITLE.NBN using
// the background's own brightest and darkest CLUT entries (zero CLUT edits).
func ApplyPS1TitleVersionBadge(titleNBN []byte, label string) ([]byte, int, error) {
	if label == "" {
		return titleNBN, 0, nil
	}
	if len(titleNBN) < ps1TitleBGCLUTOffset+PS1CLUTBytes {
		return nil, 0, fmt.Errorf("TITLE.NBN too short (%d bytes)", len(titleNBN))
	}
	clut, err := DecodePS1CLUT(titleNBN[ps1TitleBGCLUTOffset : ps1TitleBGCLUTOffset+PS1CLUTBytes])
	if err != nil {
		return nil, 0, err
	}
	// Select brightest & darkest non-zero palette indices dynamically from the real CLUT.
	brightIdx, darkIdx := byte(1), byte(255)
	bestBright, bestDark := -1.0, 1e9
	for i := 1; i < 256; i++ {
		c := clut.Palette[i]
		lum := 0.299*float64(c[0]) + 0.587*float64(c[1]) + 0.114*float64(c[2])
		if lum > bestBright {
			bestBright = lum
			brightIdx = byte(i)
		}
		if lum < bestDark {
			bestDark = lum
			darkIdx = byte(i)
		}
	}

	bw, bh, fill, outline := rasterizeBadge(label)
	if bw == 0 || bh == 0 {
		return titleNBN, 0, nil
	}
	// Bottom-right corner with 8px right margin and 6px bottom margin (safe overscan on PS1 CRT).
	baseX := ps1TitleBGWidth - bw - 8
	baseY := ps1TitleBGHeight - bh - 6
	if baseX < 4 {
		baseX = 4
	}

	out := make([]byte, len(titleNBN))
	copy(out, titleNBN)
	changed := 0

	setPixel := func(sx, sy int, idx byte) {
		for _, t := range ps1TitleBGTiles {
			if sx >= t.screenX && sx < t.screenX+t.width && sy >= t.screenY && sy < t.screenY+t.height {
				lx := sx - t.screenX
				ly := sy - t.screenY
				off := t.offset + ly*ps1TitleBGStride + lx
				if off < len(out) && out[off] != idx {
					out[off] = idx
					changed++
				}
				return
			}
		}
	}

	for y := 0; y < bh; y++ {
		for x := 0; x < bw; x++ {
			if fill[y*bw+x] {
				setPixel(baseX+x, baseY+y, brightIdx)
			} else if outline[y*bw+x] {
				setPixel(baseX+x, baseY+y, darkIdx)
			}
		}
	}
	return out, changed, nil
}

// DrawVersionBadgeNRGBA stamps a crisp version badge in the bottom-right corner
// of an NRGBA image (such as Switch f_title1 428x240 background).
func DrawVersionBadgeNRGBA(img *image.NRGBA, label string, scale int) int {
	if label == "" || img == nil {
		return 0
	}
	if scale < 1 {
		scale = 1
	}
	bw, bh, fill, outline := rasterizeBadge(label)
	if bw == 0 || bh == 0 {
		return 0
	}
	b := img.Bounds()
	marginR := 10 * scale
	marginB := 8 * scale
	baseX := b.Max.X - bw*scale - marginR
	baseY := b.Max.Y - bh*scale - marginB
	if baseX < b.Min.X+4 {
		baseX = b.Min.X + 4
	}
	if baseY < b.Min.Y+4 {
		baseY = b.Min.Y + 4
	}

	fg := color.NRGBA{R: 255, G: 255, B: 255, A: 255}
	bg := color.NRGBA{R: 8, G: 52, B: 14, A: 255}
	changed := 0

	for y := 0; y < bh; y++ {
		for x := 0; x < bw; x++ {
			var c color.NRGBA
			if fill[y*bw+x] {
				c = fg
			} else if outline[y*bw+x] {
				c = bg
			} else {
				continue
			}
			for sy := 0; sy < scale; sy++ {
				for sx := 0; sx < scale; sx++ {
					px := baseX + x*scale + sx
					py := baseY + y*scale + sy
					if px >= b.Min.X && px < b.Max.X && py >= b.Min.Y && py < b.Max.Y {
						img.SetNRGBA(px, py, c)
						changed++
					}
				}
			}
		}
	}
	return changed
}

// RenderVersionBannerNRGBA creates a transparent w x h NRGBA banner with the
// version label centered crisply (white fill with dark outline), suitable for
// replacing the Switch title screen copyright bar (o_title.opd.004.TITLE_09).
func RenderVersionBannerNRGBA(w, h int, label string) *image.NRGBA {
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	if label == "" || w <= 0 || h <= 0 {
		return dst
	}
	bw, bh, fill, outline := rasterizeBadge(label)
	if bw == 0 || bh == 0 {
		return dst
	}
	scale := 3
	for scale > 1 && (bw*scale > w-4 || bh*scale > h-2) {
		scale--
	}
	sw, sh := bw*scale, bh*scale
	ox := (w - sw) / 2
	oy := (h - sh) / 2
	white := color.NRGBA{R: 255, G: 255, B: 255, A: 255}
	dark := color.NRGBA{R: 16, G: 20, B: 32, A: 235}
	for by := 0; by < bh; by++ {
		for bx := 0; bx < bw; bx++ {
			idx := by*bw + bx
			var c color.NRGBA
			switch {
			case fill[idx]:
				c = white
			case outline[idx]:
				c = dark
			default:
				continue
			}
			for sy := 0; sy < scale; sy++ {
				for sx := 0; sx < scale; sx++ {
					px := ox + bx*scale + sx
					py := oy + by*scale + sy
					if px >= 0 && px < w && py >= 0 && py < h {
						dst.SetNRGBA(px, py, c)
					}
				}
			}
		}
	}
	return dst
}
