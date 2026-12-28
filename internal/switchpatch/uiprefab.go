package switchpatch

import (
	"encoding/binary"
	"math"
	"strings"
)

const (
	unityClassGameObject    = 1
	unityClassMonoBehaviour = 114
	unityClassMonoScript    = 115
	unityClassRectTransform = 224

	playerEntryBundleRel = "Data/StreamingAssets/ab/sw/ui/3a28beb38236edd672432eb98309213c1c1cb3f963879edda3d5f6113c248784.assetbundle"
)

// UIPrefabPatchStats counts prefab-level modifications applied to a UI bundle.
type UIPrefabPatchStats struct {
	TextsPatched         int
	LetterSpacingsZeroed int
	LayoutsAdjusted      int
}

// PatchUIPrefabSerializedFile patches hardcoded UIText strings, zeroes extra
// UITextLetterSpacing rates, and applies targeted English layout adjustments
// (speaker box width/alignment in ui/common, 8-char cursor width in ui/player_entry).
func PatchUIPrefabSerializedFile(sf *SerializedFile, bundleRel string, resolver *Resolver) (UIPrefabPatchStats, bool) {
	var st UIPrefabPatchStats
	dirty := false

	// Index MonoScript PathID -> script class name, and component PathID -> GameObject name.
	scripts := map[int64]string{}
	compToGO := map[int64]string{}
	goChildren := map[int64][]int64{} // parent GO PathID -> child GO PathIDs
	rectToGO := map[int64]int64{}
	goNames := map[int64]string{}

	for i := range sf.Objects {
		obj := &sf.Objects[i]
		switch obj.ClassID {
		case unityClassMonoScript:
			if name, ok := readUnityName(obj.Data); ok {
				scripts[obj.PathID] = name
			}
		case unityClassGameObject:
			if gname, comps, ok := parseGameObjectComps(obj.Data); ok {
				goNames[obj.PathID] = gname
				for _, cpid := range comps {
					compToGO[cpid] = gname
				}
			}
		case unityClassRectTransform:
			if len(obj.Data) >= 12 {
				goPID := int64(binary.LittleEndian.Uint64(obj.Data[4:12]))
				rectToGO[obj.PathID] = goPID
			}
		}
	}

	// Build parent -> child GO graph for cursor prefab detection in ui/player_entry
	// and SelectChar child detection in ui/common.
	isPlayerEntry := bundleRel == playerEntryBundleRel
	isCommon := bundleRel == commonBundleRel
	isSaveFile := bundleRel == saveFileTopBundleRel
	isExamination := bundleRel == examinationBundleRel
	if isPlayerEntry || isCommon {
		for i := range sf.Objects {
			obj := &sf.Objects[i]
			if obj.ClassID != unityClassRectTransform || len(obj.Data) < 56 {
				continue
			}
			parentGO := rectToGO[obj.PathID]
			chCnt := int(binary.LittleEndian.Uint32(obj.Data[52:56]))
			if 56+chCnt*12 <= len(obj.Data) {
				for ci := 0; ci < chCnt; ci++ {
					chRT := int64(binary.LittleEndian.Uint64(obj.Data[56+ci*12+4 : 56+ci*12+12]))
					if chGO, ok := rectToGO[chRT]; ok {
						goChildren[parentGO] = append(goChildren[parentGO], chGO)
					}
				}
			}
		}
	}

	cursorViewImageChildGOs := map[int64]bool{}
	selectCharChildGOs := map[int64]bool{}
	if isPlayerEntry {
		for gpid, gname := range goNames {
			if gname == "NameEntryInputCursorView" {
				for _, ch := range goChildren[gpid] {
					cursorViewImageChildGOs[ch] = true
				}
			}
		}
	}
	if isCommon {
		for gpid, gname := range goNames {
			if gname == "MessageWindowSelectCharView" {
				for _, ch := range goChildren[gpid] {
					selectCharChildGOs[ch] = true
				}
			}
		}
	}

	for i := range sf.Objects {
		obj := &sf.Objects[i]
		switch obj.ClassID {
		case unityClassMonoBehaviour:
			if len(obj.Data) < 32 {
				continue
			}
			spid := int64(binary.LittleEndian.Uint64(obj.Data[20:28]))
			sname := scripts[spid]
			nLen := int(binary.LittleEndian.Uint32(obj.Data[28:32]))
			tailOff := 32 + ((nLen + 3) &^ 3)
			if tailOff > len(obj.Data) {
				continue
			}
			tail := obj.Data[tailOff:]

			switch sname {
			case "UITextLetterSpacing":
				if len(tail) >= 4 {
					rate := math.Float32frombits(binary.LittleEndian.Uint32(tail[0:4]))
					if rate != 0 {
						cp := append([]byte(nil), obj.Data...)
						binary.LittleEndian.PutUint32(cp[tailOff:tailOff+4], 0)
						obj.Data = cp
						st.LetterSpacingsZeroed++
						dirty = true
					}
				}

			case "UIText", "Text":
				// Validate UnityEngine.UI.Text tail layout before touching anything:
				// m_Text string starts at tail offset +112.
				if len(tail) < 116 {
					continue
				}
				tLen := int(binary.LittleEndian.Uint32(tail[112:116]))
				afterText := 116 + ((tLen + 3) &^ 3)
				if tLen < 0 || afterText > len(tail) {
					continue
				}
				rem := len(tail) - afterText
				if (sname == "UIText" && rem != 12) || (sname == "Text" && rem != 0) {
					continue
				}

				gname := compToGO[obj.PathID]
				// In ui/common, switch CharNameText alignment from UpperCenter (1) to
				// UpperLeft (0) so longer English names never clip on the left edge,
				// and tint m_Color (tail+12..+28) from stock #A0C8C8 to warm gold (#FFE878)
				// so speaker labels stand out cleanly from white dialogue text in both Classic and HD modes.
				if isCommon && gname == "CharNameText" {
					al := int32(binary.LittleEndian.Uint32(tail[88:92]))
					r := math.Float32frombits(binary.LittleEndian.Uint32(tail[12:16]))
					g := math.Float32frombits(binary.LittleEndian.Uint32(tail[16:20]))
					b := math.Float32frombits(binary.LittleEndian.Uint32(tail[20:24]))
					a := math.Float32frombits(binary.LittleEndian.Uint32(tail[24:28]))
					needAlign := al == 1
					needColor := nearlyEqual(a, 1.0) && !(nearlyEqual(r, 1.0) && nearlyEqual(g, 0.91) && nearlyEqual(b, 0.47))
					if needAlign || needColor {
						cp := append([]byte(nil), obj.Data...)
						if needAlign {
							binary.LittleEndian.PutUint32(cp[tailOff+88:tailOff+92], 0)
						}
						if needColor {
							binary.LittleEndian.PutUint32(cp[tailOff+12:tailOff+16], math.Float32bits(1.0))
							binary.LittleEndian.PutUint32(cp[tailOff+16:tailOff+20], math.Float32bits(0.91))
							binary.LittleEndian.PutUint32(cp[tailOff+20:tailOff+24], math.Float32bits(0.47))
							binary.LittleEndian.PutUint32(cp[tailOff+24:tailOff+28], math.Float32bits(1.0))
						}
						obj.Data = cp
						tail = obj.Data[tailOff:]
						st.LayoutsAdjusted++
						dirty = true
					}
				}
				// Prevent single-line player name fields on Name Entry and Save/Load from
				// ever wrapping onto a second line on wide uppercase glyphs (m_HorizontalOverflow: Wrap 0 -> Overflow 1).
				if (isPlayerEntry || isSaveFile) &&
					(gname == "FamilyNameText" || gname == "FirstNameText" || gname == "NickNameText" || gname == "NicknameText") &&
					len(tail) >= 112 &&
					binary.LittleEndian.Uint32(tail[100:104]) == 0 &&
					nearlyEqual(math.Float32frombits(binary.LittleEndian.Uint32(tail[108:112])), 1.0) {
					cp := append([]byte(nil), obj.Data...)
					binary.LittleEndian.PutUint32(cp[tailOff+100:tailOff+104], 1)
					obj.Data = cp
					tail = obj.Data[tailOff:]
					st.LayoutsAdjusted++
					dirty = true
				}

				if tLen > 0 {
					orig := string(tail[116 : 116+tLen])
					repl := ""
					ok := false
					if isExamination && gname == "ScoreFixedText" && orig == "点" {
						repl, ok = "pt", true
					} else if resolver != nil {
						repl, _, ok = resolver.ResolveUIPrefabText(orig)
					}
					if ok && repl != orig {
						newObj := make([]byte, 0, len(obj.Data)+len(repl))
						newObj = append(newObj, obj.Data[:tailOff+112]...)
						var lb [4]byte
						binary.LittleEndian.PutUint32(lb[:], uint32(len(repl)))
						newObj = append(newObj, lb[:]...)
						newObj = append(newObj, repl...)
						for len(newObj)%4 != 0 {
							newObj = append(newObj, 0)
						}
						newObj = append(newObj, tail[afterText:]...)
						obj.Data = newObj
						st.TextsPatched++
						dirty = true
					}
				}

			case "HorizontalLayoutGroup":
				// Unity 6000 HorizontalLayoutGroup booleans are 4-byte aligned:
				// tail+24 = m_ChildForceExpandWidth, tail+28 = m_ChildForceExpandHeight,
				// tail+32 = m_ChildControlWidth. Enable both ForceExpandWidth and ControlWidth
				// so 8 Name Entry cursors shrink cleanly to 27px each inside 216px (and 2 Birthday
				// cursors shrink to 36px each inside 72px) instead of overflowing at 72px each.
				if isPlayerEntry && len(tail) >= 36 {
					gn := compToGO[obj.PathID]
					if (gn == "InputFamilyNameCursorGroup" || gn == "InputFirstNameCursorGroup" || gn == "InputNickNameCursorGroup" ||
						gn == "InputMonthCursorGroup" || gn == "InputDayCursorGroup" || gn == "InputBloodTypeCursorGroup") &&
						(tail[24] == 0 || tail[32] == 0) {
						cp := append([]byte(nil), obj.Data...)
						cp[tailOff+24] = 1
						cp[tailOff+32] = 1
						obj.Data = cp
						st.LayoutsAdjusted++
						dirty = true
					}
				}

			case "GridLayoutGroup":
				// Widen SelectCharLayout cells (216->260, spacing 72->16; 4*260+3*16=1088px)
				// so longer heroine surnames (Fujisaki, Kisaragi, Tatebayashi) fit in phone choices.
				if isCommon && compToGO[obj.PathID] == "SelectCharLayout" && len(tail) >= 44 {
					cellX := math.Float32frombits(binary.LittleEndian.Uint32(tail[28:32]))
					spX := math.Float32frombits(binary.LittleEndian.Uint32(tail[36:40]))
					if nearlyEqual(cellX, 216.0) && nearlyEqual(spX, 72.0) {
						cp := append([]byte(nil), obj.Data...)
						binary.LittleEndian.PutUint32(cp[tailOff+28:tailOff+32], math.Float32bits(260.0))
						binary.LittleEndian.PutUint32(cp[tailOff+36:tailOff+40], math.Float32bits(16.0))
						obj.Data = cp
						st.LayoutsAdjusted++
						dirty = true
					}
				}

			case "LayoutElement":
				if isCommon && compToGO[obj.PathID] == "MessageWindowTalkTextLineView" && len(tail) >= 8 {
					minW := math.Float32frombits(binary.LittleEndian.Uint32(tail[4:8]))
					if nearlyEqual(minW, 1044.0) {
						cp := append([]byte(nil), obj.Data...)
						binary.LittleEndian.PutUint32(cp[tailOff+4:tailOff+8], math.Float32bits(1104.0))
						obj.Data = cp
						st.LayoutsAdjusted++
						dirty = true
					}
				}
			}

		case unityClassRectTransform:
			if len(obj.Data) < 92 {
				continue
			}
			gname := compToGO[obj.PathID]
			tailStart := len(obj.Data) - 40
			// RectTransform layout:
			// +40..+51: m_LocalScale (x, y, z)
			// tailStart+16..+23: m_AnchoredPosition (x, y)
			// tailStart+24..+31: m_SizeDelta (x, y)
			scX := math.Float32frombits(binary.LittleEndian.Uint32(obj.Data[40:44]))
			posX := math.Float32frombits(binary.LittleEndian.Uint32(obj.Data[tailStart+16 : tailStart+20]))
			szX := math.Float32frombits(binary.LittleEndian.Uint32(obj.Data[tailStart+24 : tailStart+28]))
			szY := math.Float32frombits(binary.LittleEndian.Uint32(obj.Data[tailStart+28 : tailStart+32]))

			if isCommon {
				switch gname {
				case "CharNameText":
					// CharNameMask left clip edge sits at local x=-582; nudge posX right by +8px (-582->-574)
					// so glyphs with negative left bearings (like 'T' in "Tatebayashi:") never clip,
					// and scale slightly (HD 0.76, Classic 3.40) so "Tatebayashi:" leaves a clean ~32px gap before TalkMask.
					if nearlyEqual(scX, 4.5) && nearlyEqual(szX, 42.0) {
						cp := append([]byte(nil), obj.Data...)
						binary.LittleEndian.PutUint32(cp[40:44], math.Float32bits(3.4))
						binary.LittleEndian.PutUint32(cp[tailStart+16:tailStart+20], math.Float32bits(-574.0))
						binary.LittleEndian.PutUint32(cp[tailStart+24:tailStart+28], math.Float32bits(74.0))
						obj.Data = cp
						st.LayoutsAdjusted++
						dirty = true
					} else if nearlyEqual(scX, 1.0) && nearlyEqual(szX, 189.0) {
						cp := append([]byte(nil), obj.Data...)
						binary.LittleEndian.PutUint32(cp[40:44], math.Float32bits(0.76))
						binary.LittleEndian.PutUint32(cp[tailStart+16:tailStart+20], math.Float32bits(-574.0))
						binary.LittleEndian.PutUint32(cp[tailStart+24:tailStart+28], math.Float32bits(330.0))
						obj.Data = cp
						st.LayoutsAdjusted++
						dirty = true
					}
				case "TalkMask":
					// Shift dialogue start right by 84px (posX 131->173, szX 1044->960 -> X=[-307..+653])
					// so right edge stays fixed while opening 265px + 8px left margin for "Tatebayashi:".
					if nearlyEqual(posX, 131.0) && nearlyEqual(szX, 1044.0) {
						cp := append([]byte(nil), obj.Data...)
						binary.LittleEndian.PutUint32(cp[tailStart+16:tailStart+20], math.Float32bits(173.0))
						binary.LittleEndian.PutUint32(cp[tailStart+24:tailStart+28], math.Float32bits(960.0))
						obj.Data = cp
						st.LayoutsAdjusted++
						dirty = true
					}
				case "TalkTextLayout":
					// Scale standard/old dialogue layout slightly horizontally (scX=0.87, szX=1104 -> 960.5px)
					// so it matches the 960px TalkMask exactly (zero left clip) while fitting ~39 English
					// characters per line cleanly inside the green box without touching the right frame.
					// (szY=207; leaves EndingView szY=396 untouched.)
					if nearlyEqual(szX, 1044.0) && nearlyEqual(szY, 207.0) {
						cp := append([]byte(nil), obj.Data...)
						binary.LittleEndian.PutUint32(cp[40:44], math.Float32bits(0.87))
						binary.LittleEndian.PutUint32(cp[tailStart+24:tailStart+28], math.Float32bits(1104.0))
						obj.Data = cp
						st.LayoutsAdjusted++
						dirty = true
					}
				case "DayOfWeekNumText":
					// HD date bar weekday box (scX=1.0, szX=60.0): give two-letter English
					// abbreviations (Su/Mo/Tu/We/Th/Fr/Sa) room inside the [ ] brackets.
					if nearlyEqual(scX, 1.0) && nearlyEqual(szX, 60.0) {
						cp := append([]byte(nil), obj.Data...)
						binary.LittleEndian.PutUint32(cp[40:44], math.Float32bits(0.82))
						binary.LittleEndian.PutUint32(cp[tailStart+24:tailStart+28], math.Float32bits(78.0))
						obj.Data = cp
						st.LayoutsAdjusted++
						dirty = true
					}
				case "MessageWindowTalkTextLineView":
					if nearlyEqual(szX, 1044.0) {
						cp := append([]byte(nil), obj.Data...)
						binary.LittleEndian.PutUint32(cp[tailStart+24:tailStart+28], math.Float32bits(1104.0))
						obj.Data = cp
						st.LayoutsAdjusted++
						dirty = true
					}
				case "MessageWindowSelectCharView":
					if nearlyEqual(szX, 216.0) && nearlyEqual(szY, 72.0) {
						cp := append([]byte(nil), obj.Data...)
						binary.LittleEndian.PutUint32(cp[tailStart+24:tailStart+28], math.Float32bits(260.0))
						obj.Data = cp
						st.LayoutsAdjusted++
						dirty = true
					}
				case "SelectText":
					if selectCharChildGOs[rectToGO[obj.PathID]] {
						if nearlyEqual(scX, 1.0) && nearlyEqual(szX, 216.0) {
							cp := append([]byte(nil), obj.Data...)
							binary.LittleEndian.PutUint32(cp[40:44], math.Float32bits(0.86))
							binary.LittleEndian.PutUint32(cp[tailStart+24:tailStart+28], math.Float32bits(300.0))
							obj.Data = cp
							st.LayoutsAdjusted++
							dirty = true
						} else if nearlyEqual(scX, 4.5) && nearlyEqual(szX, 48.0) {
							cp := append([]byte(nil), obj.Data...)
							binary.LittleEndian.PutUint32(cp[40:44], math.Float32bits(3.8))
							binary.LittleEndian.PutUint32(cp[tailStart+24:tailStart+28], math.Float32bits(68.0))
							obj.Data = cp
							st.LayoutsAdjusted++
							dirty = true
						}
					}
				}
			} else if isPlayerEntry {
				goPID := rectToGO[obj.PathID]
				if cursorViewImageChildGOs[goPID] && nearlyEqual(szX, 72.0) && nearlyEqual(szY, 36.0) {
					// Make BaseImage / SelectAnimImage horizontally stretch to match parent
					// NameEntryInputCursorView width: 72px on Birthday (untouched) and
					// 27px on Name Entry (8 slots controlled by HorizontalLayoutGroup).
					cp := append([]byte(nil), obj.Data...)
					binary.LittleEndian.PutUint32(cp[tailStart+0:tailStart+4], math.Float32bits(0.0))
					binary.LittleEndian.PutUint32(cp[tailStart+8:tailStart+12], math.Float32bits(1.0))
					binary.LittleEndian.PutUint32(cp[tailStart+24:tailStart+28], math.Float32bits(0.0))
					obj.Data = cp
					st.LayoutsAdjusted++
					dirty = true
				} else if ((gname == "FamilyNameText" || gname == "FirstNameText") && nearlyEqual(szX, 50.0)) ||
					(gname == "NickNameText" && szX > 70.0 && szX < 85.0) {
					// Narrow horizontal scale (4.5->3.15) and widen box (76 -> 239.4px)
					// so even 8 wide uppercase letters (W/M) fit cleanly over the 216px underline
					// without wrapping or overlapping adjacent fields.
					cp := append([]byte(nil), obj.Data...)
					binary.LittleEndian.PutUint32(cp[40:44], math.Float32bits(3.15))
					binary.LittleEndian.PutUint32(cp[tailStart+24:tailStart+28], math.Float32bits(76.0))
					obj.Data = cp
					st.LayoutsAdjusted++
					dirty = true
				} else if gname == "InputNickNameCursorGroup" && nearlyEqual(posX, 499.0) && nearlyEqual(szX, 360.0) {
					// Match the 216px width of Family/First cursor groups aligned to NickNameText left edge (x=320).
					cp := append([]byte(nil), obj.Data...)
					binary.LittleEndian.PutUint32(cp[tailStart+16:tailStart+20], math.Float32bits(427.0))
					binary.LittleEndian.PutUint32(cp[tailStart+24:tailStart+28], math.Float32bits(216.0))
					obj.Data = cp
					st.LayoutsAdjusted++
					dirty = true
				} else if gname == "InputMonthCursorGroup" && nearlyEqual(posX, -286.0) && nearlyEqual(szX, 144.0) {
					// Shrink to 72px (2x36px) and align right edge under right-aligned halfwidth MonthText digits.
					cp := append([]byte(nil), obj.Data...)
					binary.LittleEndian.PutUint32(cp[tailStart+16:tailStart+20], math.Float32bits(-254.0))
					binary.LittleEndian.PutUint32(cp[tailStart+24:tailStart+28], math.Float32bits(72.0))
					obj.Data = cp
					st.LayoutsAdjusted++
					dirty = true
				} else if gname == "InputDayCursorGroup" && nearlyEqual(posX, -71.0) && nearlyEqual(szX, 144.0) {
					cp := append([]byte(nil), obj.Data...)
					binary.LittleEndian.PutUint32(cp[tailStart+16:tailStart+20], math.Float32bits(-39.0))
					binary.LittleEndian.PutUint32(cp[tailStart+24:tailStart+28], math.Float32bits(72.0))
					obj.Data = cp
					st.LayoutsAdjusted++
					dirty = true
				} else if gname == "InputBloodTypeCursorGroup" && nearlyEqual(posX, 503.0) && nearlyEqual(szX, 144.0) {
					cp := append([]byte(nil), obj.Data...)
					binary.LittleEndian.PutUint32(cp[tailStart+16:tailStart+20], math.Float32bits(535.0))
					binary.LittleEndian.PutUint32(cp[tailStart+24:tailStart+28], math.Float32bits(72.0))
					obj.Data = cp
					st.LayoutsAdjusted++
					dirty = true
				}
			} else if isSaveFile {
				// Shift Save/Load name, nickname, and club fields left and widen them
				// so 8-character English family/first names never wrap onto a second line.
				switch gname {
				case "FamilyNameText":
					if nearlyEqual(posX, 75.5) && nearlyEqual(szX, 42.0) {
						cp := append([]byte(nil), obj.Data...)
						binary.LittleEndian.PutUint32(cp[tailStart+16:tailStart+20], math.Float32bits(52.0))
						binary.LittleEndian.PutUint32(cp[tailStart+24:tailStart+28], math.Float32bits(56.0))
						obj.Data = cp
						st.LayoutsAdjusted++
						dirty = true
					}
				case "FirstNameText":
					if nearlyEqual(posX, 122.0) && nearlyEqual(szX, 42.0) {
						cp := append([]byte(nil), obj.Data...)
						binary.LittleEndian.PutUint32(cp[tailStart+16:tailStart+20], math.Float32bits(112.0))
						binary.LittleEndian.PutUint32(cp[tailStart+24:tailStart+28], math.Float32bits(56.0))
						obj.Data = cp
						st.LayoutsAdjusted++
						dirty = true
					}
				case "NicknameText":
					if nearlyEqual(posX, 75.5) && nearlyEqual(szX, 80.0) {
						cp := append([]byte(nil), obj.Data...)
						binary.LittleEndian.PutUint32(cp[tailStart+16:tailStart+20], math.Float32bits(52.0))
						binary.LittleEndian.PutUint32(cp[tailStart+24:tailStart+28], math.Float32bits(96.0))
						obj.Data = cp
						st.LayoutsAdjusted++
						dirty = true
					}
				case "ClubNameText":
					if nearlyEqual(posX, 75.5) && nearlyEqual(szX, 60.0) {
						cp := append([]byte(nil), obj.Data...)
						binary.LittleEndian.PutUint32(cp[tailStart+16:tailStart+20], math.Float32bits(52.0))
						binary.LittleEndian.PutUint32(cp[tailStart+24:tailStart+28], math.Float32bits(96.0))
						obj.Data = cp
						st.LayoutsAdjusted++
						dirty = true
					}
				}
			}
		}
	}

	return st, dirty
}

func readUnityName(raw []byte) (string, bool) {
	if len(raw) < 4 {
		return "", false
	}
	n := int(binary.LittleEndian.Uint32(raw[0:4]))
	if n < 0 || 4+n > len(raw) {
		return "", false
	}
	return string(raw[4 : 4+n]), true
}

func parseGameObjectComps(raw []byte) (string, []int64, bool) {
	if len(raw) < 12 {
		return "", nil, false
	}
	cnt := int(binary.LittleEndian.Uint32(raw[0:4]))
	off := 4 + cnt*12
	if cnt < 0 || off+8 > len(raw) {
		return "", nil, false
	}
	comps := make([]int64, cnt)
	for i := 0; i < cnt; i++ {
		comps[i] = int64(binary.LittleEndian.Uint64(raw[4+i*12+4 : 4+i*12+12]))
	}
	nLen := int(binary.LittleEndian.Uint32(raw[off+4 : off+8]))
	if nLen < 0 || off+8+nLen > len(raw) {
		return "", nil, false
	}
	return string(raw[off+8 : off+8+nLen]), comps, true
}

func nearlyEqual(a, b float32) bool {
	return math.Abs(float64(a-b)) < 0.01
}

// isSwitchUIBundle reports whether relPath points to a UI AssetBundle under ab/sw/ui/.
func isSwitchUIBundle(relPath string) bool {
	return strings.HasPrefix(relPath, "Data/StreamingAssets/ab/sw/ui/") && strings.HasSuffix(relPath, ".assetbundle")
}
