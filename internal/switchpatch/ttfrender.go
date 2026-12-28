package switchpatch

import (
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"os"
	"sort"
	"sync"
)

// TTFFont is a minimal pure-Go TrueType (glyf) outline font parser and
// supersampled anti-aliased rasterizer with zero external dependencies.
type TTFFont struct {
	data           []byte
	unitsPerEm     float64
	ascent         int
	descent        int
	lineGap        int
	numGlyphs      int
	numHMetrics    int
	locaLong       bool
	tables         map[string]ttfTableRec
	cmap           map[rune]uint16
	kern           map[uint32]int16
	glyphCacheMu   sync.Mutex
	glyphCache     map[uint16]*ttfOutline
	advanceCache   []uint16
}

type ttfTableRec struct {
	offset uint32
	length uint32
}

type ttfPt struct {
	x, y    float64
	onCurve bool
}

type ttfOutline struct {
	contours [][]ttfPt
}

// LoadTTFFont parses a TrueType (.ttf) file from disk.
func LoadTTFFont(path string) (*TTFFont, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ParseTTFFont(raw)
}

// ParseTTFFont parses a TrueType (glyf-based) font from memory.
func ParseTTFFont(raw []byte) (*TTFFont, error) {
	if len(raw) < 12 {
		return nil, errors.New("TTF too short")
	}
	sfnt := binary.BigEndian.Uint32(raw[0:4])
	if sfnt != 0x00010000 && sfnt != 0x74727565 {
		return nil, fmt.Errorf("unsupported font sfnt tag 0x%08x (need TrueType glyf)", sfnt)
	}
	numTables := int(binary.BigEndian.Uint16(raw[4:6]))
	if 12+numTables*16 > len(raw) {
		return nil, errors.New("TTF table directory truncated")
	}
	tables := make(map[string]ttfTableRec, numTables)
	for i := 0; i < numTables; i++ {
		off := 12 + i*16
		tag := string(raw[off : off+4])
		tOff := binary.BigEndian.Uint32(raw[off+8 : off+12])
		tLen := binary.BigEndian.Uint32(raw[off+12 : off+16])
		if uint64(tOff)+uint64(tLen) <= uint64(len(raw)) {
			tables[tag] = ttfTableRec{offset: tOff, length: tLen}
		}
	}
	for _, req := range []string{"head", "hhea", "maxp", "loca", "glyf", "cmap", "hmtx"} {
		if _, ok := tables[req]; !ok {
			return nil, fmt.Errorf("TTF missing required table %q", req)
		}
	}

	f := &TTFFont{
		data:       raw,
		tables:     tables,
		cmap:       map[rune]uint16{},
		kern:       map[uint32]int16{},
		glyphCache: map[uint16]*ttfOutline{},
	}

	head := f.tableBytes("head")
	if len(head) < 54 {
		return nil, errors.New("TTF head table too short")
	}
	f.unitsPerEm = float64(binary.BigEndian.Uint16(head[18:20]))
	if f.unitsPerEm <= 0 {
		return nil, errors.New("TTF invalid unitsPerEm")
	}
	f.locaLong = binary.BigEndian.Uint16(head[50:52]) != 0

	hhea := f.tableBytes("hhea")
	if len(hhea) < 36 {
		return nil, errors.New("TTF hhea table too short")
	}
	f.ascent = int(int16(binary.BigEndian.Uint16(hhea[4:6])))
	f.descent = int(int16(binary.BigEndian.Uint16(hhea[6:8])))
	f.lineGap = int(int16(binary.BigEndian.Uint16(hhea[8:10])))
	f.numHMetrics = int(binary.BigEndian.Uint16(hhea[34:36]))

	maxp := f.tableBytes("maxp")
	if len(maxp) < 6 {
		return nil, errors.New("TTF maxp table too short")
	}
	f.numGlyphs = int(binary.BigEndian.Uint16(maxp[4:6]))

	if err := f.parseHMTX(); err != nil {
		return nil, err
	}
	if err := f.parseCMAP(); err != nil {
		return nil, err
	}
	f.parseKERN()
	return f, nil
}

func (f *TTFFont) tableBytes(tag string) []byte {
	rec, ok := f.tables[tag]
	if !ok {
		return nil
	}
	return f.data[rec.offset : rec.offset+rec.length]
}

func (f *TTFFont) parseHMTX() error {
	hmtx := f.tableBytes("hmtx")
	if f.numHMetrics <= 0 || len(hmtx) < f.numHMetrics*4 {
		return errors.New("TTF hmtx table truncated")
	}
	f.advanceCache = make([]uint16, f.numGlyphs)
	var lastAdv uint16
	for i := 0; i < f.numHMetrics && i < f.numGlyphs; i++ {
		lastAdv = binary.BigEndian.Uint16(hmtx[i*4 : i*4+2])
		f.advanceCache[i] = lastAdv
	}
	for i := f.numHMetrics; i < f.numGlyphs; i++ {
		f.advanceCache[i] = lastAdv
	}
	return nil
}

func (f *TTFFont) parseCMAP() error {
	cmap := f.tableBytes("cmap")
	if len(cmap) < 4 {
		return errors.New("TTF cmap too short")
	}
	numSub := int(binary.BigEndian.Uint16(cmap[2:4]))
	if 4+numSub*8 > len(cmap) {
		return errors.New("TTF cmap subtable directory truncated")
	}
	bestOff := -1
	bestScore := -1
	for i := 0; i < numSub; i++ {
		p := 4 + i*8
		plat := binary.BigEndian.Uint16(cmap[p : p+2])
		enc := binary.BigEndian.Uint16(cmap[p+2 : p+4])
		subOff := int(binary.BigEndian.Uint32(cmap[p+4 : p+8]))
		if subOff+4 > len(cmap) {
			continue
		}
		format := binary.BigEndian.Uint16(cmap[subOff : subOff+2])
		score := -1
		if format == 12 && ((plat == 3 && enc == 10) || (plat == 0 && enc == 4)) {
			score = 100
		} else if format == 4 && ((plat == 3 && enc == 1) || (plat == 0 && enc == 3)) {
			score = 80
		} else if format == 4 && plat == 0 {
			score = 60
		}
		if score > bestScore {
			bestScore = score
			bestOff = subOff
		}
	}
	if bestOff < 0 {
		return errors.New("TTF has no supported Unicode cmap subtable")
	}
	sub := cmap[bestOff:]
	format := binary.BigEndian.Uint16(sub[0:2])
	if format == 12 {
		if len(sub) < 16 {
			return errors.New("TTF cmap format 12 truncated")
		}
		nGroups := int(binary.BigEndian.Uint32(sub[12:16]))
		for i := 0; i < nGroups; i++ {
			off := 16 + i*12
			if off+12 > len(sub) {
				break
			}
			startChar := binary.BigEndian.Uint32(sub[off : off+4])
			endChar := binary.BigEndian.Uint32(sub[off+4 : off+8])
			startGID := binary.BigEndian.Uint32(sub[off+8 : off+12])
			for ch := startChar; ch <= endChar && ch <= 0x10FFFF; ch++ {
				gid := startGID + (ch - startChar)
				if int(gid) < f.numGlyphs {
					f.cmap[rune(ch)] = uint16(gid)
				}
			}
		}
		return nil
	}
	if format == 4 {
		if len(sub) < 14 {
			return errors.New("TTF cmap format 4 truncated")
		}
		segCount := int(binary.BigEndian.Uint16(sub[6:8])) / 2
		endCodeOff := 14
		startCodeOff := endCodeOff + segCount*2 + 2
		idDeltaOff := startCodeOff + segCount*2
		idRangeOff := idDeltaOff + segCount*2
		if idRangeOff+segCount*2 > len(sub) {
			return errors.New("TTF cmap format 4 arrays truncated")
		}
		for s := 0; s < segCount; s++ {
			endCode := int(binary.BigEndian.Uint16(sub[endCodeOff+s*2 : endCodeOff+s*2+2]))
			startCode := int(binary.BigEndian.Uint16(sub[startCodeOff+s*2 : startCodeOff+s*2+2]))
			idDelta := int(int16(binary.BigEndian.Uint16(sub[idDeltaOff+s*2 : idDeltaOff+s*2+2])))
			rangeOffset := int(binary.BigEndian.Uint16(sub[idRangeOff+s*2 : idRangeOff+s*2+2]))
			if startCode == 0xFFFF && endCode == 0xFFFF {
				continue
			}
			for ch := startCode; ch <= endCode; ch++ {
				var gid uint16
				if rangeOffset == 0 {
					gid = uint16((ch + idDelta) & 0xFFFF)
				} else {
					pos := idRangeOff + s*2 + rangeOffset + (ch-startCode)*2
					if pos+2 <= len(sub) {
						rawGid := int(binary.BigEndian.Uint16(sub[pos : pos+2]))
						if rawGid != 0 {
							gid = uint16((rawGid + idDelta) & 0xFFFF)
						}
					}
				}
				if int(gid) < f.numGlyphs {
					f.cmap[rune(ch)] = gid
				}
			}
		}
		return nil
	}
	return fmt.Errorf("unsupported cmap format %d", format)
}

func (f *TTFFont) parseKERN() {
	kern := f.tableBytes("kern")
	if len(kern) < 4 {
		return
	}
	version := binary.BigEndian.Uint16(kern[0:2])
	if version != 0 {
		return
	}
	nTables := int(binary.BigEndian.Uint16(kern[2:4]))
	off := 4
	for i := 0; i < nTables && off+6 <= len(kern); i++ {
		tLen := int(binary.BigEndian.Uint16(kern[off+2 : off+4]))
		cov := binary.BigEndian.Uint16(kern[off+4 : off+6])
		if tLen < 6 || off+tLen > len(kern) {
			break
		}
		// Format 0 horizontal kerning (coverage low byte bit0=horizontal, high byte=0)
		if (cov>>8) == 0 && (cov&1) != 0 && off+14 <= len(kern) {
			nPairs := int(binary.BigEndian.Uint16(kern[off+6 : off+8]))
			p := off + 14
			for j := 0; j < nPairs && p+6 <= off+tLen; j++ {
				left := uint32(binary.BigEndian.Uint16(kern[p : p+2]))
				right := uint32(binary.BigEndian.Uint16(kern[p+2 : p+4]))
				val := int16(binary.BigEndian.Uint16(kern[p+4 : p+6]))
				f.kern[(left<<16)|right] = val
				p += 6
			}
		}
		off += tLen
	}
}

func (f *TTFFont) glyphID(r rune) uint16 {
	if gid, ok := f.cmap[r]; ok {
		return gid
	}
	// Graceful fallbacks for typographic punctuation
	switch r {
	case '\u2019', '\u2018':
		if gid, ok := f.cmap['\'']; ok {
			return gid
		}
	case '\u201C', '\u201D':
		if gid, ok := f.cmap['"']; ok {
			return gid
		}
	case '\u2014', '\u2013':
		if gid, ok := f.cmap['-']; ok {
			return gid
		}
	}
	return 0
}

func (f *TTFFont) glyphRange(gid uint16) (uint32, uint32) {
	loca := f.tableBytes("loca")
	i := int(gid)
	if f.locaLong {
		if (i+2)*4 > len(loca) {
			return 0, 0
		}
		return binary.BigEndian.Uint32(loca[i*4 : i*4+4]), binary.BigEndian.Uint32(loca[(i+1)*4 : (i+2)*4])
	}
	if (i+2)*2 > len(loca) {
		return 0, 0
	}
	return uint32(binary.BigEndian.Uint16(loca[i*2:i*2+2])) * 2, uint32(binary.BigEndian.Uint16(loca[(i+1)*2:(i+2)*2])) * 2
}

func (f *TTFFont) outline(gid uint16) *ttfOutline {
	f.glyphCacheMu.Lock()
	if o, ok := f.glyphCache[gid]; ok {
		f.glyphCacheMu.Unlock()
		return o
	}
	f.glyphCacheMu.Unlock()

	o := f.decodeOutline(gid, 0)
	f.glyphCacheMu.Lock()
	f.glyphCache[gid] = o
	f.glyphCacheMu.Unlock()
	return o
}

func (f *TTFFont) decodeOutline(gid uint16, depth int) *ttfOutline {
	if depth > 8 || int(gid) >= f.numGlyphs {
		return &ttfOutline{}
	}
	start, end := f.glyphRange(gid)
	glyf := f.tableBytes("glyf")
	if end <= start || int(end) > len(glyf) || end-start < 10 {
		return &ttfOutline{}
	}
	g := glyf[start:end]
	numContours := int(int16(binary.BigEndian.Uint16(g[0:2])))
	if numContours >= 0 {
		return decodeSimpleGlyph(g, numContours)
	}
	return f.decodeCompoundGlyph(g, depth)
}

func decodeSimpleGlyph(g []byte, numContours int) *ttfOutline {
	if numContours == 0 || 10+numContours*2+2 > len(g) {
		return &ttfOutline{}
	}
	endPts := make([]int, numContours)
	for i := 0; i < numContours; i++ {
		endPts[i] = int(binary.BigEndian.Uint16(g[10+i*2 : 12+i*2]))
	}
	numPts := endPts[numContours-1] + 1
	pos := 10 + numContours*2
	instLen := int(binary.BigEndian.Uint16(g[pos : pos+2]))
	pos += 2 + instLen
	if pos > len(g) {
		return &ttfOutline{}
	}

	flags := make([]byte, 0, numPts)
	for len(flags) < numPts && pos < len(g) {
		fl := g[pos]
		pos++
		flags = append(flags, fl)
		if fl&0x08 != 0 && pos < len(g) {
			rep := int(g[pos])
			pos++
			for r := 0; r < rep && len(flags) < numPts; r++ {
				flags = append(flags, fl)
			}
		}
	}
	if len(flags) < numPts {
		return &ttfOutline{}
	}

	xs := make([]float64, numPts)
	curX := 0
	for i := 0; i < numPts; i++ {
		fl := flags[i]
		if fl&0x02 != 0 {
			if pos >= len(g) {
				return &ttfOutline{}
			}
			dx := int(g[pos])
			pos++
			if fl&0x10 != 0 {
				curX += dx
			} else {
				curX -= dx
			}
		} else if fl&0x10 == 0 {
			if pos+2 > len(g) {
				return &ttfOutline{}
			}
			curX += int(int16(binary.BigEndian.Uint16(g[pos : pos+2])))
			pos += 2
		}
		xs[i] = float64(curX)
	}

	ys := make([]float64, numPts)
	curY := 0
	for i := 0; i < numPts; i++ {
		fl := flags[i]
		if fl&0x04 != 0 {
			if pos >= len(g) {
				return &ttfOutline{}
			}
			dy := int(g[pos])
			pos++
			if fl&0x20 != 0 {
				curY += dy
			} else {
				curY -= dy
			}
		} else if fl&0x20 == 0 {
			if pos+2 > len(g) {
				return &ttfOutline{}
			}
			curY += int(int16(binary.BigEndian.Uint16(g[pos : pos+2])))
			pos += 2
		}
		ys[i] = float64(curY)
	}

	out := &ttfOutline{contours: make([][]ttfPt, 0, numContours)}
	startIdx := 0
	for c := 0; c < numContours; c++ {
		endIdx := endPts[c]
		if endIdx < startIdx || endIdx >= numPts {
			break
		}
		pts := make([]ttfPt, 0, endIdx-startIdx+1)
		for i := startIdx; i <= endIdx; i++ {
			pts = append(pts, ttfPt{x: xs[i], y: ys[i], onCurve: flags[i]&0x01 != 0})
		}
		out.contours = append(out.contours, pts)
		startIdx = endIdx + 1
	}
	return out
}

func (f *TTFFont) decodeCompoundGlyph(g []byte, depth int) *ttfOutline {
	out := &ttfOutline{}
	pos := 10
	for pos+4 <= len(g) {
		flags := binary.BigEndian.Uint16(g[pos : pos+2])
		subGID := binary.BigEndian.Uint16(g[pos+2 : pos+4])
		pos += 4

		var dx, dy float64
		if flags&0x0001 != 0 {
			if pos+4 > len(g) {
				break
			}
			dx = float64(int16(binary.BigEndian.Uint16(g[pos : pos+2])))
			dy = float64(int16(binary.BigEndian.Uint16(g[pos+2 : pos+4])))
			pos += 4
		} else {
			if pos+2 > len(g) {
				break
			}
			dx = float64(int8(g[pos]))
			dy = float64(int8(g[pos+1]))
			pos += 2
		}
		if flags&0x0002 == 0 {
			dx, dy = 0, 0
		}

		a, b, c, d := 1.0, 0.0, 0.0, 1.0
		if flags&0x0008 != 0 {
			if pos+2 > len(g) {
				break
			}
			s := float64(int16(binary.BigEndian.Uint16(g[pos:pos+2]))) / 16384.0
			a, d = s, s
			pos += 2
		} else if flags&0x0040 != 0 {
			if pos+4 > len(g) {
				break
			}
			a = float64(int16(binary.BigEndian.Uint16(g[pos:pos+2]))) / 16384.0
			d = float64(int16(binary.BigEndian.Uint16(g[pos+2:pos+4]))) / 16384.0
			pos += 4
		} else if flags&0x0080 != 0 {
			if pos+8 > len(g) {
				break
			}
			a = float64(int16(binary.BigEndian.Uint16(g[pos:pos+2]))) / 16384.0
			b = float64(int16(binary.BigEndian.Uint16(g[pos+2:pos+4]))) / 16384.0
			c = float64(int16(binary.BigEndian.Uint16(g[pos+4:pos+6]))) / 16384.0
			d = float64(int16(binary.BigEndian.Uint16(g[pos+6:pos+8]))) / 16384.0
			pos += 8
		}

		sub := f.decodeOutline(subGID, depth+1)
		for _, cont := range sub.contours {
			tc := make([]ttfPt, len(cont))
			for i, p := range cont {
				tc[i] = ttfPt{
					x:       a*p.x + c*p.y + dx,
					y:       b*p.x + d*p.y + dy,
					onCurve: p.onCurve,
				}
			}
			out.contours = append(out.contours, tc)
		}
		if flags&0x0020 == 0 {
			break
		}
	}
	return out
}

// AscentPx returns the scaled typographic ascent in pixels.
func (f *TTFFont) AscentPx(sizePx float64) float64 {
	return float64(f.ascent) * sizePx / f.unitsPerEm
}

// DescentPx returns the scaled typographic descent in pixels (typically negative).
func (f *TTFFont) DescentPx(sizePx float64) float64 {
	return float64(f.descent) * sizePx / f.unitsPerEm
}

// KernPx returns the scaled horizontal kerning adjustment in pixels between left and right.
func (f *TTFFont) KernPx(left, right rune, sizePx float64) float64 {
	lg := f.glyphID(left)
	rg := f.glyphID(right)
	if kv, ok := f.kern[(uint32(lg)<<16)|uint32(rg)]; ok {
		return float64(kv) * sizePx / f.unitsPerEm
	}
	return 0
}

// MeasureString computes the exact horizontal advance width of s at sizePx.
func (f *TTFFont) MeasureString(s string, sizePx float64) float64 {
	scale := sizePx / f.unitsPerEm
	var w float64
	var prev uint16
	hasPrev := false
	for _, r := range s {
		gid := f.glyphID(r)
		if hasPrev {
			if kv, ok := f.kern[(uint32(prev)<<16)|uint32(gid)]; ok {
				w += float64(kv) * scale
			}
		}
		if int(gid) < len(f.advanceCache) {
			w += float64(f.advanceCache[gid]) * scale
		}
		prev = gid
		hasPrev = true
	}
	return w
}

type edgeSeg struct {
	x0, y0, x1, y1 float64
	dir            int // +1 downward, -1 upward
}

func flattenContour(pts []ttfPt, scale, ox, baselineY float64) []edgeSeg {
	n := len(pts)
	if n < 2 {
		return nil
	}
	toScreen := func(p ttfPt) (float64, float64) {
		return ox + p.x*scale, baselineY - p.y*scale
	}

	// Expand implied on-curve midpoints so we iterate pure quadratic/linear pieces.
	type curvePt struct {
		x, y    float64
		onCurve bool
	}
	expanded := make([]curvePt, 0, n*2)
	for i := 0; i < n; i++ {
		p0 := pts[i]
		p1 := pts[(i+1)%n]
		x0, y0 := toScreen(p0)
		expanded = append(expanded, curvePt{x: x0, y: y0, onCurve: p0.onCurve})
		if !p0.onCurve && !p1.onCurve {
			x1, y1 := toScreen(p1)
			expanded = append(expanded, curvePt{x: 0.5 * (x0 + x1), y: 0.5 * (y0 + y1), onCurve: true})
		}
	}
	// Rotate so index 0 is on-curve.
	startOn := -1
	for i, p := range expanded {
		if p.onCurve {
			startOn = i
			break
		}
	}
	if startOn < 0 {
		return nil
	}
	ordered := make([]curvePt, len(expanded))
	for i := range expanded {
		ordered[i] = expanded[(startOn+i)%len(expanded)]
	}

	var segs []edgeSeg
	addLine := func(ax, ay, bx, by float64) {
		if math.Abs(by-ay) < 1e-6 {
			return
		}
		if by > ay {
			segs = append(segs, edgeSeg{x0: ax, y0: ay, x1: bx, y1: by, dir: 1})
		} else {
			segs = append(segs, edgeSeg{x0: bx, y0: by, x1: ax, y1: ay, dir: -1})
		}
	}
	addQuad := func(ax, ay, cx, cy, bx, by float64) {
		// Flatness estimate -> choose step count smoothly
		mx := 0.5*(ax+bx) - cx
		my := 0.5*(ay+by) - cy
		dist := math.Hypot(mx, my)
		steps := int(math.Ceil(math.Sqrt(dist*8.0))) + 2
		if steps < 4 {
			steps = 4
		}
		if steps > 24 {
			steps = 24
		}
		px, py := ax, ay
		for s := 1; s <= steps; s++ {
			t := float64(s) / float64(steps)
			u := 1.0 - t
			nx := u*u*ax + 2*u*t*cx + t*t*bx
			ny := u*u*ay + 2*u*t*cy + t*t*by
			addLine(px, py, nx, ny)
			px, py = nx, ny
		}
	}

	m := len(ordered)
	i := 0
	for i < m {
		cur := ordered[i]
		next := ordered[(i+1)%m]
		if next.onCurve {
			addLine(cur.x, cur.y, next.x, next.y)
			i++
		} else {
			after := ordered[(i+2)%m]
			addQuad(cur.x, cur.y, next.x, next.y, after.x, after.y)
			i += 2
		}
	}
	return segs
}

// RasterizeTextMask renders a single line of text into an alpha mask (uint8 0..255)
// covering a canvas of size (w, h) with text origin at (ox, baselineY).
func (f *TTFFont) RasterizeTextMask(text string, sizePx float64, w, h int, ox, baselineY float64) []uint8 {
	mask := make([]uint8, w*h)
	if w <= 0 || h <= 0 || text == "" {
		return mask
	}
	scale := sizePx / f.unitsPerEm
	var segs []edgeSeg
	curX := ox
	var prev uint16
	hasPrev := false
	for _, r := range text {
		gid := f.glyphID(r)
		if hasPrev {
			if kv, ok := f.kern[(uint32(prev)<<16)|uint32(gid)]; ok {
				curX += float64(kv) * scale
			}
		}
		out := f.outline(gid)
		for _, cont := range out.contours {
			segs = append(segs, flattenContour(cont, scale, curX, baselineY)...)
		}
		if int(gid) < len(f.advanceCache) {
			curX += float64(f.advanceCache[gid]) * scale
		}
		prev = gid
		hasPrev = true
	}
	if len(segs) == 0 {
		return mask
	}

	// Compute tight vertical span to avoid scanning empty rows.
	minY := math.Inf(1)
	maxY := math.Inf(-1)
	for _, s := range segs {
		if s.y0 < minY {
			minY = s.y0
		}
		if s.y1 > maxY {
			maxY = s.y1
		}
	}
	yStart := int(math.Floor(minY))
	yEnd := int(math.Ceil(maxY))
	if yStart < 0 {
		yStart = 0
	}
	if yEnd >= h {
		yEnd = h - 1
	}

	const ss = 4 // 4x4 supersampling = 16 subsamples per pixel
	type xHit struct {
		x   float64
		dir int
	}
	hits := make([]xHit, 0, 64)
	rowCov := make([]uint16, w)

	for py := yStart; py <= yEnd; py++ {
		for i := range rowCov {
			rowCov[i] = 0
		}
		for sy := 0; sy < ss; sy++ {
			sampleY := float64(py) + (float64(sy)+0.5)/float64(ss)
			hits = hits[:0]
			for _, s := range segs {
				if sampleY >= s.y0 && sampleY < s.y1 {
					t := (sampleY - s.y0) / (s.y1 - s.y0)
					hits = append(hits, xHit{x: s.x0 + t*(s.x1-s.x0), dir: s.dir})
				}
			}
			if len(hits) < 2 {
				continue
			}
			sort.Slice(hits, func(i, j int) bool { return hits[i].x < hits[j].x })
			winding := 0
			for hi := 0; hi < len(hits)-1; hi++ {
				winding += hits[hi].dir
				if winding == 0 {
					continue
				}
				xL := hits[hi].x
				xR := hits[hi+1].x
				if xR <= 0 || xL >= float64(w) {
					continue
				}
				if xL < 0 {
					xL = 0
				}
				if xR > float64(w) {
					xR = float64(w)
				}
				// Accumulate fractional horizontal coverage inside [xL, xR]
				ix0 := int(math.Floor(xL))
				ix1 := int(math.Floor(xR))
				if ix0 == ix1 {
					if ix0 >= 0 && ix0 < w {
						rowCov[ix0] += uint16(math.Round((xR - xL) * 64.0))
					}
				} else {
					if ix0 >= 0 && ix0 < w {
						rowCov[ix0] += uint16(math.Round((float64(ix0+1) - xL) * 64.0))
					}
					for ix := ix0 + 1; ix < ix1 && ix < w; ix++ {
						if ix >= 0 {
							rowCov[ix] += 64
						}
					}
					if ix1 >= 0 && ix1 < w {
						rowCov[ix1] += uint16(math.Round((xR - float64(ix1)) * 64.0))
					}
				}
			}
		}
		rowOff := py * w
		for px := 0; px < w; px++ {
			c := rowCov[px]
			if c == 0 {
				continue
			}
			// Max possible coverage = ss * 64 = 256
			v := (int(c)*255 + 128) / (ss * 64)
			if v > 255 {
				v = 255
			}
			mask[rowOff+px] = uint8(v)
		}
	}
	return mask
}

// dilateMaskCircular produces a smooth circular outline mask of radius r (in pixels)
// around a text alpha mask using exact Euclidean distance weighting.
func dilateMaskCircular(src []uint8, w, h int, radius float64) []uint8 {
	if radius <= 0 {
		return nil
	}
	dst := make([]uint8, w*h)
	ri := int(math.Ceil(radius + 0.5))
	type tap struct {
		dx, dy int
		weight float64
	}
	var taps []tap
	for dy := -ri; dy <= ri; dy++ {
		for dx := -ri; dx <= ri; dx++ {
			d := math.Hypot(float64(dx), float64(dy))
			if d <= radius+0.75 {
				wgt := 1.0
				if d > radius-0.25 {
					wgt = math.Max(0, math.Min(1, (radius+0.75-d)))
				}
				if wgt > 0 {
					taps = append(taps, tap{dx: dx, dy: dy, weight: wgt})
				}
			}
		}
	}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			a := src[y*w+x]
			if a == 0 {
				continue
			}
			af := float64(a)
			for _, t := range taps {
				nx, ny := x+t.dx, y+t.dy
				if nx < 0 || nx >= w || ny < 0 || ny >= h {
					continue
				}
				v := uint8(math.Round(af * t.weight))
				if v > dst[ny*w+nx] {
					dst[ny*w+nx] = v
				}
			}
		}
	}
	return dst
}

// blendNRGBAOver composites a straight-alpha foreground color (with extra mask alpha 0..255)
// over an NRGBA destination image using proper Porter-Duff Source-Over.
func blendNRGBAOver(dst *image.NRGBA, x, y int, col color.NRGBA, maskA uint8) {
	if maskA == 0 || col.A == 0 {
		return
	}
	b := dst.Bounds()
	if x < b.Min.X || x >= b.Max.X || y < b.Min.Y || y >= b.Max.Y {
		return
	}
	sa := (float64(col.A) / 255.0) * (float64(maskA) / 255.0)
	if sa <= 0 {
		return
	}
	off := dst.PixOffset(x, y)
	da := float64(dst.Pix[off+3]) / 255.0
	outA := sa + da*(1.0-sa)
	if outA <= 1e-6 {
		return
	}
	sr, sg, sb := float64(col.R), float64(col.G), float64(col.B)
	dr, dg, db := float64(dst.Pix[off]), float64(dst.Pix[off+1]), float64(dst.Pix[off+2])
	dst.Pix[off] = clampByte((sr*sa + dr*da*(1.0-sa)) / outA)
	dst.Pix[off+1] = clampByte((sg*sa + dg*da*(1.0-sa)) / outA)
	dst.Pix[off+2] = clampByte((sb*sa + db*da*(1.0-sa)) / outA)
	dst.Pix[off+3] = clampByte(outA * 255.0)
}

func clampByte(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(v + 0.5)
}

// compositeRotatedNRGBA rotates src around its center by deg degrees (counter-clockwise
// when deg < 0 visually tilts upward to the right, matching screen Y-down coords!)
// and alpha-blends it onto dst centered at (dstCX, dstCY).
func compositeRotatedNRGBA(dst, src *image.NRGBA, dstCX, dstCY, deg float64) {
	sw, sh := src.Bounds().Dx(), src.Bounds().Dy()
	scx, scy := float64(sw)/2.0, float64(sh)/2.0
	rad := deg * math.Pi / 180.0
	cosA, sinA := math.Cos(rad), math.Sin(rad)

	// Bounding box on dst
	halfDiag := math.Hypot(scx, scy) + 2
	x0 := int(math.Floor(dstCX - halfDiag))
	x1 := int(math.Ceil(dstCX + halfDiag))
	y0 := int(math.Floor(dstCY - halfDiag))
	y1 := int(math.Ceil(dstCY + halfDiag))
	db := dst.Bounds()
	if x0 < db.Min.X {
		x0 = db.Min.X
	}
	if y0 < db.Min.Y {
		y0 = db.Min.Y
	}
	if x1 > db.Max.X {
		x1 = db.Max.X
	}
	if y1 > db.Max.Y {
		y1 = db.Max.Y
	}

	sample := func(fx, fy float64) (color.NRGBA, bool) {
		if fx < -0.5 || fy < -0.5 || fx > float64(sw)-0.5 || fy > float64(sh)-0.5 {
			return color.NRGBA{}, false
		}
		x0i := int(math.Floor(fx))
		y0i := int(math.Floor(fy))
		tx := fx - float64(x0i)
		ty := fy - float64(y0i)
		get := func(ix, iy int) color.NRGBA {
			if ix < 0 || ix >= sw || iy < 0 || iy >= sh {
				return color.NRGBA{}
			}
			o := src.PixOffset(ix, iy)
			return color.NRGBA{src.Pix[o], src.Pix[o+1], src.Pix[o+2], src.Pix[o+3]}
		}
		c00 := get(x0i, y0i)
		c10 := get(x0i+1, y0i)
		c01 := get(x0i, y0i+1)
		c11 := get(x0i+1, y0i+1)
		w00 := (1 - tx) * (1 - ty)
		w10 := tx * (1 - ty)
		w01 := (1 - tx) * ty
		w11 := tx * ty
		a := w00*float64(c00.A) + w10*float64(c10.A) + w01*float64(c01.A) + w11*float64(c11.A)
		if a <= 0.5 {
			return color.NRGBA{}, false
		}
		pr := w00*float64(c00.R)*float64(c00.A) + w10*float64(c10.R)*float64(c10.A) + w01*float64(c01.R)*float64(c01.A) + w11*float64(c11.R)*float64(c11.A)
		pg := w00*float64(c00.G)*float64(c00.A) + w10*float64(c10.G)*float64(c10.A) + w01*float64(c01.G)*float64(c01.A) + w11*float64(c11.G)*float64(c11.A)
		pb := w00*float64(c00.B)*float64(c00.A) + w10*float64(c10.B)*float64(c10.A) + w01*float64(c01.B)*float64(c01.A) + w11*float64(c11.B)*float64(c11.A)
		return color.NRGBA{
			R: clampByte(pr / a),
			G: clampByte(pg / a),
			B: clampByte(pb / a),
			A: clampByte(a),
		}, true
	}

	for dy := y0; dy < y1; dy++ {
		ry := float64(dy) + 0.5 - dstCY
		for dx := x0; dx < x1; dx++ {
			rx := float64(dx) + 0.5 - dstCX
			// Inverse rotation: screen -> src
			sx := rx*cosA + ry*sinA + scx - 0.5
			sy := -rx*sinA + ry*cosA + scy - 0.5
			if col, ok := sample(sx, sy); ok {
				blendNRGBAOver(dst, dx, dy, col, 255)
			}
		}
	}
}
