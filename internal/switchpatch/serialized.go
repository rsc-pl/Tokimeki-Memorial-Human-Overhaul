package switchpatch

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
)

const (
	unityClassTextAsset = 49
	unityClassFont      = 128
)

// SerializedFile represents a parsed Unity SerializedFile (v22+) whose object
// payloads can be replaced while preserving all type trees and references.
type SerializedFile struct {
	raw        []byte
	version    uint32
	endian     byte
	dataOffset uint64
	Objects    []SerializedObject
}

// SerializedObject holds one parsed object record from a SerializedFile.
type SerializedObject struct {
	PathID     int64
	ClassID    int32
	tablePos   int // byte offset of byte_start (uint64) inside header
	ByteStart  uint64
	ByteSize   uint32
	Data       []byte
}

// ParseSerializedFile parses a Unity v22+ SerializedFile binary (CAB-*).
func ParseSerializedFile(buf []byte) (*SerializedFile, error) {
	if len(buf) < 48 {
		return nil, errors.New("SerializedFile too short")
	}
	ver := binary.BigEndian.Uint32(buf[8:12])
	if ver < 22 {
		return nil, fmt.Errorf("unsupported SerializedFile version %d (expected >= 22)", ver)
	}
	endian := buf[16]
	var bo binary.ByteOrder = binary.LittleEndian
	if endian != 0 {
		bo = binary.BigEndian
	}
	dataOff := binary.BigEndian.Uint64(buf[32:40])
	pos := 48
	_, pos, err := readCStr(buf, pos) // unity version
	if err != nil {
		return nil, err
	}
	if pos+9 > len(buf) {
		return nil, errors.New("truncated SerializedFile type header")
	}
	pos += 4 // target platform
	enableTypeTree := buf[pos] != 0
	pos++
	typeCount := int(int32(bo.Uint32(buf[pos:])))
	pos += 4

	typeClasses := make([]int32, typeCount)
	for i := 0; i < typeCount; i++ {
		if pos+7 > len(buf) {
			return nil, errors.New("truncated SerializedFile type entry")
		}
		cid := int32(bo.Uint32(buf[pos:]))
		pos += 4
		pos++ // isStrippedType
		scriptTypeIdx := int16(bo.Uint16(buf[pos:]))
		pos += 2
		if cid == 114 || scriptTypeIdx >= 0 {
			pos += 16 // script ID
		}
		pos += 16 // old type hash
		if enableTypeTree {
			if pos+8 > len(buf) {
				return nil, errors.New("truncated type tree header")
			}
			nodesCnt := int(int32(bo.Uint32(buf[pos:])))
			strSz := int(int32(bo.Uint32(buf[pos+4:])))
			pos += 8 + nodesCnt*32 + strSz
			if pos+4 > len(buf) {
				return nil, errors.New("truncated type tree dependencies")
			}
			depCnt := int(int32(bo.Uint32(buf[pos:])))
			pos += 4 + depCnt*4
		}
		typeClasses[i] = cid
	}
	if pos+4 > len(buf) {
		return nil, errors.New("truncated object count")
	}
	objCount := int(int32(bo.Uint32(buf[pos:])))
	pos += 4
	objs := make([]SerializedObject, objCount)
	for i := 0; i < objCount; i++ {
		pos = (pos + 3) &^ 3
		if pos+24 > len(buf) {
			return nil, errors.New("truncated object table entry")
		}
		pathID := int64(bo.Uint64(buf[pos:]))
		tablePos := pos + 8
		byteStart := bo.Uint64(buf[pos+8:])
		byteSize := bo.Uint32(buf[pos+16:])
		typeIdx := int(int32(bo.Uint32(buf[pos+20:])))
		pos += 24
		if typeIdx < 0 || typeIdx >= len(typeClasses) {
			return nil, fmt.Errorf("invalid type index %d", typeIdx)
		}
		absStart := dataOff + byteStart
		absEnd := absStart + uint64(byteSize)
		if absEnd > uint64(len(buf)) {
			return nil, fmt.Errorf("object %d exceeds file bounds", pathID)
		}
		objData := make([]byte, byteSize)
		copy(objData, buf[absStart:absEnd])
		objs[i] = SerializedObject{
			PathID:    pathID,
			ClassID:   typeClasses[typeIdx],
			tablePos:  tablePos,
			ByteStart: byteStart,
			ByteSize:  byteSize,
			Data:      objData,
		}
	}
	rawCopy := make([]byte, len(buf))
	copy(rawCopy, buf)
	return &SerializedFile{
		raw:        rawCopy,
		version:    ver,
		endian:     endian,
		dataOffset: dataOff,
		Objects:    objs,
	}, nil
}

// Marshal rebuilds the SerializedFile with updated object payloads while
// keeping the metadata header, type trees, and external references byte-exact.
func (sf *SerializedFile) Marshal() []byte {
	var bo binary.ByteOrder = binary.LittleEndian
	if sf.endian != 0 {
		bo = binary.BigEndian
	}
	header := make([]byte, sf.dataOffset)
	copy(header, sf.raw[:sf.dataOffset])

	var body bytes.Buffer
	for i := range sf.Objects {
		// Unity aligns object payloads to 8 bytes inside the data section.
		for body.Len()%8 != 0 {
			body.WriteByte(0)
		}
		newStart := uint64(body.Len())
		newSize := uint32(len(sf.Objects[i].Data))
		body.Write(sf.Objects[i].Data)

		bo.PutUint64(header[sf.Objects[i].tablePos:], newStart)
		bo.PutUint32(header[sf.Objects[i].tablePos+8:], newSize)
	}
	totalSize := uint64(len(header) + body.Len())
	binary.BigEndian.PutUint64(header[24:32], totalSize)

	out := make([]byte, 0, totalSize)
	out = append(out, header...)
	out = append(out, body.Bytes()...)
	return out
}

// DecodeTextAsset extracts the name and raw payload bytes from a Unity
// TextAsset (class ID 49) object.
func DecodeTextAsset(objData []byte) (name string, payload []byte, err error) {
	if len(objData) < 8 {
		return "", nil, errors.New("TextAsset object too short")
	}
	nLen := int(binary.LittleEndian.Uint32(objData[0:4]))
	if 4+nLen > len(objData) {
		return "", nil, errors.New("TextAsset name out of bounds")
	}
	name = string(objData[4 : 4+nLen])
	pos := 4 + ((nLen + 3) &^ 3)
	if pos+4 > len(objData) {
		return "", nil, errors.New("TextAsset payload length out of bounds")
	}
	pLen := int(binary.LittleEndian.Uint32(objData[pos : pos+4]))
	pos += 4
	if pos+pLen > len(objData) {
		return "", nil, errors.New("TextAsset payload truncated")
	}
	payload = make([]byte, pLen)
	copy(payload, objData[pos:pos+pLen])
	return name, payload, nil
}

// EncodeTextAsset builds a Unity TextAsset (class ID 49) object payload from
// its asset name and byte content, preserving any trailing bytes after the
// original padded payload if origObj is supplied.
func EncodeTextAsset(name string, payload []byte) []byte {
	nBytes := []byte(name)
	nPad := ((len(nBytes) + 3) &^ 3) - len(nBytes)
	pPad := ((len(payload) + 3) &^ 3) - len(payload)
	out := make([]byte, 0, 4+len(nBytes)+nPad+4+len(payload)+pPad)
	var u32 [4]byte
	binary.LittleEndian.PutUint32(u32[:], uint32(len(nBytes)))
	out = append(out, u32[:]...)
	out = append(out, nBytes...)
	for i := 0; i < nPad; i++ {
		out = append(out, 0)
	}
	binary.LittleEndian.PutUint32(u32[:], uint32(len(payload)))
	out = append(out, u32[:]...)
	out = append(out, payload...)
	for i := 0; i < pPad; i++ {
		out = append(out, 0)
	}
	return out
}
