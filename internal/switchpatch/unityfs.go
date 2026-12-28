package switchpatch

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
)

// UnityFSBundle holds a parsed UnityFS archive whose node payloads can be
// inspected, replaced, and re-serialized with standard LZ4 chunk compression.
type UnityFSBundle struct {
	Version  uint32
	UnityVer string
	UnityRev string
	Flags    uint32
	Hash     [16]byte
	Nodes    []UnityFSNode
}

// UnityFSNode is one virtual file stored inside a UnityFS archive.
type UnityFSNode struct {
	Path  string
	Flags uint32
	Data  []byte
}

func readCStr(data []byte, pos int) (string, int, error) {
	idx := bytes.IndexByte(data[pos:], 0)
	if idx < 0 {
		return "", pos, errors.New("unterminated C string")
	}
	return string(data[pos : pos+idx]), pos + idx + 1, nil
}

func decompressUnityBlock(data []byte, uncompSize int, flags uint32) ([]byte, error) {
	switch ctype := flags & 0x3f; ctype {
	case 0:
		if len(data) < uncompSize {
			return nil, fmt.Errorf("uncompressed UnityFS block truncated: %d < %d", len(data), uncompSize)
		}
		out := make([]byte, uncompSize)
		copy(out, data[:uncompSize])
		return out, nil
	case 2, 3:
		return lz4DecompressBlock(data, uncompSize)
	default:
		return nil, fmt.Errorf("unsupported UnityFS compression type %d", ctype)
	}
}

// ParseUnityFS decodes a UnityFS archive in memory.
func ParseUnityFS(data []byte) (*UnityFSBundle, error) {
	sig, pos, err := readCStr(data, 0)
	if err != nil {
		return nil, fmt.Errorf("reading UnityFS signature: %w", err)
	}
	if sig != "UnityFS" {
		return nil, fmt.Errorf("unexpected bundle signature %q", sig)
	}
	if pos+4 > len(data) {
		return nil, errors.New("truncated UnityFS version")
	}
	ver := binary.BigEndian.Uint32(data[pos:])
	pos += 4
	unityVer, pos, err := readCStr(data, pos)
	if err != nil {
		return nil, err
	}
	unityRev, pos, err := readCStr(data, pos)
	if err != nil {
		return nil, err
	}
	if pos+20 > len(data) {
		return nil, errors.New("truncated UnityFS header")
	}
	_ = binary.BigEndian.Uint64(data[pos:]) // total bundle size
	compInfoSize := int(binary.BigEndian.Uint32(data[pos+8:]))
	uncompInfoSize := int(binary.BigEndian.Uint32(data[pos+12:]))
	flags := binary.BigEndian.Uint32(data[pos+16:])
	pos += 20

	if ver >= 7 {
		pos = (pos + 15) &^ 15
	}

	var cinfo []byte
	var blocksDataStart int
	if flags&0x80 != 0 {
		if compInfoSize > len(data) {
			return nil, errors.New("truncated trailing blocksInfo")
		}
		cinfo = data[len(data)-compInfoSize:]
		blocksDataStart = pos
	} else {
		if pos+compInfoSize > len(data) {
			return nil, errors.New("truncated inline blocksInfo")
		}
		cinfo = data[pos : pos+compInfoSize]
		blocksDataStart = pos + compInfoSize
	}
	if flags&0x200 != 0 {
		blocksDataStart = (blocksDataStart + 15) &^ 15
	}

	binfo, err := decompressUnityBlock(cinfo, uncompInfoSize, flags)
	if err != nil {
		return nil, fmt.Errorf("decompressing blocksInfo: %w", err)
	}
	if len(binfo) < 24 {
		return nil, errors.New("blocksInfo too short")
	}
	b := &UnityFSBundle{
		Version:  ver,
		UnityVer: unityVer,
		UnityRev: unityRev,
		Flags:    flags,
	}
	copy(b.Hash[:], binfo[:16])
	bp := 16
	blockCount := int(binary.BigEndian.Uint32(binfo[bp:]))
	bp += 4
	type blk struct {
		uncomp, comp int
		flags        uint16
	}
	blocks := make([]blk, blockCount)
	totalUncomp := 0
	for i := 0; i < blockCount; i++ {
		if bp+10 > len(binfo) {
			return nil, errors.New("truncated block table")
		}
		us := int(binary.BigEndian.Uint32(binfo[bp:]))
		cs := int(binary.BigEndian.Uint32(binfo[bp+4:]))
		bf := binary.BigEndian.Uint16(binfo[bp+8:])
		bp += 10
		blocks[i] = blk{uncomp: us, comp: cs, flags: bf}
		totalUncomp += us
	}
	if bp+4 > len(binfo) {
		return nil, errors.New("truncated node count")
	}
	nodeCount := int(binary.BigEndian.Uint32(binfo[bp:]))
	bp += 4
	type nodeMeta struct {
		off, size uint64
		flags     uint32
		path      string
	}
	metas := make([]nodeMeta, nodeCount)
	for i := 0; i < nodeCount; i++ {
		if bp+20 > len(binfo) {
			return nil, errors.New("truncated node table")
		}
		noff := binary.BigEndian.Uint64(binfo[bp:])
		nsz := binary.BigEndian.Uint64(binfo[bp+8:])
		nflags := binary.BigEndian.Uint32(binfo[bp+16:])
		bp += 20
		var npath string
		npath, bp, err = readCStr(binfo, bp)
		if err != nil {
			return nil, err
		}
		metas[i] = nodeMeta{off: noff, size: nsz, flags: nflags, path: npath}
	}

	stream := make([]byte, 0, totalUncomp)
	cur := blocksDataStart
	for i, bk := range blocks {
		if cur+bk.comp > len(data) {
			return nil, fmt.Errorf("truncated data block %d", i)
		}
		chunk, err := decompressUnityBlock(data[cur:cur+bk.comp], bk.uncomp, uint32(bk.flags))
		if err != nil {
			return nil, fmt.Errorf("decompressing data block %d: %w", i, err)
		}
		stream = append(stream, chunk...)
		cur += bk.comp
	}

	b.Nodes = make([]UnityFSNode, nodeCount)
	for i, m := range metas {
		end := m.off + m.size
		if end > uint64(len(stream)) {
			return nil, fmt.Errorf("node %q exceeds decompressed stream", m.path)
		}
		buf := make([]byte, m.size)
		copy(buf, stream[m.off:end])
		b.Nodes[i] = UnityFSNode{Path: m.path, Flags: m.flags, Data: buf}
	}
	return b, nil
}

// Marshal serializes the UnityFS bundle using standard 128 KiB LZ4 blocks,
// matching the original archive's version and header layout flags.
func (b *UnityFSBundle) Marshal() ([]byte, error) {
	const chunkSize = 128 * 1024

	// Concatenate all node payloads sequentially.
	totalLen := 0
	for _, n := range b.Nodes {
		totalLen += len(n.Data)
	}
	stream := make([]byte, 0, totalLen)
	nodeOffsets := make([]uint64, len(b.Nodes))
	for i, n := range b.Nodes {
		nodeOffsets[i] = uint64(len(stream))
		stream = append(stream, n.Data...)
	}

	// Compress stream into 128 KiB blocks (falling back to raw if LZ4 does not shrink).
	type blockEntry struct {
		uncomp uint32
		comp   uint32
		flags  uint16
		data   []byte
	}
	var blocks []blockEntry
	for off := 0; off < len(stream); off += chunkSize {
		end := off + chunkSize
		if end > len(stream) {
			end = len(stream)
		}
		raw := stream[off:end]
		comp := lz4CompressBlock(raw)
		if len(comp) < len(raw) {
			blocks = append(blocks, blockEntry{
				uncomp: uint32(len(raw)),
				comp:   uint32(len(comp)),
				flags:  0x0003, // LZ4HC-compatible raw LZ4 block
				data:   comp,
			})
		} else {
			blocks = append(blocks, blockEntry{
				uncomp: uint32(len(raw)),
				comp:   uint32(len(raw)),
				flags:  0x0000,
				data:   raw,
			})
		}
	}
	if len(blocks) == 0 {
		blocks = append(blocks, blockEntry{uncomp: 0, comp: 0, flags: 0})
	}

	// Build uncompressed blocksInfo.
	var binfo bytes.Buffer
	binfo.Write(b.Hash[:])
	var u32 [4]byte
	var u16 [2]byte
	var u64 [8]byte
	binary.BigEndian.PutUint32(u32[:], uint32(len(blocks)))
	binfo.Write(u32[:])
	for _, bk := range blocks {
		binary.BigEndian.PutUint32(u32[:], bk.uncomp)
		binfo.Write(u32[:])
		binary.BigEndian.PutUint32(u32[:], bk.comp)
		binfo.Write(u32[:])
		binary.BigEndian.PutUint16(u16[:], bk.flags)
		binfo.Write(u16[:])
	}
	binary.BigEndian.PutUint32(u32[:], uint32(len(b.Nodes)))
	binfo.Write(u32[:])
	for i, n := range b.Nodes {
		binary.BigEndian.PutUint64(u64[:], nodeOffsets[i])
		binfo.Write(u64[:])
		binary.BigEndian.PutUint64(u64[:], uint64(len(n.Data)))
		binfo.Write(u64[:])
		binary.BigEndian.PutUint32(u32[:], n.Flags)
		binfo.Write(u32[:])
		binfo.WriteString(n.Path)
		binfo.WriteByte(0)
	}

	rawInfo := binfo.Bytes()
	flags := (b.Flags &^ 0x3f) | 0x03 // LZ4 blocksInfo by default
	compInfo := lz4CompressBlock(rawInfo)
	if len(compInfo) >= len(rawInfo) {
		flags = b.Flags &^ 0x3f
		compInfo = rawInfo
	}

	// Build header prefix before size/info fields.
	var hdr bytes.Buffer
	hdr.WriteString("UnityFS")
	hdr.WriteByte(0)
	binary.BigEndian.PutUint32(u32[:], b.Version)
	hdr.Write(u32[:])
	hdr.WriteString(b.UnityVer)
	hdr.WriteByte(0)
	hdr.WriteString(b.UnityRev)
	hdr.WriteByte(0)
	sizeFieldPos := hdr.Len()
	hdr.Write(make([]byte, 20)) // size(8), compInfoSz(4), uncompInfoSz(4), flags(4)
	if b.Version >= 7 {
		for hdr.Len()%16 != 0 {
			hdr.WriteByte(0)
		}
	}

	var out bytes.Buffer
	out.Write(hdr.Bytes())

	if flags&0x80 == 0 {
		out.Write(compInfo)
	}
	if flags&0x200 != 0 {
		for out.Len()%16 != 0 {
			out.WriteByte(0)
		}
	}
	for _, bk := range blocks {
		out.Write(bk.data)
	}
	if flags&0x80 != 0 {
		out.Write(compInfo)
	}

	result := out.Bytes()
	binary.BigEndian.PutUint64(result[sizeFieldPos:], uint64(len(result)))
	binary.BigEndian.PutUint32(result[sizeFieldPos+8:], uint32(len(compInfo)))
	binary.BigEndian.PutUint32(result[sizeFieldPos+12:], uint32(len(rawInfo)))
	binary.BigEndian.PutUint32(result[sizeFieldPos+16:], flags)
	return result, nil
}
