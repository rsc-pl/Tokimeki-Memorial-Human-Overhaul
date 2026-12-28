package switchpatch

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"unicode/utf8"
)

const il2cppMetadataMagic = 0xfab11baf

// MetadataLiteral holds one IL2CPP string literal entry from global-metadata.dat.
type MetadataLiteral struct {
	Index int
	Text  string
}

// ParseMetadataLiterals reads all valid UTF-8 string literals from an IL2CPP
// global-metadata.dat file (v29/v31).
func ParseMetadataLiterals(data []byte) ([]MetadataLiteral, error) {
	if len(data) < 24 {
		return nil, errors.New("global-metadata.dat too short")
	}
	magic := binary.LittleEndian.Uint32(data[0:4])
	if magic != il2cppMetadataMagic {
		return nil, fmt.Errorf("unexpected global-metadata.dat magic 0x%08x", magic)
	}
	slOff := int(binary.LittleEndian.Uint32(data[8:12]))
	slSize := int(binary.LittleEndian.Uint32(data[12:16]))
	sldOff := int(binary.LittleEndian.Uint32(data[16:20]))
	sldSize := int(binary.LittleEndian.Uint32(data[20:24]))
	if slOff+slSize > len(data) || sldOff+sldSize > len(data) {
		return nil, errors.New("global-metadata.dat string literal sections out of bounds")
	}
	count := slSize / 8
	out := make([]MetadataLiteral, 0, count)
	for i := 0; i < count; i++ {
		ln := int(binary.LittleEndian.Uint32(data[slOff+i*8 : slOff+i*8+4]))
		didx := int(binary.LittleEndian.Uint32(data[slOff+i*8+4 : slOff+i*8+8]))
		if didx+ln > sldSize {
			continue
		}
		raw := data[sldOff+didx : sldOff+didx+ln]
		if !utf8.Valid(raw) {
			continue
		}
		out = append(out, MetadataLiteral{Index: i, Text: string(raw)})
	}
	return out, nil
}

// PatchMetadataLiterals replaces selected IL2CPP string literals by relocating
// stringLiteralData to the end of global-metadata.dat (4-byte aligned) and
// appending the patched UTF-8 payloads. Every other metadata section remains at
// its original byte offset without any internal pointer shifting.
func PatchMetadataLiterals(data []byte, translate func(index int, s string) (string, bool)) ([]byte, int, error) {
	if len(data) < 24 {
		return nil, 0, errors.New("global-metadata.dat too short")
	}
	magic := binary.LittleEndian.Uint32(data[0:4])
	if magic != il2cppMetadataMagic {
		return nil, 0, fmt.Errorf("unexpected global-metadata.dat magic 0x%08x", magic)
	}
	slOff := int(binary.LittleEndian.Uint32(data[8:12]))
	slSize := int(binary.LittleEndian.Uint32(data[12:16]))
	sldOff := int(binary.LittleEndian.Uint32(data[16:20]))
	sldSize := int(binary.LittleEndian.Uint32(data[20:24]))
	if slOff+slSize > len(data) || sldOff+sldSize > len(data) {
		return nil, 0, errors.New("global-metadata.dat string literal sections out of bounds")
	}

	// Copy original file and prepare relocated stringLiteralData starting with
	// an exact copy of the original literal data so untouched entries stay valid.
	out := make([]byte, len(data))
	copy(out, data)
	for len(out)%4 != 0 {
		out = append(out, 0)
	}
	newDataOff := uint32(len(out))

	var newData bytes.Buffer
	newData.Grow(sldSize + 32768)
	newData.Write(data[sldOff : sldOff+sldSize])

	count := slSize / 8
	changed := 0
	for i := 0; i < count; i++ {
		ln := int(binary.LittleEndian.Uint32(data[slOff+i*8 : slOff+i*8+4]))
		didx := int(binary.LittleEndian.Uint32(data[slOff+i*8+4 : slOff+i*8+8]))
		if didx+ln > sldSize {
			continue
		}
		raw := data[sldOff+didx : sldOff+didx+ln]
		if !utf8.Valid(raw) {
			continue
		}
		orig := string(raw)
		repl, ok := translate(i, orig)
		if !ok || repl == orig {
			continue
		}
		replOff := uint32(newData.Len())
		newData.WriteString(repl)
		binary.LittleEndian.PutUint32(out[slOff+i*8:slOff+i*8+4], uint32(len(repl)))
		binary.LittleEndian.PutUint32(out[slOff+i*8+4:slOff+i*8+8], replOff)
		changed++
	}

	if changed == 0 {
		cp := make([]byte, len(data))
		copy(cp, data)
		return cp, 0, nil
	}

	out = append(out, newData.Bytes()...)
	binary.LittleEndian.PutUint32(out[16:20], newDataOff)
	binary.LittleEndian.PutUint32(out[20:24], uint32(newData.Len()))
	return out, changed, nil
}
