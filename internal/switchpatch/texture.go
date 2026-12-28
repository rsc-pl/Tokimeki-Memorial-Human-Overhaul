package switchpatch

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"tokimemo/internal/graphics"
)

const (
	unityClassTexture2D = 28

	titleTopBundleRel     = "Data/StreamingAssets/ab/sw/ui/title/4c2fce8de58beec4c00eb4a0e7cb63798219ef40845fd9ce5caac9e679862428.assetbundle"
	staffrollCommonRel    = "Data/StreamingAssets/ab/sw/ui/staffroll/4a9ffa613548c02785cdaad16932a9ea7c9d18bac652773b195e725ee75ff090.assetbundle"
	endAlbumSaveBundleRel = "Data/StreamingAssets/ab/sw/ui/6f9899be2135cbeef1b82f5b6fd23637827c38ad92f4729daf3dc4d0b9b22e5d.assetbundle"
	commonBundleRel       = "Data/StreamingAssets/ab/sw/ui/4a9ffa613548c02785cdaad16932a9ea7c9d18bac652773b195e725ee75ff090.assetbundle"
	examinationBundleRel  = "Data/StreamingAssets/ab/sw/ui/415007c60aa89fec02a6b6272b128c70c3a315bf6fe8ffca9b2ca7c9bea33a4d.assetbundle"
	inputBoardBundleRel   = "Data/StreamingAssets/ab/sw/ui/1e60883bc9321ff22c13e0622ab214b8e3b42306c950776d6bba7548e74948a5.assetbundle"
	evsAdjustBundleRel    = "Data/StreamingAssets/ab/sw/ui/cffdcc14916eb65cf3d9e14cf44a20bd9c0c789e11b84204806122ef5a82259d.assetbundle"
	saveFileTopBundleRel  = "Data/StreamingAssets/ab/sw/ui/save_file/4c2fce8de58beec4c00eb4a0e7cb63798219ef40845fd9ce5caac9e679862428.assetbundle"
	battleBundleRel       = "Data/StreamingAssets/ab/sw/minigame/battle/4f538d8c86b4ef2dd6420c5cb6e977af2bee68423b5e6b2b2e838e3fce523b18.assetbundle"
)

// SwitchGraphicTarget identifies one Texture2D inside a Switch AssetBundle
// uniquely by bundle path, texture name, and pixel dimensions (necessary because
// ui/common stores Classic and HD variants under identical texture names).
type SwitchGraphicTarget struct {
	BundleRel string
	TexName   string
	Width     int
	Height    int
	Scale     bool // when true, smoothly rescale source PNG to (Width, Height)
}

// SwitchGraphicSpec maps one editable PNG under graphics/switch/ to one or more
// Texture2D targets inside Switch AssetBundles.
type SwitchGraphicSpec struct {
	Filename    string
	Description string
	Primary     SwitchGraphicTarget
	Mirrors     []SwitchGraphicTarget
}

// BuiltinSwitchGraphicSpecs returns all supported editable Switch UI graphics
// (both Classic and HD variants where the game distinguishes them).
func BuiltinSwitchGraphicSpecs() []SwitchGraphicSpec {
	return []SwitchGraphicSpec{
		// Title & staffroll logos (HD + Classic)
		{
			Filename:    "title_logo_hd.png",
			Description: "Main HD title logo (also mirrored to album save and staffroll HD)",
			Primary:     SwitchGraphicTarget{BundleRel: titleTopBundleRel, TexName: "o_title.opd.004.TITLE_08", Width: 1218, Height: 652},
			Mirrors: []SwitchGraphicTarget{
				{BundleRel: endAlbumSaveBundleRel, TexName: "tokimeki", Width: 1218, Height: 652},
				{BundleRel: staffrollCommonRel, TexName: "o_sti.title_new", Width: 920, Height: 492, Scale: true},
			},
		},
		{
			Filename:    "title_logo_classic.png",
			Description: "Classic pixel logo (staffroll classic mode)",
			Primary:     SwitchGraphicTarget{BundleRel: staffrollCommonRel, TexName: "o_sti.title_old", Width: 200, Height: 128},
		},
		// Title menu buttons (shared across modes)
		{
			Filename:    "title_menu_start_selected.png",
			Description: "Title menu: GAME START (selected)",
			Primary:     SwitchGraphicTarget{BundleRel: titleTopBundleRel, TexName: "o_title.opd.001.TITLE_02", Width: 576, Height: 64},
		},
		{
			Filename:    "title_menu_start.png",
			Description: "Title menu: GAME START (unselected)",
			Primary:     SwitchGraphicTarget{BundleRel: titleTopBundleRel, TexName: "o_title.opd.002.TITLE_03", Width: 576, Height: 64},
		},
		{
			Filename:    "title_menu_options_selected.png",
			Description: "Title menu: OPTIONS (selected)",
			Primary:     SwitchGraphicTarget{BundleRel: titleTopBundleRel, TexName: "o_title.opd.003.TITLE_04", Width: 576, Height: 64},
		},
		{
			Filename:    "title_menu_options.png",
			Description: "Title menu: OPTIONS (unselected)",
			Primary:     SwitchGraphicTarget{BundleRel: titleTopBundleRel, TexName: "o_title.opd.004.TITLE_05", Width: 576, Height: 64},
		},
		{
			Filename:    "title_menu_extra_selected.png",
			Description: "Title menu: EXTRA (selected)",
			Primary:     SwitchGraphicTarget{BundleRel: titleTopBundleRel, TexName: "o_title.opd.004.TITLE_06", Width: 576, Height: 64},
		},
		{
			Filename:    "title_menu_extra.png",
			Description: "Title menu: EXTRA (unselected)",
			Primary:     SwitchGraphicTarget{BundleRel: titleTopBundleRel, TexName: "o_title.opd.004.TITLE_07", Width: 576, Height: 64},
		},
		{
			Filename:    "title_help_manual.png",
			Description: "Title screen: + Manual prompt",
			Primary:     SwitchGraphicTarget{BundleRel: titleTopBundleRel, TexName: "o_title.opd.004.TITLE_10", Width: 200, Height: 36},
		},
		// Main screen HUD stat bar & date bar (Classic + HD pairs in ui/common)
		{
			Filename:    "hud_stats_classic.png",
			Description: "Main HUD top stat labels (Classic 296x67)",
			Primary:     SwitchGraphicTarget{BundleRel: commonBundleRel, TexName: "o_main.opd.061.WAKU02", Width: 296, Height: 67},
		},
		{
			Filename:    "hud_stats_hd.png",
			Description: "Main HUD top stat labels (HD 1440x276)",
			Primary:     SwitchGraphicTarget{BundleRel: commonBundleRel, TexName: "o_main.opd.061.WAKU02", Width: 1440, Height: 276},
		},
		{
			Filename:    "hud_date_classic.png",
			Description: "Main HUD right date bar (Classic 40x139)",
			Primary:     SwitchGraphicTarget{BundleRel: commonBundleRel, TexName: "o_main.opd.060.WAKU01", Width: 40, Height: 139},
		},
		{
			Filename:    "hud_date_hd.png",
			Description: "Main HUD right date bar (HD 180x626)",
			Primary:     SwitchGraphicTarget{BundleRel: commonBundleRel, TexName: "o_main.opd.060.WAKU01", Width: 180, Height: 626},
		},
		{
			Filename:    "hud_date_font.png",
			Description: "Main HUD digits and weekday kanji sheet (128x32)",
			Primary:     SwitchGraphicTarget{BundleRel: commonBundleRel, TexName: "date_font", Width: 128, Height: 32},
		},
		// Examination results header
		{
			Filename:    "exam_results_header.png",
			Description: "Final exam results header frame (320x152)",
			Primary:     SwitchGraphicTarget{BundleRel: examinationBundleRel, TexName: "o_siken.opd.000.SIKEN_01", Width: 320, Height: 152},
		},
		// Switch side panels (Biorhythm & Weekly Schedule)
		{
			Filename:    "sidebar_schedule.png",
			Description: "Right sidebar header: This Week's Schedule (40x28)",
			Primary:     SwitchGraphicTarget{BundleRel: commonBundleRel, TexName: "Side_info_01", Width: 40, Height: 28},
		},
		{
			Filename:    "sidebar_biorhythm.png",
			Description: "Left sidebar header: Biorhythm (40x28)",
			Primary:     SwitchGraphicTarget{BundleRel: commonBundleRel, TexName: "Side_info_02", Width: 40, Height: 28},
		},
		{
			Filename:    "sidebar_body.png",
			Description: "Left sidebar biorhythm box: Body (40x48)",
			Primary:     SwitchGraphicTarget{BundleRel: commonBundleRel, TexName: "Side_info_03", Width: 40, Height: 48},
		},
		{
			Filename:    "sidebar_sensitivity.png",
			Description: "Left sidebar biorhythm box: Mind/Sensitivity (40x48)",
			Primary:     SwitchGraphicTarget{BundleRel: commonBundleRel, TexName: "Side_info_04", Width: 40, Height: 48},
		},
		{
			Filename:    "sidebar_mind.png",
			Description: "Left sidebar biorhythm box: Intellect (40x48)",
			Primary:     SwitchGraphicTarget{BundleRel: commonBundleRel, TexName: "Side_info_05", Width: 40, Height: 48},
		},
		// Name entry frames & keyboard tabs (tabs mirrored to ui/input_board)
		{
			Filename:    "name_entry_top.png",
			Description: "Name entry top bar and frame: Name / Nickname (304x144)",
			Primary:     SwitchGraphicTarget{BundleRel: playerEntryBundleRel, TexName: "o_name.opd.000.NAME_00", Width: 304, Height: 144},
		},
		{
			Filename:    "name_entry_birthday.png",
			Description: "Birthday and blood type selection frame (296x192)",
			Primary:     SwitchGraphicTarget{BundleRel: playerEntryBundleRel, TexName: "o_name.opd.001.NAME_01", Width: 296, Height: 192},
		},
		{
			Filename:    "name_entry_confirm_player.png",
			Description: "Player profile confirmation frame (288x168)",
			Primary:     SwitchGraphicTarget{BundleRel: playerEntryBundleRel, TexName: "o_name.opd.002.NAME_02", Width: 288, Height: 168},
		},
		{
			Filename:    "name_entry_confirm_heroine.png",
			Description: "Heroine profile confirmation frame (288x168)",
			Primary:     SwitchGraphicTarget{BundleRel: playerEntryBundleRel, TexName: "o_name.opd.014.NAME_0E", Width: 288, Height: 168},
		},
		{
			Filename:    "name_entry_tab_abc.png",
			Description: "Keyboard tab 1: ABC (replaces Hiragana, 32x16)",
			Primary:     SwitchGraphicTarget{BundleRel: playerEntryBundleRel, TexName: "o_name.opd.015.NAME_0F", Width: 32, Height: 16},
			Mirrors: []SwitchGraphicTarget{
				{BundleRel: inputBoardBundleRel, TexName: "input_type01", Width: 32, Height: 16},
			},
		},
		{
			Filename:    "name_entry_tab_kana.png",
			Description: "Keyboard tab 2: Kana (32x16)",
			Primary:     SwitchGraphicTarget{BundleRel: playerEntryBundleRel, TexName: "o_name.opd.017.NAME_11", Width: 32, Height: 16},
			Mirrors: []SwitchGraphicTarget{
				{BundleRel: inputBoardBundleRel, TexName: "input_type02", Width: 32, Height: 16},
			},
		},
		{
			Filename:    "name_entry_tab_sym.png",
			Description: "Keyboard tab 3: Sym (32x16)",
			Primary:     SwitchGraphicTarget{BundleRel: playerEntryBundleRel, TexName: "o_name.opd.019.NAME_13", Width: 32, Height: 16},
			Mirrors: []SwitchGraphicTarget{
				{BundleRel: inputBoardBundleRel, TexName: "input_type03", Width: 32, Height: 16},
			},
		},
		{
			Filename:    "name_entry_tab_kanji.png",
			Description: "Keyboard tab 4: Kanji (32x16)",
			Primary:     SwitchGraphicTarget{BundleRel: playerEntryBundleRel, TexName: "o_name.opd.021.NAME_15", Width: 32, Height: 16},
			Mirrors: []SwitchGraphicTarget{
				{BundleRel: inputBoardBundleRel, TexName: "input_type04", Width: 32, Height: 16},
			},
		},
		{
			Filename:    "name_entry_tab_ok.png",
			Description: "Keyboard tab 5: OK (32x16)",
			Primary:     SwitchGraphicTarget{BundleRel: playerEntryBundleRel, TexName: "o_name.opd.023.NAME_17", Width: 32, Height: 16},
			Mirrors: []SwitchGraphicTarget{
				{BundleRel: inputBoardBundleRel, TexName: "input_type05", Width: 32, Height: 16},
			},
		},
		// Seamless underline cursor sprites for proportional English names (16x8, mirrored to ui/input_board and EVS adjust)
		{
			Filename:    "name_entry_cursor_blue.png",
			Description: "Name entry active underline bar frame 1 (blue, 16x8)",
			Primary:     SwitchGraphicTarget{BundleRel: playerEntryBundleRel, TexName: "o_name.opd.010.NAME_0A", Width: 16, Height: 8},
			Mirrors: []SwitchGraphicTarget{
				{BundleRel: inputBoardBundleRel, TexName: "input_cursor01", Width: 16, Height: 8},
				{BundleRel: evsAdjustBundleRel, TexName: "InputMarkActive1", Width: 16, Height: 8},
			},
		},
		{
			Filename:    "name_entry_cursor_pink.png",
			Description: "Name entry active underline bar frame 2 (pink, 16x8)",
			Primary:     SwitchGraphicTarget{BundleRel: playerEntryBundleRel, TexName: "o_name.opd.011.NAME_0B", Width: 16, Height: 8},
			Mirrors: []SwitchGraphicTarget{
				{BundleRel: inputBoardBundleRel, TexName: "input_cursor02", Width: 16, Height: 8},
				{BundleRel: evsAdjustBundleRel, TexName: "InputMarkActive2", Width: 16, Height: 8},
			},
		},
		{
			Filename:    "name_entry_cursor_yellow.png",
			Description: "Name entry active underline bar frame 3 (yellow, 16x8)",
			Primary:     SwitchGraphicTarget{BundleRel: playerEntryBundleRel, TexName: "o_name.opd.012.NAME_0C", Width: 16, Height: 8},
			Mirrors: []SwitchGraphicTarget{
				{BundleRel: inputBoardBundleRel, TexName: "input_cursor03", Width: 16, Height: 8},
				{BundleRel: evsAdjustBundleRel, TexName: "InputMarkActive3", Width: 16, Height: 8},
			},
		},
		{
			Filename:    "name_entry_cursor_base.png",
			Description: "Name entry seamless underline bar base with drop shadow (16x8)",
			Primary:     SwitchGraphicTarget{BundleRel: playerEntryBundleRel, TexName: "o_name.opd.013.NAME_0D", Width: 16, Height: 8},
			Mirrors: []SwitchGraphicTarget{
				{BundleRel: inputBoardBundleRel, TexName: "input_cursor04", Width: 16, Height: 8},
				{BundleRel: evsAdjustBundleRel, TexName: "InputMarkNormal", Width: 16, Height: 8},
			},
		},
		// EVS accent adjustment buttons (ui/cffdcc14)
		{Filename: "evs_adjust_auto.png", Description: "EVS accent auto button: Auto (132x24)", Primary: SwitchGraphicTarget{BundleRel: evsAdjustBundleRel, TexName: "evs_adjust_04", Width: 132, Height: 24}},
		{Filename: "evs_adjust_listen.png", Description: "EVS accent preview button: Listen (60x28)", Primary: SwitchGraphicTarget{BundleRel: evsAdjustBundleRel, TexName: "evs_adjust_08", Width: 60, Height: 28}},
		{Filename: "evs_adjust_confirm.png", Description: "EVS accent confirm button: Confirm (60x28)", Primary: SwitchGraphicTarget{BundleRel: evsAdjustBundleRel, TexName: "evs_adjust_09", Width: 60, Height: 28}},
		// RPG Battle damage font sheet with Miss label (minigame/battle)
		{Filename: "battle_font_number.png", Description: "RPG Battle digits and Miss label (128x80)", Primary: SwitchGraphicTarget{BundleRel: battleBundleRel, TexName: "font_number", Width: 128, Height: 80}},
		// Save / Load file-select screen (ui/save_file/top)
		{Filename: "save_file_btn_01.png", Description: "Save screen button 01 (76x36)", Primary: SwitchGraphicTarget{BundleRel: saveFileTopBundleRel, TexName: "o_file.P_BUT_01", Width: 76, Height: 36}},
		{Filename: "save_file_btn_02.png", Description: "Save screen button 02 (76x36)", Primary: SwitchGraphicTarget{BundleRel: saveFileTopBundleRel, TexName: "o_file.P_BUT_02", Width: 76, Height: 36}},
		{Filename: "save_file_btn_03.png", Description: "Save screen button 03 (76x36)", Primary: SwitchGraphicTarget{BundleRel: saveFileTopBundleRel, TexName: "o_file.P_BUT_03", Width: 76, Height: 36}},
		{Filename: "save_file_btn_04.png", Description: "Save screen button 04 (76x36)", Primary: SwitchGraphicTarget{BundleRel: saveFileTopBundleRel, TexName: "o_file.P_BUT_04", Width: 76, Height: 36}},
		{Filename: "save_file_btn_05.png", Description: "Save screen button 05 (76x36)", Primary: SwitchGraphicTarget{BundleRel: saveFileTopBundleRel, TexName: "o_file.P_BUT_05", Width: 76, Height: 36}},
		{Filename: "save_file_btn_06.png", Description: "Save screen button 06 (76x36)", Primary: SwitchGraphicTarget{BundleRel: saveFileTopBundleRel, TexName: "o_file.P_BUT_06", Width: 76, Height: 36}},
		{Filename: "save_file_btn_07.png", Description: "Save screen button 07 (76x36)", Primary: SwitchGraphicTarget{BundleRel: saveFileTopBundleRel, TexName: "o_file.P_BUT_07", Width: 76, Height: 36}},
		{Filename: "save_file_btn_08.png", Description: "Save screen button 08 (76x36)", Primary: SwitchGraphicTarget{BundleRel: saveFileTopBundleRel, TexName: "o_file.P_BUT_08", Width: 76, Height: 36}},
		{Filename: "save_file_btn_09.png", Description: "Save screen button 09 (76x36)", Primary: SwitchGraphicTarget{BundleRel: saveFileTopBundleRel, TexName: "o_file.P_BUT_09", Width: 76, Height: 36}},
		{Filename: "save_file_btn_10.png", Description: "Save screen button 10 (76x36)", Primary: SwitchGraphicTarget{BundleRel: saveFileTopBundleRel, TexName: "o_file.P_BUT_10", Width: 76, Height: 36}},
		{Filename: "save_file_btn_11.png", Description: "Save screen button 11 (76x36)", Primary: SwitchGraphicTarget{BundleRel: saveFileTopBundleRel, TexName: "o_file.P_BUT_11", Width: 76, Height: 36}},
		{Filename: "save_file_clears.png", Description: "Save screen header: Clear Count (96x16)", Primary: SwitchGraphicTarget{BundleRel: saveFileTopBundleRel, TexName: "o_file.P_CLI_01", Width: 96, Height: 16}},
		{Filename: "save_file_ratings.png", Description: "Save screen header: Girl Ratings (96x16)", Primary: SwitchGraphicTarget{BundleRel: saveFileTopBundleRel, TexName: "o_file.P_HYO_01", Width: 96, Height: 16}},
		{Filename: "save_file_info.png", Description: "Save card labels: Name/Nick/Club/Clears/Memo (178x96)", Primary: SwitchGraphicTarget{BundleRel: saveFileTopBundleRel, TexName: "o_file.P_NAM_01", Width: 178, Height: 96}},
		{Filename: "save_file_stats.png", Description: "Save card labels: Stats table (168x96)", Primary: SwitchGraphicTarget{BundleRel: saveFileTopBundleRel, TexName: "o_file.P_PAL_01", Width: 168, Height: 96}},
		{Filename: "save_file_prev.png", Description: "Save slot pager: <Prev (40x16)", Primary: SwitchGraphicTarget{BundleRel: saveFileTopBundleRel, TexName: "o_file.opd.062", Width: 40, Height: 16}},
		{Filename: "save_file_next.png", Description: "Save slot pager: Next> (40x16)", Primary: SwitchGraphicTarget{BundleRel: saveFileTopBundleRel, TexName: "o_file.opd.063", Width: 40, Height: 16}},
		{Filename: "save_file_edit.png", Description: "Save card memo button: Edit (28x16)", Primary: SwitchGraphicTarget{BundleRel: saveFileTopBundleRel, TexName: "o_file.opd.064", Width: 28, Height: 16}},
		{Filename: "save_file_bg.png", Description: "Save screen background with card row labels (428x240)", Primary: SwitchGraphicTarget{BundleRel: saveFileTopBundleRel, TexName: "f_fil_02.ful", Width: 428, Height: 240}},
	}
}

// unityTex2D holds parsed metadata for a Unity 6000 Texture2D object backed by .resS.
type unityTex2D struct {
	Name            string
	Width           int
	Height          int
	Format          uint32 // 3 = RGB24, 4 = RGBA32
	StreamOff       int
	StreamSize      int
	Swizzled        bool
	BlockHeightLog2 int
}

func (m unityTex2D) matches(t SwitchGraphicTarget) bool {
	return m.Name == t.TexName && m.Width == t.Width && m.Height == t.Height
}

func parseUnityTex2D(raw []byte) (unityTex2D, error) {
	if len(raw) < 64 {
		return unityTex2D{}, errors.New("Texture2D too short")
	}
	nLen := int(binary.LittleEndian.Uint32(raw[0:4]))
	if 4+nLen > len(raw) {
		return unityTex2D{}, errors.New("Texture2D name out of bounds")
	}
	name := string(raw[4 : 4+nLen])
	pos := 4 + ((nLen + 3) &^ 3)
	if pos+24 > len(raw) {
		return unityTex2D{}, errors.New("Texture2D dimensions out of bounds")
	}
	w := int(binary.LittleEndian.Uint32(raw[pos+4 : pos+8]))
	h := int(binary.LittleEndian.Uint32(raw[pos+8 : pos+12]))
	fmtID := binary.LittleEndian.Uint32(raw[pos+20 : pos+24])

	spos := bytes.Index(raw, []byte("archive:/"))
	if spos < 16 {
		return unityTex2D{}, fmt.Errorf("Texture2D %q has no archive StreamingInfo", name)
	}
	soff := int(binary.LittleEndian.Uint64(raw[spos-16 : spos-8]))
	ssz := int(binary.LittleEndian.Uint32(raw[spos-8 : spos-4]))

	swizzled := false
	bhLog2 := 0
	if pos+100 <= len(raw) {
		blobLen := int(binary.LittleEndian.Uint32(raw[pos+84 : pos+88]))
		if blobLen >= 12 && pos+88+blobLen <= len(raw) {
			swizzled = true
			bhLog2 = int(binary.LittleEndian.Uint32(raw[pos+88+8 : pos+88+12]))
		}
	}
	return unityTex2D{
		Name:            name,
		Width:           w,
		Height:          h,
		Format:          fmtID,
		StreamOff:       soff,
		StreamSize:      ssz,
		Swizzled:        swizzled,
		BlockHeightLog2: bhLog2,
	}, nil
}

// tegraGOBOffset computes the byte offset of pixel (x, y) inside a Tegra X1
// block-linear GOB surface (64 bytes x 8 rows per GOB).
func tegraGOBOffset(x, y, bpp, gobsX, bh int) int {
	blockH := 8 * bh
	by := y / blockH
	ly := y % blockH
	gobY := ly / 8
	gy := ly % 8
	xb := x * bpp
	gx := xb / 64
	lx := xb % 64
	gobOff := ((lx & 0x20) << 3) | ((gy & 0x06) << 5) | ((lx & 0x10) << 1) | ((gy & 0x01) << 4) | (lx & 0x0f)
	return ((by*gobsX+gx)*bh+gobY)*512 + gobOff
}

// decodeTexture2DToNRGBA converts a Switch Texture2D payload from .resS into a
// standard top-down non-premultiplied *image.NRGBA (flipping Unity's bottom-up row order).
func decodeTexture2DToNRGBA(meta unityTex2D, ress []byte) (*image.NRGBA, error) {
	if meta.StreamOff < 0 || meta.StreamOff+meta.StreamSize > len(ress) {
		return nil, fmt.Errorf("Texture2D %q stream slice out of bounds", meta.Name)
	}
	pix := ress[meta.StreamOff : meta.StreamOff+meta.StreamSize]
	img := image.NewNRGBA(image.Rect(0, 0, meta.Width, meta.Height))

	if meta.Swizzled {
		const bpp = 4
		bh := 1 << meta.BlockHeightLog2
		gobsX := (meta.Width*bpp + 63) / 64
		for uy := 0; uy < meta.Height; uy++ {
			py := meta.Height - 1 - uy
			for x := 0; x < meta.Width; x++ {
				off := tegraGOBOffset(x, uy, bpp, gobsX, bh)
				if off+4 > len(pix) {
					continue
				}
				a := pix[off+3]
				if meta.Format == 3 {
					a = 255
				}
				img.SetNRGBA(x, py, color.NRGBA{R: pix[off], G: pix[off+1], B: pix[off+2], A: a})
			}
		}
		return img, nil
	}

	switch meta.Format {
	case 4: // Linear RGBA32
		if len(pix) < meta.Width*meta.Height*4 {
			return nil, fmt.Errorf("linear RGBA32 %q truncated", meta.Name)
		}
		for uy := 0; uy < meta.Height; uy++ {
			py := meta.Height - 1 - uy
			rowOff := uy * meta.Width * 4
			for x := 0; x < meta.Width; x++ {
				p := rowOff + x*4
				img.SetNRGBA(x, py, color.NRGBA{R: pix[p], G: pix[p+1], B: pix[p+2], A: pix[p+3]})
			}
		}
		return img, nil
	case 3: // Linear RGB24
		if len(pix) < meta.Width*meta.Height*3 {
			return nil, fmt.Errorf("linear RGB24 %q truncated", meta.Name)
		}
		for uy := 0; uy < meta.Height; uy++ {
			py := meta.Height - 1 - uy
			rowOff := uy * meta.Width * 3
			for x := 0; x < meta.Width; x++ {
				p := rowOff + x*3
				img.SetNRGBA(x, py, color.NRGBA{R: pix[p], G: pix[p+1], B: pix[p+2], A: 255})
			}
		}
		return img, nil
	default:
		return nil, fmt.Errorf("unsupported Texture2D format %d for %q", meta.Format, meta.Name)
	}
}

// encodeNRGBAToTexture2D writes a top-down *image.NRGBA back into its exact
// .resS byte slice (preserving swizzle or linear layout and exact byte length).
func encodeNRGBAToTexture2D(meta unityTex2D, img *image.NRGBA, ress []byte) error {
	b := img.Bounds()
	if b.Dx() != meta.Width || b.Dy() != meta.Height {
		return fmt.Errorf("Texture2D %q expects %dx%d, got %dx%d", meta.Name, meta.Width, meta.Height, b.Dx(), b.Dy())
	}
	if meta.StreamOff < 0 || meta.StreamOff+meta.StreamSize > len(ress) {
		return fmt.Errorf("Texture2D %q stream slice out of bounds", meta.Name)
	}
	dst := ress[meta.StreamOff : meta.StreamOff+meta.StreamSize]

	if meta.Swizzled {
		const bpp = 4
		bh := 1 << meta.BlockHeightLog2
		gobsX := (meta.Width*bpp + 63) / 64
		for uy := 0; uy < meta.Height; uy++ {
			py := meta.Height - 1 - uy
			for x := 0; x < meta.Width; x++ {
				off := tegraGOBOffset(x, uy, bpp, gobsX, bh)
				if off+4 > len(dst) {
					continue
				}
				c := img.NRGBAAt(b.Min.X+x, b.Min.Y+py)
				dst[off] = c.R
				dst[off+1] = c.G
				dst[off+2] = c.B
				if meta.Format == 3 {
					dst[off+3] = 255
				} else {
					dst[off+3] = c.A
				}
			}
		}
		return nil
	}

	switch meta.Format {
	case 4:
		for uy := 0; uy < meta.Height; uy++ {
			py := meta.Height - 1 - uy
			rowOff := uy * meta.Width * 4
			for x := 0; x < meta.Width; x++ {
				c := img.NRGBAAt(b.Min.X+x, b.Min.Y+py)
				p := rowOff + x*4
				dst[p] = c.R
				dst[p+1] = c.G
				dst[p+2] = c.B
				dst[p+3] = c.A
			}
		}
		return nil
	case 3:
		for uy := 0; uy < meta.Height; uy++ {
			py := meta.Height - 1 - uy
			rowOff := uy * meta.Width * 3
			for x := 0; x < meta.Width; x++ {
				c := img.NRGBAAt(b.Min.X+x, b.Min.Y+py)
				p := rowOff + x*3
				dst[p] = c.R
				dst[p+1] = c.G
				dst[p+2] = c.B
			}
		}
		return nil
	default:
		return fmt.Errorf("unsupported Texture2D format %d for %q", meta.Format, meta.Name)
	}
}

// scaleNRGBABilinear resizes an NRGBA image smoothly using premultiplied-alpha
// bilinear filtering (used when scaling title_logo_hd.png 1218x652 to 920x492).
func scaleNRGBABilinear(src *image.NRGBA, dstW, dstH int) *image.NRGBA {
	sb := src.Bounds()
	sw, sh := sb.Dx(), sb.Dy()
	dst := image.NewNRGBA(image.Rect(0, 0, dstW, dstH))
	for y := 0; y < dstH; y++ {
		fy := (float64(y)+0.5)*float64(sh)/float64(dstH) - 0.5
		if fy < 0 {
			fy = 0
		}
		y0 := int(fy)
		y1 := y0 + 1
		if y1 >= sh {
			y1 = sh - 1
		}
		wy := fy - float64(y0)
		for x := 0; x < dstW; x++ {
			fx := (float64(x)+0.5)*float64(sw)/float64(dstW) - 0.5
			if fx < 0 {
				fx = 0
			}
			x0 := int(fx)
			x1 := x0 + 1
			if x1 >= sw {
				x1 = sw - 1
			}
			wx := fx - float64(x0)

			c00 := src.NRGBAAt(sb.Min.X+x0, sb.Min.Y+y0)
			c10 := src.NRGBAAt(sb.Min.X+x1, sb.Min.Y+y0)
			c01 := src.NRGBAAt(sb.Min.X+x0, sb.Min.Y+y1)
			c11 := src.NRGBAAt(sb.Min.X+x1, sb.Min.Y+y1)

			w00 := (1 - wx) * (1 - wy)
			w10 := wx * (1 - wy)
			w01 := (1 - wx) * wy
			w11 := wx * wy

			a := w00*float64(c00.A) + w10*float64(c10.A) + w01*float64(c01.A) + w11*float64(c11.A)
			if a < 0.5 {
				continue
			}
			pr := w00*float64(c00.R)*float64(c00.A) + w10*float64(c10.R)*float64(c10.A) + w01*float64(c01.R)*float64(c01.A) + w11*float64(c11.R)*float64(c11.A)
			pg := w00*float64(c00.G)*float64(c00.A) + w10*float64(c10.G)*float64(c10.A) + w01*float64(c01.G)*float64(c01.A) + w11*float64(c11.G)*float64(c11.A)
			pb := w00*float64(c00.B)*float64(c00.A) + w10*float64(c10.B)*float64(c10.A) + w01*float64(c01.B)*float64(c01.A) + w11*float64(c11.B)*float64(c11.A)

			clamp := func(v float64) uint8 {
				if v <= 0 {
					return 0
				}
				if v >= 255 {
					return 255
				}
				return uint8(v + 0.5)
			}
			dst.SetNRGBA(x, y, color.NRGBA{
				R: clamp(pr / a),
				G: clamp(pg / a),
				B: clamp(pb / a),
				A: clamp(a),
			})
		}
	}
	return dst
}

func toNRGBA(src image.Image) *image.NRGBA {
	if r, ok := src.(*image.NRGBA); ok {
		return r
	}
	b := src.Bounds()
	dst := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			dst.Set(x, y, color.NRGBAModel.Convert(src.At(b.Min.X+x, b.Min.Y+y)))
		}
	}
	return dst
}

func loadPNGAsNRGBA(path string) (*image.NRGBA, bool, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, false, nil
		}
		return nil, false, err
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, false, fmt.Errorf("%s: decode PNG: %w", path, err)
	}
	return toNRGBA(img), true, nil
}

func writeNRGBAAsPNG(path string, img *image.NRGBA) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return err
	}
	return os.WriteFile(path, buf.Bytes(), 0o644)
}

func findBundleNodes(b *UnityFSBundle) (cabIdx, ressIdx int, err error) {
	cabIdx, ressIdx = -1, -1
	for i, n := range b.Nodes {
		if strings.HasSuffix(n.Path, ".resS") {
			ressIdx = i
		} else if cabIdx < 0 {
			cabIdx = i
		}
	}
	if cabIdx < 0 || ressIdx < 0 {
		return -1, -1, errors.New("bundle missing CAB or .resS node")
	}
	return cabIdx, ressIdx, nil
}

// ExportSwitchGraphics exports all editable Switch UI PNGs (logos, title menu,
// Classic+HD HUD bars, date font, exam header) into outDir. When overwrite is
// false, existing files in outDir are preserved so edited art is never clobbered.
func ExportSwitchGraphics(romfsDir, outDir string, overwrite bool) (exported, skipped []string, err error) {
	type loadedBundle struct {
		bundle  *UnityFSBundle
		sf      *SerializedFile
		ressIdx int
	}
	cache := map[string]*loadedBundle{}
	getBundle := func(rel string) (*loadedBundle, error) {
		if lb, ok := cache[rel]; ok {
			return lb, nil
		}
		raw, err := os.ReadFile(filepath.Join(romfsDir, filepath.FromSlash(rel)))
		if err != nil {
			return nil, fmt.Errorf("reading %s: %w", rel, err)
		}
		b, err := ParseUnityFS(raw)
		if err != nil {
			return nil, err
		}
		cabIdx, ressIdx, err := findBundleNodes(b)
		if err != nil {
			return nil, err
		}
		sf, err := ParseSerializedFile(b.Nodes[cabIdx].Data)
		if err != nil {
			return nil, err
		}
		lb := &loadedBundle{bundle: b, sf: sf, ressIdx: ressIdx}
		cache[rel] = lb
		return lb, nil
	}

	for _, sp := range BuiltinSwitchGraphicSpecs() {
		dst := filepath.Join(outDir, sp.Filename)
		if !overwrite {
			if _, statErr := os.Stat(dst); statErr == nil {
				skipped = append(skipped, dst)
				continue
			}
		}
		lb, err := getBundle(sp.Primary.BundleRel)
		if err != nil {
			return nil, nil, err
		}
		found := false
		for _, o := range lb.sf.Objects {
			if o.ClassID != unityClassTexture2D {
				continue
			}
			meta, err := parseUnityTex2D(o.Data)
			if err != nil || !meta.matches(sp.Primary) {
				continue
			}
			img, err := decodeTexture2DToNRGBA(meta, lb.bundle.Nodes[lb.ressIdx].Data)
			if err != nil {
				return nil, nil, err
			}
			if err := writeNRGBAAsPNG(dst, img); err != nil {
				return nil, nil, err
			}
			exported = append(exported, dst)
			found = true
			break
		}
		if !found {
			return nil, nil, fmt.Errorf("texture %q (%dx%d) not found in %s", sp.Primary.TexName, sp.Primary.Width, sp.Primary.Height, sp.Primary.BundleRel)
		}
	}
	return exported, skipped, nil
}

// patchSwitchTitleGraphics applies all edited Switch PNGs from graphics/switch/
// and stamps the version.txt badge onto the bottom-right corner of f_title1.
func patchSwitchTitleGraphics(opts BuildOptions, writeLayered func(rel string, data []byte) error, rep *BuildReport) error {
	ver, hasVer, err := graphics.ReadProjectVersion(opts.RootDir)
	if err != nil {
		return fmt.Errorf("reading version.txt: %w", err)
	}
	verLabel := ""
	if hasVer {
		verLabel = graphics.FormatVersionBadge(ver)
	}

	type pendingEdit struct {
		target SwitchGraphicTarget
		img    *image.NRGBA
	}
	editsByBundle := map[string][]pendingEdit{}

	type loadedBundle struct {
		bundle  *UnityFSBundle
		sf      *SerializedFile
		ressIdx int
	}
	cache := map[string]*loadedBundle{}
	getBundle := func(rel string) (*loadedBundle, error) {
		if lb, ok := cache[rel]; ok {
			return lb, nil
		}
		raw, err := os.ReadFile(filepath.Join(opts.RomFSDir, filepath.FromSlash(rel)))
		if err != nil {
			return nil, err
		}
		b, err := ParseUnityFS(raw)
		if err != nil {
			return nil, err
		}
		cabIdx, ressIdx, err := findBundleNodes(b)
		if err != nil {
			return nil, err
		}
		sf, err := ParseSerializedFile(b.Nodes[cabIdx].Data)
		if err != nil {
			return nil, err
		}
		lb := &loadedBundle{bundle: b, sf: sf, ressIdx: ressIdx}
		cache[rel] = lb
		return lb, nil
	}

	// Load and diff each present PNG in graphics/switch/ against its primary stock texture.
	for _, sp := range BuiltinSwitchGraphicSpecs() {
		p := filepath.Join(opts.RootDir, "graphics", "switch", sp.Filename)
		img, exists, err := loadPNGAsNRGBA(p)
		if err != nil {
			return err
		}
		if !exists {
			continue
		}
		lb, err := getBundle(sp.Primary.BundleRel)
		if err != nil {
			return err
		}
		for _, o := range lb.sf.Objects {
			if o.ClassID != unityClassTexture2D {
				continue
			}
			meta, err := parseUnityTex2D(o.Data)
			if err != nil || !meta.matches(sp.Primary) {
				continue
			}
			orig, err := decodeTexture2DToNRGBA(meta, lb.bundle.Nodes[lb.ressIdx].Data)
			if err != nil {
				return err
			}
			if bytes.Equal(orig.Pix, img.Pix) {
				break
			}
			editsByBundle[sp.Primary.BundleRel] = append(editsByBundle[sp.Primary.BundleRel], pendingEdit{
				target: sp.Primary,
				img:    img,
			})
			for _, m := range sp.Mirrors {
				mImg := img
				if m.Scale {
					mImg = scaleNRGBABilinear(img, m.Width, m.Height)
				}
				editsByBundle[m.BundleRel] = append(editsByBundle[m.BundleRel], pendingEdit{
					target: m,
					img:    mImg,
				})
			}
			break
		}
	}

	// Ensure titleTopBundleRel is visited whenever version.txt is active.
	if verLabel != "" {
		if _, ok := editsByBundle[titleTopBundleRel]; !ok {
			editsByBundle[titleTopBundleRel] = nil
		}
	}

	// Apply queued edits per bundle deterministically.
	bundleOrder := make([]string, 0, len(editsByBundle))
	for rel := range editsByBundle {
		bundleOrder = append(bundleOrder, rel)
	}
	sort.Strings(bundleOrder)
	for _, rel := range bundleOrder {
		edits := editsByBundle[rel]
		lb, err := getBundle(rel)
		if err != nil {
			return fmt.Errorf("loading %s: %w", rel, err)
		}
		dirty := false
		for _, o := range lb.sf.Objects {
			if o.ClassID != unityClassTexture2D {
				continue
			}
			meta, err := parseUnityTex2D(o.Data)
			if err != nil {
				continue
			}
			if rel == titleTopBundleRel && meta.Name == "o_title.opd.004.TITLE_09" && verLabel != "" {
				banner := graphics.RenderVersionBannerNRGBA(meta.Width, meta.Height, verLabel)
				if err := encodeNRGBAToTexture2D(meta, banner, lb.bundle.Nodes[lb.ressIdx].Data); err != nil {
					return err
				}
				rep.VersionBadge = verLabel
				dirty = true
			}
			for _, ed := range edits {
				if meta.matches(ed.target) {
					if err := encodeNRGBAToTexture2D(meta, ed.img, lb.bundle.Nodes[lb.ressIdx].Data); err != nil {
						return err
					}
					rep.LogosPatched++
					dirty = true
				}
			}
		}
		if !dirty {
			continue
		}
		outBytes, err := lb.bundle.Marshal()
		if err != nil {
			return fmt.Errorf("marshaling %s: %w", rel, err)
		}
		if opts.VerifyRoundTrip {
			if err := verifyBundleRoundTrip(outBytes); err != nil {
				return fmt.Errorf("verifying %s: %w", rel, err)
			}
		}
		if err := writeLayered(rel, outBytes); err != nil {
			return err
		}
	}
	return nil
}
