package switchpatch

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"
)

// PatchPSFontHalfwidth adjusts the serialized Unity Font object "PSFont" so
// ASCII, fullwidth ASCII, curly quotes, and spaces use compact halfwidth
// horizontal metrics. When atlas pixel data is unavailable (e.g. unit tests),
// it scales advances proportionally without cropping UVs.
func PatchPSFontHalfwidth(fontObj []byte) ([]byte, int, error) {
	return PatchPSFontVWF(fontObj, nil, nil)
}

// PatchPSFontVWF converts the serialized Unity Font object "PSFont" into a
// crisp 1:1 pixel-proportional variable-width font for halfwidth ASCII
// (0x21..0x7E), fullwidth ASCII (0xFF01..0xFF5E), curly quotes (0x2018..0x201D),
// and spaces (0x20, 0x3000). Japanese kana and kanji keep their original 14px
// metrics untouched.
//
// When texObj and resS are provided, each glyph's exact non-empty ink bounds
// are measured from the 512x1024 Alpha8 Tegra X1 atlas so UV rectangles are
// cropped 1:1 without horizontal squishing.
func PatchPSFontVWF(fontObj, texObj, resS []byte) ([]byte, int, error) {
	if len(fontObj) < 80 {
		return nil, 0, errors.New("PSFont object too short")
	}
	nLen := int(binary.LittleEndian.Uint32(fontObj[0:4]))
	if 4+nLen > len(fontObj) {
		return nil, 0, errors.New("PSFont name out of bounds")
	}
	name := string(fontObj[4 : 4+nLen])
	if name != "PSFont" {
		return nil, 0, errors.New("object is not PSFont")
	}
	pos := 4 + ((nLen + 3) &^ 3)

	// Locate vector<CharacterInfo> m_CharacterRects (44 bytes per entry:
	// int32 index, Rectf uv[16], Rectf vert[16], float32 advance, uint8 flipped, pad[3]).
	const entrySize = 44
	rectsOff := -1
	rectsCount := 0
	for off := pos; off <= pos+96 && off+4 <= len(fontObj); off += 4 {
		cnt := int(binary.LittleEndian.Uint32(fontObj[off : off+4]))
		if cnt >= 1000 && cnt <= 8000 && off+4+cnt*entrySize <= len(fontObj) {
			rectsOff = off + 4
			rectsCount = cnt
			break
		}
	}
	if rectsOff < 0 {
		return nil, 0, errors.New("m_CharacterRects not found in PSFont")
	}

	var atlas []byte
	atlasW, atlasH := 512, 1024
	if len(texObj) > 0 && len(resS) > 0 {
		if pix, w, h, ok := decodePSFontAlpha8Atlas(texObj, resS); ok {
			atlas, atlasW, atlasH = pix, w, h
		}
	}

	out := make([]byte, len(fontObj))
	copy(out, fontObj)
	patched := 0

	const (
		vwfKerningGap float32 = 1.0
		spaceAdvance  float32 = 3.5
	)

	for i := 0; i < rectsCount; i++ {
		eOff := rectsOff + i*entrySize
		ch := int32(binary.LittleEndian.Uint32(out[eOff : eOff+4]))

		// Spaces (ASCII 0x20 and fullwidth U+3000 produced by MessageWindowView).
		if ch == 0x20 || ch == 0x3000 {
			binary.LittleEndian.PutUint32(out[eOff+20:eOff+24], math.Float32bits(0))
			binary.LittleEndian.PutUint32(out[eOff+28:eOff+32], math.Float32bits(spaceAdvance))
			binary.LittleEndian.PutUint32(out[eOff+36:eOff+40], math.Float32bits(spaceAdvance))
			patched++
			continue
		}

		isVWFTarget := (ch >= 0x21 && ch <= 0x7e) ||
			(ch >= 0xff01 && ch <= 0xff5e) ||
			ch == 0x2018 || ch == 0x2019 || ch == 0x201c || ch == 0x201d
		if !isVWFTarget {
			continue
		}

		if len(atlas) == atlasW*atlasH {
			uvX := math.Float32frombits(binary.LittleEndian.Uint32(out[eOff+4 : eOff+8]))
			uvY := math.Float32frombits(binary.LittleEndian.Uint32(out[eOff+8 : eOff+12]))
			uvW := math.Float32frombits(binary.LittleEndian.Uint32(out[eOff+12 : eOff+16]))
			uvH := math.Float32frombits(binary.LittleEndian.Uint32(out[eOff+16 : eOff+20]))

			ux := int(math.Round(float64(uvX) * float64(atlasW)))
			uy := int(math.Round(float64(uvY) * float64(atlasH)))
			uw := int(math.Round(float64(uvW) * float64(atlasW)))
			uh := int(math.Round(float64(uvH) * float64(atlasH)))

			minX, maxX := uw, -1
			for dy := 0; dy < uh; dy++ {
				py := uy + dy
				if py < 0 || py >= atlasH {
					continue
				}
				rowOff := py * atlasW
				for dx := 0; dx < uw; dx++ {
					px := ux + dx
					if px < 0 || px >= atlasW {
						continue
					}
					if atlas[rowOff+px] > 32 {
						if dx < minX {
							minX = dx
						}
						if dx > maxX {
							maxX = dx
						}
					}
				}
			}

			if maxX >= minX {
				inkW := float32(maxX - minX + 1)
				newUVX := float32(ux+minX) / float32(atlasW)
				newUVW := inkW / float32(atlasW)
				adv := inkW + vwfKerningGap
				if ch == '.' || ch == ',' || ch == 0xff0e || ch == 0xff0c || ch == '\'' || ch == 0x2018 || ch == 0x2019 {
					if adv < 3.0 {
						adv = 3.0
					}
				}
				binary.LittleEndian.PutUint32(out[eOff+4:eOff+8], math.Float32bits(newUVX))
				binary.LittleEndian.PutUint32(out[eOff+12:eOff+16], math.Float32bits(newUVW))
				binary.LittleEndian.PutUint32(out[eOff+20:eOff+24], math.Float32bits(0))
				binary.LittleEndian.PutUint32(out[eOff+28:eOff+32], math.Float32bits(inkW))
				binary.LittleEndian.PutUint32(out[eOff+36:eOff+40], math.Float32bits(adv))
				patched++
				continue
			}
		}

		// Fallback without atlas pixels: uniform halfwidth scaling.
		adv := math.Float32frombits(binary.LittleEndian.Uint32(out[eOff+36 : eOff+40]))
		if adv <= 8.0 {
			continue
		}
		const targetHalfAdv float32 = 7.5
		scale := targetHalfAdv / adv
		vertX := math.Float32frombits(binary.LittleEndian.Uint32(out[eOff+20 : eOff+24]))
		vertW := math.Float32frombits(binary.LittleEndian.Uint32(out[eOff+28 : eOff+32]))
		binary.LittleEndian.PutUint32(out[eOff+20:eOff+24], math.Float32bits(vertX*scale))
		binary.LittleEndian.PutUint32(out[eOff+28:eOff+32], math.Float32bits(vertW*scale))
		binary.LittleEndian.PutUint32(out[eOff+36:eOff+40], math.Float32bits(targetHalfAdv))
		patched++
	}
	return out, patched, nil
}

// decodePSFontAlpha8Atlas extracts and Tegra-deswizzles the 512x1024 Alpha8
// PSFont texture from a Unity Texture2D object and its companion .resS stream.
func decodePSFontAlpha8Atlas(texObj, resS []byte) ([]byte, int, int, bool) {
	if len(texObj) < 64 {
		return nil, 0, 0, false
	}
	nLen := int(binary.LittleEndian.Uint32(texObj[0:4]))
	if 4+nLen+16 > len(texObj) || string(texObj[4:4+nLen]) != "PSFont" {
		return nil, 0, 0, false
	}
	pos := 4 + ((nLen + 3) &^ 3)
	w := int(binary.LittleEndian.Uint32(texObj[pos+4 : pos+8]))
	h := int(binary.LittleEndian.Uint32(texObj[pos+8 : pos+12]))
	if w != 512 || h != 1024 {
		return nil, 0, 0, false
	}
	idx := bytes.Index(texObj, []byte("archive:/"))
	if idx < 16 {
		return nil, 0, 0, false
	}
	sdOff := binary.LittleEndian.Uint64(texObj[idx-16 : idx-8])
	sdSize := binary.LittleEndian.Uint32(texObj[idx-8 : idx-4])
	if int(sdOff)+int(sdSize) > len(resS) || int(sdSize) < w*h {
		return nil, 0, 0, false
	}
	raw := resS[sdOff : sdOff+uint64(sdSize)]
	dst := make([]byte, w*h)
	gobsX := w / 64
	const bhGobs = 16
	const bh = bhGobs * 8
	for y := 0; y < h; y++ {
		by := y / bh
		gobY := (y % bh) / 8
		igy := y % 8
		for x := 0; x < w; x++ {
			bx := x / 64
			igx := x % 64
			offGob := ((igx >> 5) << 8) | ((igy >> 1) << 6) | (((igx >> 4) & 1) << 5) | ((igy & 1) << 4) | (igx & 0xf)
			srcOff := ((by*gobsX+bx)*bhGobs+gobY)*512 + offGob
			if srcOff < len(raw) {
				dst[y*w+x] = raw[srcOff]
			}
		}
	}
	return dst, w, h, true
}

// PatchTTFHalfwidthFullwidth patches the embedded TrueType font
// "DF-HeiSeiMaruGothic-W4" in-place so fullwidth ASCII (U+FF01..U+FF5E) maps to
// the font's crisp halfwidth ASCII glyphs (0.50 em) and fullwidth space/quotes
// (U+3000, U+2018..U+201D) use halfwidth advances. This ensures New Font mode
// renders English dialogue cleanly despite the engine's fullwidth conversion.
func PatchTTFHalfwidthFullwidth(fontObj []byte) ([]byte, int, error) {
	if len(fontObj) < 256 {
		return nil, 0, errors.New("TTF Font object too short")
	}
	nLen := int(binary.LittleEndian.Uint32(fontObj[0:4]))
	if 4+nLen > len(fontObj) {
		return nil, 0, errors.New("Font name out of bounds")
	}
	if string(fontObj[4:4+nLen]) != "DF-HeiSeiMaruGothic-W4" {
		return nil, 0, errors.New("object is not DF-HeiSeiMaruGothic-W4")
	}
	headTag := bytes.Index(fontObj[80:min(len(fontObj), 1024)], []byte("head"))
	if headTag < 0 {
		return nil, 0, errors.New("TTF head table not found")
	}
	ttfStart := bytes.LastIndex(fontObj[:80+headTag], []byte{0x00, 0x01, 0x00, 0x00})
	if ttfStart < 0 {
		return nil, 0, errors.New("TTF header signature not found")
	}

	out := make([]byte, len(fontObj))
	copy(out, fontObj)
	ttf := out[ttfStart:]
	if len(ttf) < 12 {
		return nil, 0, errors.New("TTF truncated")
	}
	numTables := int(binary.BigEndian.Uint16(ttf[4:6]))
	if 12+numTables*16 > len(ttf) {
		return nil, 0, errors.New("TTF table directory truncated")
	}

	type ttfTable struct {
		dirOff int
		off    int
		length int
	}
	tables := map[string]ttfTable{}
	for i := 0; i < numTables; i++ {
		dOff := 12 + i*16
		tag := string(ttf[dOff : dOff+4])
		tOff := int(binary.BigEndian.Uint32(ttf[dOff+8 : dOff+12]))
		tLen := int(binary.BigEndian.Uint32(ttf[dOff+12 : dOff+16]))
		tables[tag] = ttfTable{dirOff: dOff, off: tOff, length: tLen}
	}

	cmapT, okC := tables["cmap"]
	hmtxT, okH := tables["hmtx"]
	hheaT, okHh := tables["hhea"]
	headT, okHd := tables["head"]
	if !okC || !okH || !okHh || !okHd {
		return nil, 0, errors.New("TTF missing required cmap/hmtx/hhea/head tables")
	}

	numHMetrics := int(binary.BigEndian.Uint16(ttf[hheaT.off+34 : hheaT.off+36]))
	upem := binary.BigEndian.Uint16(ttf[headT.off+18 : headT.off+20])
	halfAdv := upem / 2
	quoteAdv := uint16(float64(upem) * 0.44)

	patched := 0
	// Helper to find ASCII glyph ID via cmap format 4 (in DF-HeiSeiMaruGothic-W4,
	// 0x20..0x7E maps linearly to gid = code + 1, verified dynamically below).
	asciiGid := map[uint32]uint16{}
	quoteGids := map[uint16]bool{}
	var space3000Gid uint16

	nsub := int(binary.BigEndian.Uint16(ttf[cmapT.off+2 : cmapT.off+4]))
	// Pass 1: collect halfwidth ASCII glyph IDs and U+3000 / quote glyph IDs.
	for si := 0; si < nsub; si++ {
		subOff := cmapT.off + int(binary.BigEndian.Uint32(ttf[cmapT.off+4+si*8+4:cmapT.off+4+si*8+8]))
		if subOff+14 > len(ttf) {
			continue
		}
		fmtID := binary.BigEndian.Uint16(ttf[subOff : subOff+2])
		if fmtID != 4 {
			continue
		}
		seg2 := int(binary.BigEndian.Uint16(ttf[subOff+6 : subOff+8]))
		seg := seg2 / 2
		endOff := subOff + 14
		startOff := endOff + seg2 + 2
		deltaOff := startOff + seg2
		roOff := deltaOff + seg2
		for i := 0; i < seg; i++ {
			ec := uint32(binary.BigEndian.Uint16(ttf[endOff+i*2 : endOff+i*2+2]))
			sc := uint32(binary.BigEndian.Uint16(ttf[startOff+i*2 : startOff+i*2+2]))
			if ec == 0xFFFF {
				continue
			}
			idDelta := int16(binary.BigEndian.Uint16(ttf[deltaOff+i*2 : deltaOff+i*2+2]))
			idRO := int(binary.BigEndian.Uint16(ttf[roOff+i*2 : roOff+i*2+2]))
			lookupGid := func(c uint32) uint16 {
				if idRO == 0 {
					return uint16(int32(c) + int32(idDelta))
				}
				p := roOff + i*2 + idRO + int(c-sc)*2
				g := binary.BigEndian.Uint16(ttf[p : p+2])
				if g != 0 {
					g = uint16(int32(g) + int32(idDelta))
				}
				return g
			}
			for c := sc; c <= ec; c++ {
				if c >= 0x20 && c <= 0x7e {
					asciiGid[c] = lookupGid(c)
				} else if c == 0x3000 {
					space3000Gid = lookupGid(c)
				} else if c == 0x2018 || c == 0x2019 || c == 0x201c || c == 0x201d {
					quoteGids[lookupGid(c)] = true
				}
			}
		}
	}

	if len(asciiGid) < 90 {
		return nil, 0, errors.New("TTF ASCII glyph map incomplete")
	}

	// Pass 2: remap U+FF01..U+FF5E in both cmap format 4 and cmap format 12.
	for si := 0; si < nsub; si++ {
		subOff := cmapT.off + int(binary.BigEndian.Uint32(ttf[cmapT.off+4+si*8+4:cmapT.off+4+si*8+8]))
		if subOff+16 > len(ttf) {
			continue
		}
		fmtID := binary.BigEndian.Uint16(ttf[subOff : subOff+2])
		switch fmtID {
		case 4:
			seg2 := int(binary.BigEndian.Uint16(ttf[subOff+6 : subOff+8]))
			seg := seg2 / 2
			endOff := subOff + 14
			startOff := endOff + seg2 + 2
			deltaOff := startOff + seg2
			roOff := deltaOff + seg2
			for i := 0; i < seg; i++ {
				ec := uint32(binary.BigEndian.Uint16(ttf[endOff+i*2 : endOff+i*2+2]))
				sc := uint32(binary.BigEndian.Uint16(ttf[startOff+i*2 : startOff+i*2+2]))
				idRO := int(binary.BigEndian.Uint16(ttf[roOff+i*2 : roOff+i*2+2]))
				if sc >= 0xff01 && ec <= 0xff5e && idRO != 0 {
					// Zero idDelta and overwrite each glyphIdArray entry with the halfwidth ASCII gid.
					binary.BigEndian.PutUint16(ttf[deltaOff+i*2:deltaOff+i*2+2], 0)
					for c := sc; c <= ec; c++ {
						if hg, ok := asciiGid[c-0xfee0]; ok {
							p := roOff + i*2 + idRO + int(c-sc)*2
							binary.BigEndian.PutUint16(ttf[p:p+2], hg)
							patched++
						}
					}
				}
			}
		case 12:
			nGroups := int(binary.BigEndian.Uint32(ttf[subOff+12 : subOff+16]))
			for gi := 0; gi < nGroups; gi++ {
				goff := subOff + 16 + gi*12
				if goff+12 > len(ttf) {
					break
				}
				sc := binary.BigEndian.Uint32(ttf[goff : goff+4])
				ec := binary.BigEndian.Uint32(ttf[goff+4 : goff+8])
				if sc >= 0xff01 && ec <= 0xff5e {
					// Verify all codepoints in [sc..ec] map linearly to halfwidth ASCII gids.
					if baseGid, ok := asciiGid[sc-0xfee0]; ok {
						linear := true
						for c := sc; c <= ec; c++ {
							if asciiGid[c-0xfee0] != baseGid+uint16(c-sc) {
								linear = false
								break
							}
						}
						if linear {
							binary.BigEndian.PutUint32(ttf[goff+8:goff+12], uint32(baseGid))
							patched += int(ec - sc + 1)
						}
					}
				}
			}
		}
	}

	// Pass 3: tighten U+3000 and curly quotes in hmtx (without touching U+3001/U+3002).
	if space3000Gid > 0 && int(space3000Gid) < numHMetrics {
		binary.BigEndian.PutUint16(ttf[hmtxT.off+int(space3000Gid)*4:hmtxT.off+int(space3000Gid)*4+2], halfAdv)
		patched++
	}
	for qgid := range quoteGids {
		if qgid > 0 && int(qgid) < numHMetrics {
			binary.BigEndian.PutUint16(ttf[hmtxT.off+int(qgid)*4:hmtxT.off+int(qgid)*4+2], quoteAdv)
			patched++
		}
	}

	if patched == 0 {
		return fontObj, 0, nil
	}

	// Recompute modified table checksums and head.checkSumAdjustment.
	ttfChecksum := func(b []byte) uint32 {
		var sum uint32
		for i := 0; i+4 <= len(b); i += 4 {
			sum += binary.BigEndian.Uint32(b[i : i+4])
		}
		if rem := len(b) % 4; rem != 0 {
			var tail [4]byte
			copy(tail[:], b[len(b)-rem:])
			sum += binary.BigEndian.Uint32(tail[:])
		}
		return sum
	}
	for _, tag := range []string{"cmap", "hmtx"} {
		t := tables[tag]
		end := min(len(ttf), t.off+t.length)
		binary.BigEndian.PutUint32(ttf[t.dirOff+4:t.dirOff+8], ttfChecksum(ttf[t.off:end]))
	}
	binary.BigEndian.PutUint32(ttf[headT.off+8:headT.off+12], 0)
	headEnd := min(len(ttf), headT.off+headT.length)
	binary.BigEndian.PutUint32(ttf[headT.dirOff+4:headT.dirOff+8], ttfChecksum(ttf[headT.off:headEnd]))
	binary.BigEndian.PutUint32(ttf[headT.off+8:headT.off+12], 0xB1B0AFBA-ttfChecksum(ttf))

	return out, patched, nil
}
