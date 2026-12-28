package switchpatch

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
)

const strlMagic = "STRL1.00"

// ParseSTRL decodes a STRL1.00 string table (such as UIStringTbl.strd).
func ParseSTRL(data []byte) ([]string, error) {
	if len(data) < 16 || string(data[:8]) != strlMagic {
		return nil, errors.New("invalid STRL1.00 header")
	}
	count := int(binary.LittleEndian.Uint32(data[8:12]))
	if 16+count*4 > len(data) {
		return nil, fmt.Errorf("STRL1.00 offset table truncated: count=%d", count)
	}
	out := make([]string, count)
	for i := 0; i < count; i++ {
		off := int(binary.LittleEndian.Uint32(data[16+i*4 : 20+i*4]))
		if off < 0 || off >= len(data) {
			return nil, fmt.Errorf("STRL1.00 entry %d offset %d out of bounds", i, off)
		}
		end := bytes.IndexByte(data[off:], 0)
		if end < 0 {
			end = len(data) - off
		}
		out[i] = string(data[off : off+end])
	}
	return out, nil
}

// MarshalSTRL encodes a slice of UTF-8 strings into a valid STRL1.00 table.
func MarshalSTRL(entries []string) []byte {
	headerLen := 16 + len(entries)*4
	var body bytes.Buffer
	offsets := make([]uint32, len(entries))
	for i, s := range entries {
		offsets[i] = uint32(headerLen + body.Len())
		body.WriteString(s)
		body.WriteByte(0)
	}
	out := make([]byte, headerLen+body.Len())
	copy(out[:8], strlMagic)
	binary.LittleEndian.PutUint32(out[8:12], uint32(len(entries)))
	binary.LittleEndian.PutUint32(out[12:16], 0)
	for i, off := range offsets {
		binary.LittleEndian.PutUint32(out[16+i*4:20+i*4], off)
	}
	copy(out[headerLen:], body.Bytes())
	return out
}
