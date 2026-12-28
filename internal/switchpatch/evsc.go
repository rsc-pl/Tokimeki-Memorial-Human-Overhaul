package switchpatch

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
)

const (
	evscMagic     = "EVSC4.00"
	evscOpCallCmd = 0xff00
	evscOpPushStr = 0xff03
)

// EVSCStringRef describes one bytecode string-push instruction inside an
// EVSC4.00 script, together with its enclosing command context.
type EVSCStringRef struct {
	InstIndex int
	CmdID     uint16
	CmdArgc   uint16
	ArgIndex  int
	Role      string
	Offset    uint32
	Text      string
}

// ClassifyEVSCRole maps an EVSC4.00 (cmdID, argIndex) pair to its semantic
// text role.
func ClassifyEVSCRole(cmdID uint16, argIndex int) string {
	switch cmdID {
	case 0x005a, 0x005f, 0x0062, 0x007e, 0x007f:
		if argIndex == 0 {
			return "speaker"
		}
		return "dialogue"
	case 0x005b:
		return "narration"
	case 0x005d:
		if argIndex >= 1 {
			return "choice"
		}
		return "other"
	case 0x0063:
		return "dialogue"
	case 0x0075:
		return "location"
	case 0x0080, 0x00df, 0x00e0:
		return "ending"
	default:
		return "other"
	}
}

// ParseEVSCRefs extracts all op=0xff03 string references from an EVSC4.00
// script binary along with their bytecode command context.
func ParseEVSCRefs(ev []byte) ([]EVSCStringRef, error) {
	if len(ev) < 44 || string(ev[:8]) != evscMagic {
		return nil, errors.New("invalid EVSC4.00 header")
	}
	codeOff := int(binary.LittleEndian.Uint32(ev[8:12]))
	codeCnt := int(binary.LittleEndian.Uint32(ev[12:16]))
	strOff := int(binary.LittleEndian.Uint32(ev[16:20]))
	strSize := int(binary.LittleEndian.Uint32(ev[20:24]))
	if codeOff+codeCnt*8 > len(ev) || strOff+strSize > len(ev) {
		return nil, errors.New("EVSC4.00 sections out of bounds")
	}
	pool := ev[strOff : strOff+strSize]

	var refs []EVSCStringRef
	var curCmd uint16
	var curArgc uint16
	hasCmd := false
	argIdx := 0

	for i := 0; i < codeCnt; i++ {
		off := codeOff + i*8
		op := binary.LittleEndian.Uint16(ev[off : off+2])
		arg := binary.LittleEndian.Uint32(ev[off+4 : off+8])
		if op == evscOpCallCmd {
			curCmd = uint16(arg & 0xffff)
			curArgc = uint16(arg >> 16)
			hasCmd = true
			argIdx = 0
			continue
		}
		if op == evscOpPushStr && int(arg) < len(pool) {
			end := bytes.IndexByte(pool[arg:], 0)
			if end < 0 {
				end = len(pool) - int(arg)
			}
			role := "other"
			if hasCmd {
				role = ClassifyEVSCRole(curCmd, argIdx)
			}
			refs = append(refs, EVSCStringRef{
				InstIndex: i,
				CmdID:     curCmd,
				CmdArgc:   curArgc,
				ArgIndex:  argIdx,
				Role:      role,
				Offset:    arg,
				Text:      string(pool[arg : int(arg)+end]),
			})
		}
		argIdx++
	}
	return refs, nil
}

// PatchEVSC rewrites an EVSC4.00 script by applying translate(ref) to each
// op=0xff03 string reference, rebuilding the 4-byte-aligned UTF-8 string pool
// and updating header section sizes. Only op=0xff03 arguments are ever updated;
// numeric opcodes and trailing sections remain untouched.
func PatchEVSC(ev []byte, translate func(ref EVSCStringRef) (string, bool)) ([]byte, int, error) {
	if len(ev) < 44 || string(ev[:8]) != evscMagic {
		return nil, 0, errors.New("invalid EVSC4.00 header")
	}
	codeOff := int(binary.LittleEndian.Uint32(ev[8:12]))
	codeCnt := int(binary.LittleEndian.Uint32(ev[12:16]))
	strOff := int(binary.LittleEndian.Uint32(ev[16:20]))
	strSize := int(binary.LittleEndian.Uint32(ev[20:24]))
	tailOff1 := int(binary.LittleEndian.Uint32(ev[24:28]))
	tailSize1 := int(binary.LittleEndian.Uint32(ev[28:32]))
	tailOff2 := int(binary.LittleEndian.Uint32(ev[32:36]))
	tailSize2 := int(binary.LittleEndian.Uint32(ev[36:40]))

	if codeOff+codeCnt*8 > len(ev) || strOff+strSize > len(ev) {
		return nil, 0, errors.New("EVSC4.00 sections out of bounds")
	}
	if tailOff1 < strOff+strSize || tailOff2 < strOff+strSize {
		return nil, 0, fmt.Errorf("unexpected EVSC4.00 trailing section layout: strEnd=%d tail1=%d tail2=%d", strOff+strSize, tailOff1, tailOff2)
	}

	refs, err := ParseEVSCRefs(ev)
	if err != nil {
		return nil, 0, err
	}

	// Determine per-instruction string replacement (keep original text if unchanged).
	newTexts := make([]string, len(refs))
	changed := 0
	for i, r := range refs {
		if repl, ok := translate(r); ok && repl != r.Text {
			newTexts[i] = repl
			changed++
		} else {
			newTexts[i] = r.Text
		}
	}
	if changed == 0 {
		out := make([]byte, len(ev))
		copy(out, ev)
		return out, 0, nil
	}

	// Rebuild the 4-byte-aligned UTF-8 string pool while deduplicating identical strings.
	// Preserve any unreferenced strings from the original pool only if needed;
	// every string in EVSC4.00 is referenced via op=0xff03, so building from refs
	// plus deduplication keeps the pool compact and strictly aligned.
	var pool bytes.Buffer
	strOffsets := make(map[string]uint32, len(refs))
	newInstOffs := make([]uint32, len(refs))
	for i, s := range newTexts {
		off, ok := strOffsets[s]
		if !ok {
			for pool.Len()%4 != 0 {
				pool.WriteByte(0)
			}
			off = uint32(pool.Len())
			strOffsets[s] = off
			pool.WriteString(s)
			pool.WriteByte(0)
			for pool.Len()%4 != 0 {
				pool.WriteByte(0)
			}
		}
		newInstOffs[i] = off
	}

	oldPoolEnd := strOff + strSize
	trailing := ev[oldPoolEnd:]
	newPoolBytes := pool.Bytes()
	delta := len(newPoolBytes) - strSize

	out := make([]byte, 0, len(ev)+delta)
	out = append(out, ev[:strOff]...)
	out = append(out, newPoolBytes...)
	out = append(out, trailing...)

	// Update op=0xff03 string offsets in bytecode.
	for i, r := range refs {
		instOff := codeOff + r.InstIndex*8
		binary.LittleEndian.PutUint32(out[instOff+4:instOff+8], newInstOffs[i])
	}

	// Update header pool size and trailing section offsets.
	binary.LittleEndian.PutUint32(out[20:24], uint32(len(newPoolBytes)))
	binary.LittleEndian.PutUint32(out[24:28], uint32(tailOff1+delta))
	binary.LittleEndian.PutUint32(out[28:32], uint32(tailSize1))
	binary.LittleEndian.PutUint32(out[32:36], uint32(tailOff2+delta))
	binary.LittleEndian.PutUint32(out[36:40], uint32(tailSize2))

	return out, changed, nil
}
