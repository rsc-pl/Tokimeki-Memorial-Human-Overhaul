package switchpatch

import (
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	manualBundleRel = "Data/StreamingAssets/ab/sw/ui/40ace12a06099e52ee3d5c2873fce17b0a2f8470bde927132b1c549218457a61.assetbundle"
	manualJSONRel   = "translation/switch/manual.json"
	splashesJSONRel = "translation/switch/minigame_splashes.json"
)

// ManualSpec defines the editable text and layout mapping for the Switch
// in-game manual (ui/manual.assetbundle).
type ManualSpec struct {
	SchemaVersion int              `json:"schema_version"`
	Description   string           `json:"description,omitempty"`
	Font          ManualFontConfig `json:"font"`
	Pages         []ManualPageSpec `json:"pages"`
}

// ManualFontConfig selects the regular and bold TrueType fonts used to render
// manual text onto clean base PNG artwork.
type ManualFontConfig struct {
	Regular string `json:"regular"`
	Bold    string `json:"bold"`
}

// ManualPageSpec maps one Texture2D inside a Switch AssetBundle to either a
// clean text-free base PNG or a blank transparent canvas (Width x Height) plus
// a list of positioned text boxes.
type ManualPageSpec struct {
	ID        string          `json:"id"`
	BundleRel string          `json:"bundle_rel,omitempty"`
	TexName   string          `json:"tex_name"`
	BasePNG   string          `json:"base_png,omitempty"`
	Width     int             `json:"width,omitempty"`
	Height    int             `json:"height,omitempty"`
	Boxes     []ManualTextBox `json:"boxes"`
}

// ManualTextBox defines one translatable string and its visual box layout.
type ManualTextBox struct {
	ID             string  `json:"id"`
	Original       string  `json:"original,omitempty"`
	Text           string  `json:"text"`
	X              int     `json:"x"`
	Y              int     `json:"y"`
	W              int     `json:"w"`
	H              int     `json:"h"`
	FontSize       float64 `json:"font_size"`
	Bold           bool    `json:"bold,omitempty"`
	Color          string  `json:"color"`
	OutlineColor   string  `json:"outline_color,omitempty"`
	OutlineWidth   float64 `json:"outline_width,omitempty"`
	Align          string  `json:"align,omitempty"`  // left, center, right
	VAlign         string  `json:"valign,omitempty"` // top, middle, bottom
	LineHeight     float64 `json:"line_height,omitempty"`
	RotateDeg      float64 `json:"rotate_deg,omitempty"`
	HighlightText  string  `json:"highlight_text,omitempty"`
	HighlightColor string  `json:"highlight_color,omitempty"`
	BadgeBG        string  `json:"badge_bg,omitempty"`
	BadgeRadius    int     `json:"badge_radius,omitempty"`
}

// ManualValidationSummary reports validation counts and errors for manual.json.
type ManualValidationSummary struct {
	PagesTotal int
	BoxesTotal int
	Errors     []string
}

type manualFontPair struct {
	regular *TTFFont
	bold    *TTFFont
}

// LoadSwitchOverlaySpec loads a JSON text-overlay spec (manual.json or
// minigame_splashes.json) if present. Returns (nil, false, nil) if missing.
func LoadSwitchOverlaySpec(rootDir, relPath string) (*ManualSpec, bool, error) {
	p := filepath.Join(rootDir, filepath.FromSlash(relPath))
	raw, err := os.ReadFile(p)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, false, nil
		}
		return nil, false, err
	}
	var spec ManualSpec
	if err := json.Unmarshal(raw, &spec); err != nil {
		return nil, true, fmt.Errorf("parsing %s: %w", relPath, err)
	}
	return &spec, true, nil
}

// LoadSwitchManualSpec loads translation/switch/manual.json if present.
// Returns (nil, false, nil) when manual.json does not exist.
func LoadSwitchManualSpec(rootDir string) (*ManualSpec, bool, error) {
	return LoadSwitchOverlaySpec(rootDir, manualJSONRel)
}

// LoadSwitchSplashesSpec loads translation/switch/minigame_splashes.json if present.
// Returns (nil, false, nil) when minigame_splashes.json does not exist.
func LoadSwitchSplashesSpec(rootDir string) (*ManualSpec, bool, error) {
	return LoadSwitchOverlaySpec(rootDir, splashesJSONRel)
}

func resolveManualFontPath(rootDir, configured string, bold bool) (string, error) {
	var candidates []string
	if configured != "" {
		if filepath.IsAbs(configured) {
			candidates = append(candidates, configured)
		} else {
			candidates = append(candidates,
				filepath.Join(rootDir, "graphics", "switch", "manual", "fonts", configured),
				filepath.Join("/usr/share/fonts/TTF", configured),
				filepath.Join("/usr/share/fonts/noto", configured),
				filepath.Join("/usr/share/fonts/truetype/fira", configured),
				filepath.Join("/usr/share/fonts/truetype/noto", configured),
				filepath.Join("/usr/share/fonts/truetype/dejavu", configured),
				filepath.Join("/usr/share/fonts/liberation", configured),
			)
		}
	}
	if bold {
		candidates = append(candidates,
			"/usr/share/fonts/TTF/FiraSans-Bold.ttf",
			"/usr/share/fonts/noto/NotoSans-Bold.ttf",
			"/usr/share/fonts/TTF/DejaVuSans-Bold.ttf",
			"/usr/share/fonts/truetype/dejavu/DejaVuSans-Bold.ttf",
			"/usr/share/fonts/liberation/LiberationSans-Bold.ttf",
			"/Library/Fonts/Arial Bold.ttf",
			`C:\Windows\Fonts\segoeuib.ttf`,
			`C:\Windows\Fonts\arialbd.ttf`,
		)
	} else {
		candidates = append(candidates,
			"/usr/share/fonts/TTF/FiraSans-Medium.ttf",
			"/usr/share/fonts/TTF/FiraSans-Regular.ttf",
			"/usr/share/fonts/noto/NotoSans-Medium.ttf",
			"/usr/share/fonts/noto/NotoSans-Regular.ttf",
			"/usr/share/fonts/TTF/DejaVuSans.ttf",
			"/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf",
			"/usr/share/fonts/liberation/LiberationSans-Regular.ttf",
			"/Library/Fonts/Arial.ttf",
			`C:\Windows\Fonts\segoeui.ttf`,
			`C:\Windows\Fonts\arial.ttf`,
		)
	}
	for _, c := range candidates {
		if st, err := os.Stat(c); err == nil && !st.IsDir() {
			return c, nil
		}
	}
	return "", fmt.Errorf("no TrueType font found for manual rendering (configured=%q, bold=%v)", configured, bold)
}

func loadManualFonts(rootDir string, cfg ManualFontConfig) (*manualFontPair, error) {
	regPath, err := resolveManualFontPath(rootDir, cfg.Regular, false)
	if err != nil {
		return nil, err
	}
	boldPath, err := resolveManualFontPath(rootDir, cfg.Bold, true)
	if err != nil {
		return nil, err
	}
	regFont, err := LoadTTFFont(regPath)
	if err != nil {
		return nil, fmt.Errorf("loading regular font %s: %w", regPath, err)
	}
	boldFont, err := LoadTTFFont(boldPath)
	if err != nil {
		return nil, fmt.Errorf("loading bold font %s: %w", boldPath, err)
	}
	return &manualFontPair{regular: regFont, bold: boldFont}, nil
}

func parseHexColor(s string) (color.NRGBA, error) {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "#") {
		return color.NRGBA{}, fmt.Errorf("color %q must start with #", s)
	}
	hex := s[1:]
	if len(hex) != 6 && len(hex) != 8 {
		return color.NRGBA{}, fmt.Errorf("color %q must be #RRGGBB or #RRGGBBAA", s)
	}
	parseByte := func(h string) (uint8, error) {
		v, err := strconv.ParseUint(h, 16, 8)
		return uint8(v), err
	}
	r, err := parseByte(hex[0:2])
	if err != nil {
		return color.NRGBA{}, err
	}
	g, err := parseByte(hex[2:4])
	if err != nil {
		return color.NRGBA{}, err
	}
	b, err := parseByte(hex[4:6])
	if err != nil {
		return color.NRGBA{}, err
	}
	a := uint8(255)
	if len(hex) == 8 {
		a, err = parseByte(hex[6:8])
		if err != nil {
			return color.NRGBA{}, err
		}
	}
	return color.NRGBA{R: r, G: g, B: b, A: a}, nil
}

type coloredChar struct {
	r   rune
	col color.NRGBA
}

type coloredRun struct {
	text string
	col  color.NRGBA
}

type coloredLine struct {
	plain string
	runs  []coloredRun
}

// parseColoredChars parses inline {#RRGGBB} / {#RRGGBBAA} color switch tags and
// {/} reset tags into per-rune color assignments.
func parseColoredChars(s string, defaultCol color.NRGBA) ([]coloredChar, error) {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	curCol := defaultCol
	out := make([]coloredChar, 0, len(s))
	for i := 0; i < len(s); {
		if strings.HasPrefix(s[i:], "{/}") {
			curCol = defaultCol
			i += 3
			continue
		}
		if strings.HasPrefix(s[i:], "{#") {
			closeIdx := strings.IndexByte(s[i:], '}')
			if closeIdx < 0 || closeIdx > 10 {
				return nil, fmt.Errorf("unterminated inline color tag near %q", s[i:])
			}
			hexStr := s[i+1 : i+closeIdx]
			c, err := parseHexColor(hexStr)
			if err != nil {
				return nil, fmt.Errorf("inline color tag {%s}: %w", hexStr, err)
			}
			curCol = c
			i += closeIdx + 1
			continue
		}
		r, sz := utf8.DecodeRuneInString(s[i:])
		out = append(out, coloredChar{r: r, col: curCol})
		i += sz
	}
	return out, nil
}

func charsToColoredLine(chars []coloredChar) coloredLine {
	if len(chars) == 0 {
		return coloredLine{}
	}
	var plain strings.Builder
	var runs []coloredRun
	var cur strings.Builder
	curCol := chars[0].col
	for _, ch := range chars {
		plain.WriteRune(ch.r)
		if ch.col != curCol {
			if cur.Len() > 0 {
				runs = append(runs, coloredRun{text: cur.String(), col: curCol})
				cur.Reset()
			}
			curCol = ch.col
		}
		cur.WriteRune(ch.r)
	}
	if cur.Len() > 0 {
		runs = append(runs, coloredRun{text: cur.String(), col: curCol})
	}
	return coloredLine{plain: plain.String(), runs: runs}
}

func wrapColoredManualText(font *TTFFont, text string, defaultCol color.NRGBA, sizePx, maxW float64) ([]coloredLine, error) {
	allChars, err := parseColoredChars(text, defaultCol)
	if err != nil {
		return nil, err
	}
	// Split parsed characters into newline-delimited paragraphs.
	var paragraphs [][]coloredChar
	start := 0
	for i, ch := range allChars {
		if ch.r == '\n' {
			paragraphs = append(paragraphs, allChars[start:i])
			start = i + 1
		}
	}
	paragraphs = append(paragraphs, allChars[start:])

	var lines []coloredLine
	for _, para := range paragraphs {
		// Split paragraph into whitespace-separated words, preserving per-rune color.
		var words [][]coloredChar
		inWord := false
		wStart := 0
		for i, ch := range para {
			if unicode.IsSpace(ch.r) {
				if inWord {
					words = append(words, para[wStart:i])
					inWord = false
				}
			} else if !inWord {
				wStart = i
				inWord = true
			}
		}
		if inWord {
			words = append(words, para[wStart:])
		}
		if len(words) == 0 {
			lines = append(lines, coloredLine{})
			continue
		}

		var cur []coloredChar
		var curPlain strings.Builder
		for _, w := range words {
			var wp strings.Builder
			for _, ch := range w {
				wp.WriteRune(ch.r)
			}
			wStr := wp.String()
			if len(cur) == 0 {
				cur = append(cur[:0], w...)
				curPlain.Reset()
				curPlain.WriteString(wStr)
				continue
			}
			cand := curPlain.String() + " " + wStr
			if font.MeasureString(cand, sizePx) <= maxW+0.5 {
				cur = append(cur, coloredChar{r: ' ', col: defaultCol})
				cur = append(cur, w...)
				curPlain.WriteByte(' ')
				curPlain.WriteString(wStr)
			} else {
				lines = append(lines, charsToColoredLine(cur))
				cur = append([]coloredChar(nil), w...)
				curPlain.Reset()
				curPlain.WriteString(wStr)
			}
		}
		if len(cur) > 0 {
			lines = append(lines, charsToColoredLine(cur))
		}
	}
	return lines, nil
}

func validateOverlaySpec(rootDir, relPath string, requireBundleRel bool) (ManualValidationSummary, error) {
	var sum ManualValidationSummary
	spec, ok, err := LoadSwitchOverlaySpec(rootDir, relPath)
	if err != nil {
		sum.Errors = append(sum.Errors, err.Error())
		return sum, err
	}
	if !ok {
		return sum, nil
	}
	fonts, fontErr := loadManualFonts(rootDir, spec.Font)
	if fontErr != nil {
		sum.Errors = append(sum.Errors, fontErr.Error())
	}

	seenPages := map[string]bool{}
	for _, pg := range spec.Pages {
		sum.PagesTotal++
		if pg.ID == "" || pg.TexName == "" {
			sum.Errors = append(sum.Errors, fmt.Sprintf("page missing id/tex_name: %q", pg.ID))
			continue
		}
		if requireBundleRel && pg.BundleRel == "" {
			sum.Errors = append(sum.Errors, fmt.Sprintf("%s: missing bundle_rel", pg.ID))
			continue
		}
		if pg.BasePNG == "" && (pg.Width <= 0 || pg.Height <= 0) {
			sum.Errors = append(sum.Errors, fmt.Sprintf("%s: must set either base_png or positive width/height", pg.ID))
			continue
		}
		pageKey := pg.BundleRel + "::" + pg.TexName
		if seenPages[pageKey] {
			sum.Errors = append(sum.Errors, fmt.Sprintf("duplicate texture target %q", pageKey))
		}
		seenPages[pageKey] = true
		if pg.BasePNG != "" {
			basePath := filepath.Join(rootDir, filepath.FromSlash(pg.BasePNG))
			if _, err := os.Stat(basePath); err != nil {
				sum.Errors = append(sum.Errors, fmt.Sprintf("%s: base PNG missing (%s)", pg.ID, pg.BasePNG))
			}
		}

		seenBoxes := map[string]bool{}
		for _, bx := range pg.Boxes {
			sum.BoxesTotal++
			loc := fmt.Sprintf("%s.%s", pg.ID, bx.ID)
			if bx.ID == "" {
				sum.Errors = append(sum.Errors, fmt.Sprintf("%s: box missing id", pg.ID))
			} else if seenBoxes[bx.ID] {
				sum.Errors = append(sum.Errors, fmt.Sprintf("%s: duplicate box id", loc))
			}
			seenBoxes[bx.ID] = true

			if strings.TrimSpace(bx.Text) == "" {
				sum.Errors = append(sum.Errors, fmt.Sprintf("%s: empty text", loc))
			}
			if bx.W <= 0 || bx.H <= 0 || bx.FontSize <= 0 {
				sum.Errors = append(sum.Errors, fmt.Sprintf("%s: invalid geometry or font_size", loc))
			}
			textCol, colErr := parseHexColor(bx.Color)
			if colErr != nil {
				sum.Errors = append(sum.Errors, fmt.Sprintf("%s: color: %v", loc, colErr))
			}
			if bx.OutlineColor != "" {
				if _, err := parseHexColor(bx.OutlineColor); err != nil {
					sum.Errors = append(sum.Errors, fmt.Sprintf("%s: outline_color: %v", loc, err))
				}
			}
			if bx.HighlightColor != "" {
				if _, err := parseHexColor(bx.HighlightColor); err != nil {
					sum.Errors = append(sum.Errors, fmt.Sprintf("%s: highlight_color: %v", loc, err))
				}
			}
			if bx.BadgeBG != "" {
				if _, err := parseHexColor(bx.BadgeBG); err != nil {
					sum.Errors = append(sum.Errors, fmt.Sprintf("%s: badge_bg: %v", loc, err))
				}
			}
			if fonts != nil && colErr == nil && bx.W > 0 && bx.H > 0 && bx.FontSize > 0 {
				f := fonts.regular
				if bx.Bold {
					f = fonts.bold
				}
				lines, werr := wrapColoredManualText(f, bx.Text, textCol, bx.FontSize, float64(bx.W))
				if werr != nil {
					sum.Errors = append(sum.Errors, fmt.Sprintf("%s: %v", loc, werr))
					continue
				}
				lh := bx.LineHeight
				if lh <= 0 {
					lh = bx.FontSize * 1.32
				}
				totalH := bx.FontSize
				if len(lines) > 1 {
					totalH = float64(len(lines)-1)*lh + bx.FontSize
				}
				tolH := math.Min(12, math.Max(3, float64(bx.H)*0.15))
				tolW := math.Min(12, math.Max(2, float64(bx.W)*0.08))
				if totalH > float64(bx.H)+tolH {
					sum.Errors = append(sum.Errors, fmt.Sprintf("%s: wrapped text height %.0fpx exceeds box height %dpx (%d lines)", loc, totalH, bx.H, len(lines)))
				}
				for _, ln := range lines {
					lw := f.MeasureString(ln.plain, bx.FontSize)
					if lw > float64(bx.W)+tolW {
						sum.Errors = append(sum.Errors, fmt.Sprintf("%s: line %q width %.1fpx exceeds box width %dpx", loc, ln.plain, lw, bx.W))
					}
				}
			}
		}
	}
	if len(sum.Errors) > 0 {
		return sum, fmt.Errorf("validation of %s failed with %d error(s)", relPath, len(sum.Errors))
	}
	return sum, nil
}

// ValidateSwitchManual validates translation/switch/manual.json structure,
// base PNG paths, hex colors, and text box fit.
func ValidateSwitchManual(rootDir string) (ManualValidationSummary, error) {
	return validateOverlaySpec(rootDir, manualJSONRel, false)
}

// ValidateSwitchSplashes validates translation/switch/minigame_splashes.json
// structure, bundle targets, base PNG paths, inline color tags, and text box fit.
func ValidateSwitchSplashes(rootDir string) (ManualValidationSummary, error) {
	return validateOverlaySpec(rootDir, splashesJSONRel, true)
}

func drawRoundedRect(dst *image.NRGBA, x0, y0, w, h, radius int, col color.NRGBA) {
	if w <= 0 || h <= 0 || col.A == 0 {
		return
	}
	if radius < 0 {
		radius = 0
	}
	maxR := w / 2
	if h/2 < maxR {
		maxR = h / 2
	}
	if radius > maxR {
		radius = maxR
	}
	r := float64(radius)
	for dy := 0; dy < h; dy++ {
		for dx := 0; dx < w; dx++ {
			var cov float64 = 1.0
			if radius > 0 {
				var cx, cy float64
				inCorner := false
				if dx < radius && dy < radius {
					cx, cy, inCorner = r-0.5, r-0.5, true
				} else if dx >= w-radius && dy < radius {
					cx, cy, inCorner = float64(w)-r-0.5, r-0.5, true
				} else if dx < radius && dy >= h-radius {
					cx, cy, inCorner = r-0.5, float64(h)-r-0.5, true
				} else if dx >= w-radius && dy >= h-radius {
					cx, cy, inCorner = float64(w)-r-0.5, float64(h)-r-0.5, true
				}
				if inCorner {
					dist := math.Hypot(float64(dx)-cx, float64(dy)-cy)
					if dist > r+0.5 {
						cov = 0
					} else if dist > r-0.5 {
						cov = r + 0.5 - dist
					}
				}
			}
			if cov > 0 {
				blendNRGBAOver(dst, x0+dx, y0+dy, col, clampByte(cov*255.0))
			}
		}
	}
}

func renderManualBoxOnto(dst *image.NRGBA, bx ManualTextBox, fonts *manualFontPair) error {
	f := fonts.regular
	if bx.Bold {
		f = fonts.bold
	}
	textCol, err := parseHexColor(bx.Color)
	if err != nil {
		return fmt.Errorf("box %s color: %w", bx.ID, err)
	}
	var outCol color.NRGBA
	if bx.OutlineColor != "" && bx.OutlineWidth > 0 {
		outCol, err = parseHexColor(bx.OutlineColor)
		if err != nil {
			return fmt.Errorf("box %s outline_color: %w", bx.ID, err)
		}
	}
	var hlCol color.NRGBA
	if bx.HighlightText != "" && bx.HighlightColor != "" {
		hlCol, err = parseHexColor(bx.HighlightColor)
		if err != nil {
			return fmt.Errorf("box %s highlight_color: %w", bx.ID, err)
		}
	}
	var badgeCol color.NRGBA
	if bx.BadgeBG != "" {
		badgeCol, err = parseHexColor(bx.BadgeBG)
		if err != nil {
			return fmt.Errorf("box %s badge_bg: %w", bx.ID, err)
		}
	}

	// Render into a padded local canvas so rotated boxes & outlines never clip.
	pad := int(math.Ceil(bx.OutlineWidth)) + 16
	cw := bx.W + pad*2
	ch := bx.H + pad*2
	canvas := image.NewNRGBA(image.Rect(0, 0, cw, ch))

	if badgeCol.A > 0 {
		rad := bx.BadgeRadius
		if rad <= 0 {
			rad = 8
		}
		drawRoundedRect(canvas, pad, pad, bx.W, bx.H, rad, badgeCol)
	}

	lines, err := wrapColoredManualText(f, bx.Text, textCol, bx.FontSize, float64(bx.W))
	if err != nil {
		return fmt.Errorf("box %s: %w", bx.ID, err)
	}
	lh := bx.LineHeight
	if lh <= 0 {
		lh = bx.FontSize * 1.32
	}
	asc := f.AscentPx(bx.FontSize)
	desc := -f.DescentPx(bx.FontSize) // positive distance below baseline
	lineVisualH := asc + desc

	blockH := lineVisualH
	if len(lines) > 1 {
		blockH = float64(len(lines)-1)*lh + lineVisualH
	}

	valign := strings.ToLower(strings.TrimSpace(bx.VAlign))
	if valign == "" {
		valign = "top"
	}
	var startTop float64
	switch valign {
	case "middle", "center":
		startTop = float64(pad) + (float64(bx.H)-blockH)/2.0
	case "bottom":
		startTop = float64(pad+bx.H) - blockH
	default:
		startTop = float64(pad)
	}

	align := strings.ToLower(strings.TrimSpace(bx.Align))
	if align == "" {
		align = "left"
	}

	// Accumulate full text mask (for shared outline) and per-color fill masks.
	fullMask := make([]uint8, cw*ch)
	colorMasks := make(map[color.NRGBA][]uint8, 2)
	var colorOrder []color.NRGBA
	getColorMask := func(c color.NRGBA) []uint8 {
		m, ok := colorMasks[c]
		if !ok {
			m = make([]uint8, cw*ch)
			colorMasks[c] = m
			colorOrder = append(colorOrder, c)
		}
		return m
	}

	for li, ln := range lines {
		if ln.plain == "" {
			continue
		}
		lw := f.MeasureString(ln.plain, bx.FontSize)
		var ox float64
		switch align {
		case "center":
			ox = float64(pad) + (float64(bx.W)-lw)/2.0
		case "right":
			ox = float64(pad+bx.W) - lw
		default:
			ox = float64(pad)
		}
		baselineY := startTop + float64(li)*lh + asc

		// Draw optional yellow highlighter bar behind matched phrase before text!
		if bx.HighlightText != "" && hlCol.A > 0 {
			if idx := strings.Index(ln.plain, bx.HighlightText); idx >= 0 {
				preW := f.MeasureString(ln.plain[:idx], bx.FontSize)
				hlW := f.MeasureString(bx.HighlightText, bx.FontSize)
				hx := int(math.Floor(ox + preW - 4))
				hy := int(math.Floor(baselineY - asc*0.58))
				hw := int(math.Ceil(hlW + 8))
				hh := int(math.Ceil(asc*0.72 + desc*0.35))
				drawRoundedRect(canvas, hx, hy, hw, hh, 5, hlCol)
			}
		}

		var prefix strings.Builder
		var lastRune rune
		hasPrev := false
		for _, run := range ln.runs {
			if run.text == "" {
				continue
			}
			firstRune, _ := utf8.DecodeRuneInString(run.text)
			runX := ox
			if hasPrev {
				runX = ox + f.MeasureString(prefix.String(), bx.FontSize) + f.KernPx(lastRune, firstRune, bx.FontSize)
			}
			lm := f.RasterizeTextMask(run.text, bx.FontSize, cw, ch, runX, baselineY)
			cm := getColorMask(run.col)
			for i, v := range lm {
				if v > fullMask[i] {
					fullMask[i] = v
				}
				if v > cm[i] {
					cm[i] = v
				}
			}
			prefix.WriteString(run.text)
			lastRune, _ = utf8.DecodeLastRuneInString(run.text)
			hasPrev = true
		}
	}

	if bx.OutlineColor != "" && bx.OutlineWidth > 0 {
		outMask := dilateMaskCircular(fullMask, cw, ch, bx.OutlineWidth)
		for y := 0; y < ch; y++ {
			off := y * cw
			for x := 0; x < cw; x++ {
				if a := outMask[off+x]; a > 0 {
					blendNRGBAOver(canvas, x, y, outCol, a)
				}
			}
		}
	}

	for _, col := range colorOrder {
		cm := colorMasks[col]
		for y := 0; y < ch; y++ {
			off := y * cw
			for x := 0; x < cw; x++ {
				if a := cm[off+x]; a > 0 {
					blendNRGBAOver(canvas, x, y, col, a)
				}
			}
		}
	}

	if math.Abs(bx.RotateDeg) > 1e-4 {
		dstCX := float64(bx.X) + float64(bx.W)/2.0
		dstCY := float64(bx.Y) + float64(bx.H)/2.0
		compositeRotatedNRGBA(dst, canvas, dstCX, dstCY, bx.RotateDeg)
	} else {
		for y := 0; y < ch; y++ {
			for x := 0; x < cw; x++ {
				o := canvas.PixOffset(x, y)
				if canvas.Pix[o+3] == 0 {
					continue
				}
				c := color.NRGBA{canvas.Pix[o], canvas.Pix[o+1], canvas.Pix[o+2], canvas.Pix[o+3]}
				blendNRGBAOver(dst, bx.X-pad+x, bx.Y-pad+y, c, 255)
			}
		}
	}
	return nil
}

// RenderManualPage loads page.BasePNG (or creates a transparent Width x Height
// canvas when BasePNG is empty) and renders all configured text boxes onto it.
func RenderManualPage(rootDir string, pg ManualPageSpec, fonts *manualFontPair) (*image.NRGBA, error) {
	var out *image.NRGBA
	if pg.BasePNG != "" {
		basePath := filepath.Join(rootDir, filepath.FromSlash(pg.BasePNG))
		img, ok, err := loadPNGAsNRGBA(basePath)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, fmt.Errorf("base PNG missing: %s", pg.BasePNG)
		}
		// Clone so caller owns an independent buffer.
		out = image.NewNRGBA(img.Bounds())
		copy(out.Pix, img.Pix)
	} else {
		if pg.Width <= 0 || pg.Height <= 0 {
			return nil, fmt.Errorf("page %s: missing base_png and invalid dimensions %dx%d", pg.ID, pg.Width, pg.Height)
		}
		out = image.NewNRGBA(image.Rect(0, 0, pg.Width, pg.Height))
	}
	for _, bx := range pg.Boxes {
		if err := renderManualBoxOnto(out, bx, fonts); err != nil {
			return nil, fmt.Errorf("page %s: %w", pg.ID, err)
		}
	}
	return out, nil
}

// patchSwitchManual renders all pages from translation/switch/manual.json onto
// their clean base PNGs and injects them into ui/manual.assetbundle.
func patchSwitchManual(opts BuildOptions, writeLayered func(rel string, data []byte) error, rep *BuildReport) error {
	spec, ok, err := LoadSwitchManualSpec(opts.RootDir)
	if err != nil {
		return err
	}
	if !ok || len(spec.Pages) == 0 {
		return nil
	}
	bundlePath := filepath.Join(opts.RomFSDir, filepath.FromSlash(manualBundleRel))
	raw, err := os.ReadFile(bundlePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("reading manual bundle: %w", err)
	}
	fonts, err := loadManualFonts(opts.RootDir, spec.Font)
	if err != nil {
		return err
	}

	b, err := ParseUnityFS(raw)
	if err != nil {
		return fmt.Errorf("parsing ui/manual.assetbundle: %w", err)
	}
	cabIdx, ressIdx, err := findBundleNodes(b)
	if err != nil {
		return fmt.Errorf("inspecting ui/manual.assetbundle: %w", err)
	}
	sf, err := ParseSerializedFile(b.Nodes[cabIdx].Data)
	if err != nil {
		return fmt.Errorf("parsing ui/manual.assetbundle CAB: %w", err)
	}
	ress := make([]byte, len(b.Nodes[ressIdx].Data))
	copy(ress, b.Nodes[ressIdx].Data)

	byTex := make(map[string]ManualPageSpec, len(spec.Pages))
	for _, pg := range spec.Pages {
		byTex[pg.TexName] = pg
	}

	patched := 0
	for _, o := range sf.Objects {
		if o.ClassID != unityClassTexture2D {
			continue
		}
		meta, err := parseUnityTex2D(o.Data)
		if err != nil {
			continue
		}
		pg, want := byTex[meta.Name]
		if !want {
			continue
		}
		rendered, err := RenderManualPage(opts.RootDir, pg, fonts)
		if err != nil {
			return err
		}
		if rendered.Bounds().Dx() != meta.Width || rendered.Bounds().Dy() != meta.Height {
			return fmt.Errorf("manual page %s (%s): rendered %dx%d does not match texture %dx%d",
				pg.ID, meta.Name, rendered.Bounds().Dx(), rendered.Bounds().Dy(), meta.Width, meta.Height)
		}
		if err := encodeNRGBAToTexture2D(meta, rendered, ress); err != nil {
			return fmt.Errorf("encoding manual texture %s: %w", meta.Name, err)
		}
		patched++
	}
	if patched == 0 {
		return nil
	}
	b.Nodes[ressIdx].Data = ress
	outBytes, err := b.Marshal()
	if err != nil {
		return fmt.Errorf("marshaling ui/manual.assetbundle: %w", err)
	}
	if opts.VerifyRoundTrip {
		if err := verifyBundleRoundTrip(outBytes); err != nil {
			return fmt.Errorf("verifying ui/manual.assetbundle: %w", err)
		}
	}
	if err := writeLayered(manualBundleRel, outBytes); err != nil {
		return err
	}
	rep.ManualPagesPatched = patched
	return nil
}

// patchSwitchSplashes renders all minigame instruction splashes, RPG Battle
// command labels, Memorial Spot headers, and the startup warning screen from
// translation/switch/minigame_splashes.json and injects them into their target
// AssetBundles.
func patchSwitchSplashes(opts BuildOptions, romfsOut string, writeLayered func(rel string, data []byte) error, rep *BuildReport) error {
	spec, ok, err := LoadSwitchSplashesSpec(opts.RootDir)
	if err != nil {
		return err
	}
	if !ok || len(spec.Pages) == 0 {
		return nil
	}
	fonts, err := loadManualFonts(opts.RootDir, spec.Font)
	if err != nil {
		return err
	}

	byBundle := map[string][]ManualPageSpec{}
	for _, pg := range spec.Pages {
		byBundle[pg.BundleRel] = append(byBundle[pg.BundleRel], pg)
	}
	bundleRels := make([]string, 0, len(byBundle))
	for rel := range byBundle {
		bundleRels = append(bundleRels, rel)
	}
	sort.Strings(bundleRels)

	totalPatched := 0
	for _, bundleRel := range bundleRels {
		bundlePath := filepath.Join(opts.RomFSDir, filepath.FromSlash(bundleRel))
		if romfsOut != "" {
			stagedPath := filepath.Join(romfsOut, filepath.FromSlash(bundleRel))
			if _, statErr := os.Stat(stagedPath); statErr == nil {
				bundlePath = stagedPath
			}
		}
		raw, err := os.ReadFile(bundlePath)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return fmt.Errorf("reading splash bundle %s: %w", bundleRel, err)
		}
		b, err := ParseUnityFS(raw)
		if err != nil {
			return fmt.Errorf("parsing %s: %w", bundleRel, err)
		}
		cabIdx, ressIdx, err := findBundleNodes(b)
		if err != nil {
			return fmt.Errorf("inspecting %s: %w", bundleRel, err)
		}
		sf, err := ParseSerializedFile(b.Nodes[cabIdx].Data)
		if err != nil {
			return fmt.Errorf("parsing CAB in %s: %w", bundleRel, err)
		}
		ress := make([]byte, len(b.Nodes[ressIdx].Data))
		copy(ress, b.Nodes[ressIdx].Data)

		pages := byBundle[bundleRel]
		byTex := make(map[string]ManualPageSpec, len(pages))
		for _, pg := range pages {
			byTex[pg.TexName] = pg
		}

		patched := 0
		for _, o := range sf.Objects {
			if o.ClassID != unityClassTexture2D {
				continue
			}
			meta, err := parseUnityTex2D(o.Data)
			if err != nil {
				continue
			}
			pg, want := byTex[meta.Name]
			if !want {
				continue
			}
			rendered, err := RenderManualPage(opts.RootDir, pg, fonts)
			if err != nil {
				return err
			}
			if rendered.Bounds().Dx() != meta.Width || rendered.Bounds().Dy() != meta.Height {
				return fmt.Errorf("splash %s (%s): rendered %dx%d does not match texture %dx%d",
					pg.ID, meta.Name, rendered.Bounds().Dx(), rendered.Bounds().Dy(), meta.Width, meta.Height)
			}
			if err := encodeNRGBAToTexture2D(meta, rendered, ress); err != nil {
				return fmt.Errorf("encoding splash texture %s: %w", meta.Name, err)
			}
			patched++
		}
		if patched != len(pages) {
			return fmt.Errorf("splash bundle %s: patched %d/%d expected textures", bundleRel, patched, len(pages))
		}
		b.Nodes[ressIdx].Data = ress
		outBytes, err := b.Marshal()
		if err != nil {
			return fmt.Errorf("marshaling %s: %w", bundleRel, err)
		}
		if opts.VerifyRoundTrip {
			if err := verifyBundleRoundTrip(outBytes); err != nil {
				return fmt.Errorf("verifying %s: %w", bundleRel, err)
			}
		}
		if err := writeLayered(bundleRel, outBytes); err != nil {
			return err
		}
		totalPatched += patched
	}
	rep.MinigameSplashesPatched = totalPatched
	return nil
}

// RenderSwitchSplashPreviews renders every splash texture defined in
// translation/switch/minigame_splashes.json into outDir as <id>.png.
func RenderSwitchSplashPreviews(rootDir, outDir string) ([]string, error) {
	spec, ok, err := LoadSwitchSplashesSpec(rootDir)
	if err != nil {
		return nil, err
	}
	if !ok || len(spec.Pages) == 0 {
		return nil, nil
	}
	fonts, err := loadManualFonts(rootDir, spec.Font)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return nil, err
	}
	var written []string
	for _, pg := range spec.Pages {
		img, err := RenderManualPage(rootDir, pg, fonts)
		if err != nil {
			return nil, err
		}
		dst := filepath.Join(outDir, pg.ID+".png")
		if err := writeNRGBAAsPNG(dst, img); err != nil {
			return nil, err
		}
		written = append(written, dst)
	}
	return written, nil
}

// RenderSwitchManualPreviews writes rendered previews of every page in
// translation/switch/manual.json to outDir. Full-screen pages (1920x1080) are
// composited over UImanual_bg (when romfsDir contains ui/manual.assetbundle) so
// reviewers see the exact in-game notebook appearance.
func RenderSwitchManualPreviews(rootDir, romfsDir, outDir string) ([]string, error) {
	spec, ok, err := LoadSwitchManualSpec(rootDir)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("%s not found", manualJSONRel)
	}
	fonts, err := loadManualFonts(rootDir, spec.Font)
	if err != nil {
		return nil, err
	}

	var bgImg *image.NRGBA
	if romfsDir != "" {
		if raw, rerr := os.ReadFile(filepath.Join(romfsDir, filepath.FromSlash(manualBundleRel))); rerr == nil {
			if b, berr := ParseUnityFS(raw); berr == nil {
				if cabIdx, ressIdx, nerr := findBundleNodes(b); nerr == nil {
					if sf, serr := ParseSerializedFile(b.Nodes[cabIdx].Data); serr == nil {
						for _, o := range sf.Objects {
							if o.ClassID != unityClassTexture2D {
								continue
							}
							if meta, merr := parseUnityTex2D(o.Data); merr == nil && meta.Name == "UImanual_bg" {
								bgImg, _ = decodeTexture2DToNRGBA(meta, b.Nodes[ressIdx].Data)
								break
							}
						}
					}
				}
			}
		}
	}

	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return nil, err
	}
	var written []string
	for _, pg := range spec.Pages {
		fg, err := RenderManualPage(rootDir, pg, fonts)
		if err != nil {
			return nil, err
		}
		outImg := fg
		if bgImg != nil && fg.Bounds().Dx() == bgImg.Bounds().Dx() && fg.Bounds().Dy() == bgImg.Bounds().Dy() {
			comp := image.NewNRGBA(bgImg.Bounds())
			copy(comp.Pix, bgImg.Pix)
			for y := 0; y < fg.Bounds().Dy(); y++ {
				for x := 0; x < fg.Bounds().Dx(); x++ {
					o := fg.PixOffset(x, y)
					if fg.Pix[o+3] == 0 {
						continue
					}
					c := color.NRGBA{fg.Pix[o], fg.Pix[o+1], fg.Pix[o+2], fg.Pix[o+3]}
					blendNRGBAOver(comp, x, y, c, 255)
				}
			}
			outImg = comp
		}
		dst := filepath.Join(outDir, pg.ID+".png")
		if err := writeNRGBAAsPNG(dst, outImg); err != nil {
			return nil, err
		}
		written = append(written, dst)
	}
	return written, nil
}
