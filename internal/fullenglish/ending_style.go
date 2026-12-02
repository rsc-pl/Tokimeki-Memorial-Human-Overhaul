package fullenglish

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// Read the public display settings. Without a file, use the native shadow.
// Versions 1 and 2 retain their original format and meaning.
func endingShadowOffsets(root string) ([][2]int, error) {
	path := filepath.Join(root, "config", "ending_subtitles.json")
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return [][2]int{{1, 1}}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("ending subtitle settings: %w", err)
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() || st.Size() > 4096 {
		return nil, fmt.Errorf("ending subtitle settings: expected a regular JSON file up to 4096 bytes")
	}
	fail := func() ([][2]int, error) {
		return nil, fmt.Errorf("ending subtitle settings: expected v1 diagonal offset 1 or 2, v2 one or two pairs in 0..3, or v3 one to four distinct x/y offsets in -3..3, excluding (0,0)")
	}
	values, err := endingStyleObject(json.NewDecoder(io.LimitReader(f, 4097)))
	if err != nil {
		return fail()
	}
	var version int
	if len(values) != 2 || json.Unmarshal(values["version"], &version) != nil {
		return fail()
	}
	switch version {
	case 1:
		var offset int
		if json.Unmarshal(values["heroine_shadow_offset_px"], &offset) != nil || (offset != 1 && offset != 2) {
			return fail()
		}
		return [][2]int{{offset, offset}}, nil
	case 2:
		// Slices and pointer elements reject truncated/oversized pairs and nulls.
		var raw [][]*int
		if json.Unmarshal(values["heroine_shadow_offsets"], &raw) != nil || len(raw) < 1 || len(raw) > 2 {
			return fail()
		}
		offsets := make([][2]int, 0, len(raw))
		for _, p := range raw {
			if len(p) != 2 || p[0] == nil || p[1] == nil {
				return fail()
			}
			q := [2]int{*p[0], *p[1]}
			if q[0] < 0 || q[0] > 3 || q[1] < 0 || q[1] > 3 || q == [2]int{} || (len(offsets) == 1 && q == offsets[0]) {
				return fail()
			}
			offsets = append(offsets, q)
		}
		return offsets, nil
	case 3:
		shadow, err := endingStyleObject(json.NewDecoder(bytes.NewReader(values["heroine_shadow"])))
		if err != nil || len(shadow) != 1 {
			return fail()
		}
		var raw []json.RawMessage
		if json.Unmarshal(shadow["offsets"], &raw) != nil || len(raw) < 1 || len(raw) > 4 {
			return fail()
		}
		offsets := make([][2]int, 0, len(raw))
		seen := map[[2]int]bool{}
		for _, entry := range raw {
			pair, err := endingStyleObject(json.NewDecoder(bytes.NewReader(entry)))
			var x, y *int
			if err != nil || len(pair) != 2 || json.Unmarshal(pair["x"], &x) != nil || json.Unmarshal(pair["y"], &y) != nil || x == nil || y == nil {
				return fail()
			}
			q := [2]int{*x, *y}
			if q[0] < -3 || q[0] > 3 || q[1] < -3 || q[1] > 3 || q == [2]int{} || seen[q] {
				return fail()
			}
			seen[q] = true
			offsets = append(offsets, q)
		}
		return offsets, nil
	default:
		return fail()
	}
}

// Decode an object without silently accepting duplicate keys or trailing data.
func endingStyleObject(d *json.Decoder) (map[string]json.RawMessage, error) {
	bad := errors.New("invalid settings object")
	first, err := d.Token()
	if err != nil || first != json.Delim('{') {
		return nil, bad
	}
	values := map[string]json.RawMessage{}
	for d.More() {
		key, err := d.Token()
		name, ok := key.(string)
		if err != nil || !ok {
			return nil, bad
		}
		if _, exists := values[name]; exists {
			return nil, bad
		}
		var value json.RawMessage
		if err = d.Decode(&value); err != nil {
			return nil, bad
		}
		values[name] = value
	}
	last, err := d.Token()
	if err != nil || last != json.Delim('}') {
		return nil, bad
	}
	if _, err = d.Token(); err != io.EOF {
		return nil, bad
	}
	return values, nil
}
