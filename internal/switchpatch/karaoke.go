package switchpatch

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
)

const (
	karaokeBundleRel = "Data/StreamingAssets/ab/sw/ui/karaoke/4a9ffa613548c02785cdaad16932a9ea7c9d18bac652773b195e725ee75ff090.assetbundle"
	legalBundleRel   = "Data/StreamingAssets/ab/sw/legal/49bcc80a84387cad5b328d188fe63640aaf41482f90ad0ee7a1c4d3439075134.assetbundle"
	karaokeJSONRel   = "translation/switch/karaoke.json"
	legalJSONRel     = "translation/switch/legal.json"
)

// KaraokeSpec defines the editable Switch karaoke lyrics for ui/karaoke/*.any.
type KaraokeSpec struct {
	SchemaVersion int               `json:"schema_version"`
	Description   string            `json:"description,omitempty"`
	Songs         []KaraokeSongSpec `json:"songs"`
}

// KaraokeSongSpec maps one karaoke_*.any TextAsset to its timed 3-part lines.
type KaraokeSongSpec struct {
	Asset   string            `json:"asset"`
	TitleJP string            `json:"title_jp,omitempty"`
	TitleEN string            `json:"title_en,omitempty"`
	Lines   []KaraokeLineSpec `json:"lines"`
}

// KaraokeLineSpec stores one 3-segment karaoke row synced to color-change frames.
type KaraokeLineSpec struct {
	Index    int      `json:"index"`
	Original []string `json:"original"`
	Text     []string `json:"text"`
}

// LegalSpec defines the editable Switch legal notices text (legal0000).
type LegalSpec struct {
	SchemaVersion int    `json:"schema_version"`
	Description   string `json:"description,omitempty"`
	Asset         string `json:"asset"`
	Original      string `json:"original"`
	Text          string `json:"text"`
}

// KaraokeValidationSummary reports validation totals and errors for karaoke.json.
type KaraokeValidationSummary struct {
	SongsTotal      int
	LinesTotal      int
	LinesTranslated int
	Errors          []string
}

// LegalValidationSummary reports validation state for legal.json.
type LegalValidationSummary struct {
	Present    bool
	Translated bool
	Errors     []string
}

// LoadSwitchKaraokeSpec loads translation/switch/karaoke.json if present.
func LoadSwitchKaraokeSpec(rootDir string) (*KaraokeSpec, bool, error) {
	p := filepath.Join(rootDir, filepath.FromSlash(karaokeJSONRel))
	raw, err := os.ReadFile(p)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, false, nil
		}
		return nil, false, err
	}
	var spec KaraokeSpec
	if err := json.Unmarshal(raw, &spec); err != nil {
		return nil, true, fmt.Errorf("parsing %s: %w", karaokeJSONRel, err)
	}
	return &spec, true, nil
}

// LoadSwitchLegalSpec loads translation/switch/legal.json if present.
func LoadSwitchLegalSpec(rootDir string) (*LegalSpec, bool, error) {
	p := filepath.Join(rootDir, filepath.FromSlash(legalJSONRel))
	raw, err := os.ReadFile(p)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, false, nil
		}
		return nil, false, err
	}
	var spec LegalSpec
	if err := json.Unmarshal(raw, &spec); err != nil {
		return nil, true, fmt.Errorf("parsing %s: %w", legalJSONRel, err)
	}
	return &spec, true, nil
}

// stripJSONLineComments removes //-style line comments outside double-quoted strings.
func stripJSONLineComments(src []byte) []byte {
	src = bytes.TrimPrefix(src, []byte{0xEF, 0xBB, 0xBF})
	var out bytes.Buffer
	out.Grow(len(src))
	inStr := false
	esc := false
	for i := 0; i < len(src); i++ {
		c := src[i]
		if inStr {
			out.WriteByte(c)
			if esc {
				esc = false
			} else if c == '\\' {
				esc = true
			} else if c == '"' {
				inStr = false
			}
			continue
		}
		if c == '"' {
			inStr = true
			out.WriteByte(c)
			continue
		}
		if c == '/' && i+1 < len(src) && src[i+1] == '/' {
			for i < len(src) && src[i] != '\n' {
				i++
			}
			if i < len(src) {
				out.WriteByte('\n')
			}
			continue
		}
		out.WriteByte(c)
	}
	return out.Bytes()
}

// findKaraokeLyricsArraySpan locates the exact '['..']' byte slice of
// "karaokeLyricsDataArray" inside a raw karaoke_*.any payload.
func findKaraokeLyricsArraySpan(raw []byte) (int, int, error) {
	key := []byte(`"karaokeLyricsDataArray"`)
	idx := bytes.Index(raw, key)
	if idx < 0 {
		return 0, 0, errors.New("karaokeLyricsDataArray key not found")
	}
	start := bytes.IndexByte(raw[idx+len(key):], '[')
	if start < 0 {
		return 0, 0, errors.New("karaokeLyricsDataArray opening bracket not found")
	}
	start += idx + len(key)
	depth := 0
	inStr := false
	esc := false
	for i := start; i < len(raw); i++ {
		c := raw[i]
		if inStr {
			if esc {
				esc = false
			} else if c == '\\' {
				esc = true
			} else if c == '"' {
				inStr = false
			}
			continue
		}
		switch c {
		case '"':
			inStr = true
		case '[':
			depth++
		case ']':
			depth--
			if depth == 0 {
				return start, i + 1, nil
			}
		}
	}
	return 0, 0, errors.New("karaokeLyricsDataArray closing bracket not found")
}

func parseKaraokeLyricsArray(raw []byte) ([][]string, error) {
	start, end, err := findKaraokeLyricsArraySpan(raw)
	if err != nil {
		return nil, err
	}
	clean := stripJSONLineComments(raw[start:end])
	// Remove trailing commas before ']' if present in Konami .any files.
	clean = stripTrailingCommas(clean)
	var rows [][]string
	if err := json.Unmarshal(clean, &rows); err != nil {
		return nil, fmt.Errorf("parsing karaokeLyricsDataArray: %w", err)
	}
	return rows, nil
}

func stripTrailingCommas(src []byte) []byte {
	var out bytes.Buffer
	out.Grow(len(src))
	inStr := false
	esc := false
	for i := 0; i < len(src); i++ {
		c := src[i]
		if inStr {
			out.WriteByte(c)
			if esc {
				esc = false
			} else if c == '\\' {
				esc = true
			} else if c == '"' {
				inStr = false
			}
			continue
		}
		if c == '"' {
			inStr = true
			out.WriteByte(c)
			continue
		}
		if c == ',' {
			j := i + 1
			for j < len(src) && (src[j] == ' ' || src[j] == '\t' || src[j] == '\r' || src[j] == '\n') {
				j++
			}
			if j < len(src) && (src[j] == ']' || src[j] == '}') {
				continue
			}
		}
		out.WriteByte(c)
	}
	return out.Bytes()
}

func formatKaraokeLyricsArray(rows [][]string, crlf bool) ([]byte, error) {
	nl := "\n"
	if crlf {
		nl = "\r\n"
	}
	var out bytes.Buffer
	out.WriteString("[" + nl)
	for i, row := range rows {
		out.WriteString("\t\t\t[ ")
		for j, seg := range row {
			enc, err := json.Marshal(seg)
			if err != nil {
				return nil, err
			}
			if j > 0 {
				out.WriteString(", ")
			}
			out.Write(enc)
		}
		out.WriteString(" ]")
		if i+1 < len(rows) {
			out.WriteByte(',')
		}
		out.WriteString(nl)
	}
	out.WriteString("\t\t]")
	return out.Bytes(), nil
}

// ValidateSwitchKaraoke validates translation/switch/karaoke.json.
func ValidateSwitchKaraoke(rootDir string) (KaraokeValidationSummary, error) {
	var sum KaraokeValidationSummary
	spec, ok, err := LoadSwitchKaraokeSpec(rootDir)
	if err != nil {
		sum.Errors = append(sum.Errors, err.Error())
		return sum, err
	}
	if !ok {
		return sum, nil
	}
	seenAssets := map[string]bool{}
	for _, song := range spec.Songs {
		sum.SongsTotal++
		if song.Asset == "" {
			sum.Errors = append(sum.Errors, "karaoke song missing asset name")
			continue
		}
		if seenAssets[song.Asset] {
			sum.Errors = append(sum.Errors, fmt.Sprintf("duplicate karaoke asset %q", song.Asset))
		}
		seenAssets[song.Asset] = true
		for i, ln := range song.Lines {
			sum.LinesTotal++
			if ln.Index != i {
				sum.Errors = append(sum.Errors, fmt.Sprintf("%s line %d: unexpected index %d", song.Asset, i, ln.Index))
			}
			if len(ln.Original) == 0 {
				sum.Errors = append(sum.Errors, fmt.Sprintf("%s[%d]: empty original row", song.Asset, i))
			}
			if len(ln.Text) == 0 {
				continue
			}
			sum.LinesTranslated++
			if len(ln.Text) != len(ln.Original) {
				sum.Errors = append(sum.Errors, fmt.Sprintf("%s[%d]: text has %d segments, original has %d", song.Asset, i, len(ln.Text), len(ln.Original)))
			}
			for j, seg := range ln.Text {
				for _, r := range seg {
					if r == 0 || (unicode.IsControl(r) && r != '\t') {
						sum.Errors = append(sum.Errors, fmt.Sprintf("%s[%d][%d]: invalid control character U+%04X", song.Asset, i, j, r))
						break
					}
				}
			}
		}
	}
	if len(sum.Errors) > 0 {
		return sum, fmt.Errorf("validation of %s failed with %d error(s)", karaokeJSONRel, len(sum.Errors))
	}
	return sum, nil
}

// ValidateSwitchLegal validates translation/switch/legal.json.
func ValidateSwitchLegal(rootDir string) (LegalValidationSummary, error) {
	var sum LegalValidationSummary
	spec, ok, err := LoadSwitchLegalSpec(rootDir)
	if err != nil {
		sum.Errors = append(sum.Errors, err.Error())
		return sum, err
	}
	if !ok {
		return sum, nil
	}
	sum.Present = true
	if spec.Asset == "" {
		sum.Errors = append(sum.Errors, "legal.json missing asset name")
	}
	if strings.TrimSpace(spec.Text) != "" {
		sum.Translated = true
		for _, r := range spec.Text {
			if r == 0 || (unicode.IsControl(r) && r != '\n' && r != '\r' && r != '\t') {
				sum.Errors = append(sum.Errors, fmt.Sprintf("legal.json: invalid control character U+%04X", r))
				break
			}
		}
	}
	if len(sum.Errors) > 0 {
		return sum, fmt.Errorf("validation of %s failed with %d error(s)", legalJSONRel, len(sum.Errors))
	}
	return sum, nil
}

// patchSwitchKaraoke injects translated lyrics from translation/switch/karaoke.json
// into ui/karaoke/4a9ffa61...assetbundle.
func patchSwitchKaraoke(opts BuildOptions, writeLayered func(rel string, data []byte) error, rep *BuildReport) error {
	spec, ok, err := LoadSwitchKaraokeSpec(opts.RootDir)
	if err != nil {
		return err
	}
	if !ok || len(spec.Songs) == 0 {
		return nil
	}
	bundlePath := filepath.Join(opts.RomFSDir, filepath.FromSlash(karaokeBundleRel))
	raw, err := os.ReadFile(bundlePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("reading karaoke bundle: %w", err)
	}
	b, err := ParseUnityFS(raw)
	if err != nil {
		return fmt.Errorf("parsing ui/karaoke bundle: %w", err)
	}
	byAsset := make(map[string]KaraokeSongSpec, len(spec.Songs))
	for _, s := range spec.Songs {
		byAsset[s.Asset] = s
	}

	dirty := false
	patchedSongs := 0
	for ni := range b.Nodes {
		if strings.HasSuffix(b.Nodes[ni].Path, ".resS") {
			continue
		}
		sf, err := ParseSerializedFile(b.Nodes[ni].Data)
		if err != nil {
			return fmt.Errorf("parsing ui/karaoke CAB: %w", err)
		}
		cabDirty := false
		for oi := range sf.Objects {
			obj := &sf.Objects[oi]
			if obj.ClassID != unityClassTextAsset {
				continue
			}
			name, payload, err := DecodeTextAsset(obj.Data)
			if err != nil {
				continue
			}
			song, want := byAsset[name]
			if !want {
				continue
			}
			origRows, err := parseKaraokeLyricsArray(payload)
			if err != nil {
				return fmt.Errorf("parsing %s: %w", name, err)
			}
			if len(origRows) != len(song.Lines) {
				return fmt.Errorf("karaoke %s: spec has %d lines, bundle has %d", name, len(song.Lines), len(origRows))
			}
			newRows := make([][]string, len(origRows))
			anyChanged := false
			for i, ln := range song.Lines {
				if len(ln.Text) == len(origRows[i]) {
					newRows[i] = ln.Text
					anyChanged = true
				} else {
					newRows[i] = origRows[i]
				}
			}
			if !anyChanged {
				continue
			}
			start, end, err := findKaraokeLyricsArraySpan(payload)
			if err != nil {
				return fmt.Errorf("locating lyrics span in %s: %w", name, err)
			}
			formatted, err := formatKaraokeLyricsArray(newRows, bytes.Contains(payload, []byte("\r\n")))
			if err != nil {
				return err
			}
			var next bytes.Buffer
			next.Grow(len(payload) - (end - start) + len(formatted))
			next.Write(payload[:start])
			next.Write(formatted)
			next.Write(payload[end:])
			// Verify patched .any still parses cleanly.
			if _, err := parseKaraokeLyricsArray(next.Bytes()); err != nil {
				return fmt.Errorf("verifying patched %s: %w", name, err)
			}
			obj.Data = EncodeTextAsset(name, next.Bytes())
			cabDirty = true
			patchedSongs++
		}
		if cabDirty {
			b.Nodes[ni].Data = sf.Marshal()
			dirty = true
		}
	}
	if !dirty {
		return nil
	}
	outBytes, err := b.Marshal()
	if err != nil {
		return fmt.Errorf("marshaling ui/karaoke bundle: %w", err)
	}
	if opts.VerifyRoundTrip {
		if err := verifyBundleRoundTrip(outBytes); err != nil {
			return fmt.Errorf("verifying ui/karaoke bundle: %w", err)
		}
	}
	if err := writeLayered(karaokeBundleRel, outBytes); err != nil {
		return err
	}
	rep.KaraokeSongsPatched = patchedSongs
	return nil
}

// patchSwitchLegal injects translation/switch/legal.json into legal/49bcc80a...assetbundle.
func patchSwitchLegal(opts BuildOptions, writeLayered func(rel string, data []byte) error, rep *BuildReport) error {
	spec, ok, err := LoadSwitchLegalSpec(opts.RootDir)
	if err != nil {
		return err
	}
	if !ok || strings.TrimSpace(spec.Text) == "" {
		return nil
	}
	bundlePath := filepath.Join(opts.RomFSDir, filepath.FromSlash(legalBundleRel))
	raw, err := os.ReadFile(bundlePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("reading legal bundle: %w", err)
	}
	b, err := ParseUnityFS(raw)
	if err != nil {
		return fmt.Errorf("parsing legal bundle: %w", err)
	}
	dirty := false
	for ni := range b.Nodes {
		if strings.HasSuffix(b.Nodes[ni].Path, ".resS") {
			continue
		}
		sf, err := ParseSerializedFile(b.Nodes[ni].Data)
		if err != nil {
			return fmt.Errorf("parsing legal CAB: %w", err)
		}
		cabDirty := false
		for oi := range sf.Objects {
			obj := &sf.Objects[oi]
			if obj.ClassID != unityClassTextAsset {
				continue
			}
			name, payload, err := DecodeTextAsset(obj.Data)
			if err != nil || name != spec.Asset {
				continue
			}
			text := strings.ReplaceAll(spec.Text, "\r\n", "\n")
			if bytes.Contains(payload, []byte("\r\n")) {
				text = strings.ReplaceAll(text, "\n", "\r\n")
			}
			obj.Data = EncodeTextAsset(name, []byte(text))
			cabDirty = true
			rep.LegalPatched = true
		}
		if cabDirty {
			b.Nodes[ni].Data = sf.Marshal()
			dirty = true
		}
	}
	if !dirty {
		return nil
	}
	outBytes, err := b.Marshal()
	if err != nil {
		return fmt.Errorf("marshaling legal bundle: %w", err)
	}
	if opts.VerifyRoundTrip {
		if err := verifyBundleRoundTrip(outBytes); err != nil {
			return fmt.Errorf("verifying legal bundle: %w", err)
		}
	}
	return writeLayered(legalBundleRel, outBytes)
}

// ExportSwitchKaraokeAndLegal extracts original karaoke_*.any lyrics and legal0000
// from RomFS into editable JSON templates under translation/switch/ when not already present.
func ExportSwitchKaraokeAndLegal(romfsDir, rootDir string, overwrite bool) ([]string, error) {
	var written []string

	karOut := filepath.Join(rootDir, filepath.FromSlash(karaokeJSONRel))
	if overwrite || func() bool { _, e := os.Stat(karOut); return errors.Is(e, os.ErrNotExist) }() {
		raw, err := os.ReadFile(filepath.Join(romfsDir, filepath.FromSlash(karaokeBundleRel)))
		if err != nil {
			return nil, fmt.Errorf("reading karaoke bundle: %w", err)
		}
		b, err := ParseUnityFS(raw)
		if err != nil {
			return nil, err
		}
		titles := map[string][2]string{
			"karaoke_s_open_k_data.any": {"ときめき", "Tokimeki"},
			"karaoke_s_end_k_data.any":  {"二人の時", "Futari no Toki (Time Together)"},
			"karaoke_s_meme_k_data.any": {"女々しい野郎どもの詩", "Ballad of the Fainthearted Guys"},
			"karaoke_s_koi_k_data.any":  {"恋はほどほどに", "Love in Moderation"},
		}
		spec := KaraokeSpec{
			SchemaVersion: 1,
			Description:   "Editable Switch karaoke lyrics (ui/karaoke/*.any). Each line has 3 timed segments synced to karaokeLyricsColorChangeFrameDataArray.",
		}
		for _, n := range b.Nodes {
			if strings.HasSuffix(n.Path, ".resS") {
				continue
			}
			sf, err := ParseSerializedFile(n.Data)
			if err != nil {
				continue
			}
			for _, o := range sf.Objects {
				if o.ClassID != unityClassTextAsset {
					continue
				}
				name, payload, err := DecodeTextAsset(o.Data)
				if err != nil || !strings.HasPrefix(name, "karaoke_") {
					continue
				}
				rows, err := parseKaraokeLyricsArray(payload)
				if err != nil {
					return nil, fmt.Errorf("parsing %s: %w", name, err)
				}
				song := KaraokeSongSpec{
					Asset:   name,
					TitleJP: titles[name][0],
					TitleEN: titles[name][1],
					Lines:   make([]KaraokeLineSpec, len(rows)),
				}
				for i, r := range rows {
					song.Lines[i] = KaraokeLineSpec{Index: i, Original: r, Text: []string{}}
				}
				spec.Songs = append(spec.Songs, song)
			}
		}
		sort.Slice(spec.Songs, func(i, j int) bool { return spec.Songs[i].Asset < spec.Songs[j].Asset })
		enc, err := json.MarshalIndent(spec, "", "  ")
		if err != nil {
			return nil, err
		}
		if err := os.WriteFile(karOut, append(enc, '\n'), 0o644); err != nil {
			return nil, err
		}
		written = append(written, karOut)
	}

	legOut := filepath.Join(rootDir, filepath.FromSlash(legalJSONRel))
	if overwrite || func() bool { _, e := os.Stat(legOut); return errors.Is(e, os.ErrNotExist) }() {
		raw, err := os.ReadFile(filepath.Join(romfsDir, filepath.FromSlash(legalBundleRel)))
		if err != nil {
			return nil, fmt.Errorf("reading legal bundle: %w", err)
		}
		b, err := ParseUnityFS(raw)
		if err != nil {
			return nil, err
		}
		for _, n := range b.Nodes {
			if strings.HasSuffix(n.Path, ".resS") {
				continue
			}
			sf, err := ParseSerializedFile(n.Data)
			if err != nil {
				continue
			}
			for _, o := range sf.Objects {
				if o.ClassID != unityClassTextAsset {
					continue
				}
				name, payload, err := DecodeTextAsset(o.Data)
				if err != nil || name != "legal0000" {
					continue
				}
				spec := LegalSpec{
					SchemaVersion: 1,
					Description:   "Editable Switch Legal Notices screen (legal/legal0000). Includes unofficial English retranslation header and project link.",
					Asset:         name,
					Original:      strings.ReplaceAll(string(payload), "\r\n", "\n"),
					Text:          "",
				}
				enc, err := json.MarshalIndent(spec, "", "  ")
				if err != nil {
					return nil, err
				}
				if err := os.WriteFile(legOut, append(enc, '\n'), 0o644); err != nil {
					return nil, err
				}
				written = append(written, legOut)
			}
		}
	}
	return written, nil
}
