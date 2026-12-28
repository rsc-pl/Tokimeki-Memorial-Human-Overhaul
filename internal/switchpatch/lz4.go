// Package switchpatch builds Nintendo Switch LayeredFS overlays from shared
// translation corpora and Switch-specific templates and delta files.
package switchpatch

import (
	"encoding/binary"
	"errors"
	"fmt"
)

// lz4DecompressBlock decodes a raw LZ4 block into an output buffer of exact
// expected size uncompressedSize.
func lz4DecompressBlock(src []byte, uncompressedSize int) ([]byte, error) {
	if uncompressedSize < 0 {
		return nil, fmt.Errorf("invalid LZ4 uncompressed size: %d", uncompressedSize)
	}
	out := make([]byte, 0, uncompressedSize)
	i := 0
	n := len(src)
	for i < n {
		token := int(src[i])
		i++
		litLen := token >> 4
		if litLen == 15 {
			for {
				if i >= n {
					return nil, errors.New("truncated LZ4 literal length")
				}
				b := int(src[i])
				i++
				litLen += b
				if b != 255 {
					break
				}
			}
		}
		if i+litLen > n {
			return nil, errors.New("truncated LZ4 literals")
		}
		out = append(out, src[i:i+litLen]...)
		i += litLen
		if i >= n {
			break
		}
		if i+2 > n {
			return nil, errors.New("truncated LZ4 match offset")
		}
		offset := int(src[i]) | int(src[i+1])<<8
		i += 2
		if offset == 0 || offset > len(out) {
			return nil, fmt.Errorf("invalid LZ4 match offset %d at output %d", offset, len(out))
		}
		matchLen := (token & 0x0f) + 4
		if (token & 0x0f) == 15 {
			for {
				if i >= n {
					return nil, errors.New("truncated LZ4 match length")
				}
				b := int(src[i])
				i++
				matchLen += b
				if b != 255 {
					break
				}
			}
		}
		if len(out)+matchLen > uncompressedSize {
			return nil, fmt.Errorf("LZ4 output overflow: %d > %d", len(out)+matchLen, uncompressedSize)
		}
		start := len(out) - offset
		for k := 0; k < matchLen; k++ {
			out = append(out, out[start+k])
		}
	}
	if len(out) != uncompressedSize {
		return nil, fmt.Errorf("LZ4 size mismatch: got %d, expected %d", len(out), uncompressedSize)
	}
	return out, nil
}

// lz4CompressBlock encodes src into a valid raw LZ4 block suitable for UnityFS
// (compression type 2 or 3).
func lz4CompressBlock(src []byte) []byte {
	n := len(src)
	if n == 0 {
		return nil
	}
	const (
		hashLog   = 14
		hashSize  = 1 << hashLog
		minMatch  = 4
		lastLit   = 5
		mfLimit   = 12
		maxOffset = 0xffff
	)
	out := make([]byte, 0, n+n/255+16)
	if n < mfLimit {
		return appendLZ4LastLiterals(out, src)
	}

	var table [hashSize]int32
	for i := range table {
		table[i] = -1
	}

	hash4 := func(pos int) uint32 {
		v := binary.LittleEndian.Uint32(src[pos:])
		return (v * 2654435761) >> (32 - hashLog)
	}

	anchor := 0
	ip := 0
	limit := n - mfLimit
	matchLimit := n - lastLit

	for ip <= limit {
		h := hash4(ip)
		ref := int(table[h])
		table[h] = int32(ip)

		if ref < 0 || ip-ref > maxOffset || binary.LittleEndian.Uint32(src[ref:]) != binary.LittleEndian.Uint32(src[ip:]) {
			ip++
			continue
		}

		// Extend match forward.
		mLen := minMatch
		for ip+mLen < matchLimit && src[ref+mLen] == src[ip+mLen] {
			mLen++
		}

		litLen := ip - anchor
		tokPos := len(out)
		tokLit := litLen
		if tokLit > 15 {
			tokLit = 15
		}
		tokMatch := mLen - minMatch
		if tokMatch > 15 {
			tokMatch = 15
		}
		out = append(out, byte((tokLit<<4)|tokMatch))
		if litLen >= 15 {
			rem := litLen - 15
			for rem >= 255 {
				out = append(out, 255)
				rem -= 255
			}
			out = append(out, byte(rem))
		}
		out = append(out, src[anchor:ip]...)
		offset := ip - ref
		out = append(out, byte(offset), byte(offset>>8))
		if mLen-minMatch >= 15 {
			rem := (mLen - minMatch) - 15
			for rem >= 255 {
				out = append(out, 255)
				rem -= 255
			}
			out = append(out, byte(rem))
		}
		_ = tokPos

		ip += mLen
		anchor = ip
		if ip <= limit {
			table[hash4(ip-2)] = int32(ip - 2)
		}
	}

	return appendLZ4LastLiterals(out, src[anchor:])
}

func appendLZ4LastLiterals(out, lit []byte) []byte {
	litLen := len(lit)
	tokLit := litLen
	if tokLit > 15 {
		tokLit = 15
	}
	out = append(out, byte(tokLit<<4))
	if litLen >= 15 {
		rem := litLen - 15
		for rem >= 255 {
			out = append(out, 255)
			rem -= 255
		}
		out = append(out, byte(rem))
	}
	return append(out, lit...)
}
