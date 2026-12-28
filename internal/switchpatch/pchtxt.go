package switchpatch

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// PCHTXTHunk represents one byte-replacement patch entry parsed from a .pchtxt file.
type PCHTXTHunk struct {
	Offset uint32
	Data   []byte
}

// PCHTXTPatch holds a parsed Nintendo Switch .pchtxt ExeFS patch definition.
type PCHTXTPatch struct {
	SourceFile  string
	NSOBID      string
	OffsetShift uint32
	Hunks       []PCHTXTHunk
	RawText     []byte
}

// ParsePCHTXT parses a Nintendo Switch IPSwitch .pchtxt file and extracts its
// target NSO build ID and all enabled patch hunks.
func ParsePCHTXT(data []byte, sourceName string) (*PCHTXTPatch, error) {
	p := &PCHTXTPatch{
		SourceFile: sourceName,
		RawText:    append([]byte(nil), data...),
	}
	sc := bufio.NewScanner(bytes.NewReader(data))
	enabled := false
	lineNum := 0
	for sc.Scan() {
		lineNum++
		line := strings.TrimSpace(sc.Text())
		if idx := strings.Index(line, "//"); idx >= 0 {
			line = strings.TrimSpace(line[:idx])
		}
		if line == "" {
			// Match IPSwitch / Yuzu / Eden spec: a blank line closes an active @enabled block.
			enabled = false
			continue
		}
		if strings.HasPrefix(line, "@nsobid-") {
			bid := strings.ToUpper(strings.TrimSpace(strings.TrimPrefix(line, "@nsobid-")))
			if len(bid) < 32 {
				return nil, fmt.Errorf("%s:%d: invalid @nsobid %q", sourceName, lineNum, bid)
			}
			p.NSOBID = bid
			continue
		}
		if strings.HasPrefix(line, "@flag") {
			fields := strings.Fields(line)
			if len(fields) >= 3 && fields[1] == "offset_shift" {
				v, err := strconv.ParseUint(strings.TrimPrefix(fields[2], "0x"), 16, 32)
				if err != nil {
					return nil, fmt.Errorf("%s:%d: invalid offset_shift %q: %w", sourceName, lineNum, fields[2], err)
				}
				p.OffsetShift = uint32(v)
			}
			continue
		}
		switch line {
		case "@enabled":
			enabled = true
			continue
		case "@disabled":
			enabled = false
			continue
		case "@stop":
			return p, nil
		}
		if strings.HasPrefix(line, "@") || !enabled {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			return nil, fmt.Errorf("%s:%d: malformed patch line %q", sourceName, lineNum, line)
		}
		off, err := strconv.ParseUint(strings.TrimPrefix(fields[0], "0x"), 16, 32)
		if err != nil {
			return nil, fmt.Errorf("%s:%d: invalid hex offset %q: %w", sourceName, lineNum, fields[0], err)
		}
		rawHex := strings.Join(fields[1:], "")
		payload, err := hex.DecodeString(rawHex)
		if err != nil || len(payload) == 0 {
			return nil, fmt.Errorf("%s:%d: invalid hex payload %q", sourceName, lineNum, rawHex)
		}
		p.Hunks = append(p.Hunks, PCHTXTHunk{
			Offset: uint32(off) + p.OffsetShift,
			Data:   payload,
		})
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	if p.NSOBID == "" {
		return nil, fmt.Errorf("%s: missing @nsobid directive", sourceName)
	}
	return p, nil
}

// MarshalIPS32 compiles the enabled hunks of a PCHTXTPatch into Nintendo Switch
// Atmosphere IPS32 binary format ("IPS32" + hunks + "EEOF").
func (p *PCHTXTPatch) MarshalIPS32() ([]byte, error) {
	if len(p.Hunks) == 0 {
		return nil, errors.New("pchtxt has no enabled patch hunks")
	}
	var buf bytes.Buffer
	buf.WriteString("IPS32")
	for _, h := range p.Hunks {
		if len(h.Data) > 0xFFFF {
			return nil, fmt.Errorf("hunk at 0x%x exceeds IPS32 64KB chunk size", h.Offset)
		}
		var hdr [6]byte
		binary.BigEndian.PutUint32(hdr[0:4], h.Offset)
		binary.BigEndian.PutUint16(hdr[4:6], uint16(len(h.Data)))
		buf.Write(hdr[:])
		buf.Write(h.Data)
	}
	buf.WriteString("EEOF")
	return buf.Bytes(), nil
}

// LoadSwitchPCHTXTPatches loads all *.pchtxt files from patches/switch/.
func LoadSwitchPCHTXTPatches(rootDir string) ([]*PCHTXTPatch, error) {
	dir := filepath.Join(rootDir, "patches", "switch")
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(strings.ToLower(e.Name()), ".pchtxt") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	var out []*PCHTXTPatch
	for _, name := range names {
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return nil, err
		}
		p, err := ParsePCHTXT(raw, name)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}
