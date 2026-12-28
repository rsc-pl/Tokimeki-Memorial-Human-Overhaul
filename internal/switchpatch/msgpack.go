package switchpatch

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
)

// PatchMsgPack walks a MessagePack binary stream, preserving every non-string
// token byte-for-byte while applying translate(s) to each UTF-8 string value.
// Byte-exact copying of all integers, floats, bins, and extensions guarantees
// C# MessagePack deserializers receive identical wire types.
func PatchMsgPack(src []byte, translate func(s string) (string, bool)) ([]byte, int, error) {
	var out bytes.Buffer
	out.Grow(len(src))
	pos := 0
	changed := 0

	var walk func() error
	walk = func() error {
		if pos >= len(src) {
			return errors.New("unexpected EOF in MessagePack stream")
		}
		b := src[pos]
		// Positive fixint (0x00..0x7f) or negative fixint (0xe0..0xff)
		if b <= 0x7f || b >= 0xe0 {
			out.WriteByte(b)
			pos++
			return nil
		}
		// Fixmap (0x80..0x8f)
		if b >= 0x80 && b <= 0x8f {
			n := int(b & 0x0f)
			out.WriteByte(b)
			pos++
			for i := 0; i < n*2; i++ {
				if err := walk(); err != nil {
					return err
				}
			}
			return nil
		}
		// Fixarray (0x90..0x9f)
		if b >= 0x90 && b <= 0x9f {
			n := int(b & 0x0f)
			out.WriteByte(b)
			pos++
			for i := 0; i < n; i++ {
				if err := walk(); err != nil {
					return err
				}
			}
			return nil
		}
		// Fixstr (0xa0..0xbf)
		if b >= 0xa0 && b <= 0xbf {
			n := int(b & 0x1f)
			pos++
			if pos+n > len(src) {
				return errors.New("truncated MessagePack fixstr")
			}
			s := string(src[pos : pos+n])
			pos += n
			if repl, ok := translate(s); ok && repl != s {
				writeMsgPackStr(&out, repl)
				changed++
			} else {
				writeMsgPackStr(&out, s)
			}
			return nil
		}

		switch b {
		case 0xc0, 0xc2, 0xc3: // nil, false, true
			out.WriteByte(b)
			pos++
		case 0xc4, 0xc5, 0xc6: // bin8, bin16, bin32
			hdrLen := 1 << (b - 0xc4)
			if pos+1+hdrLen > len(src) {
				return errors.New("truncated MessagePack bin header")
			}
			n := readBEInt(src[pos+1 : pos+1+hdrLen])
			end := pos + 1 + hdrLen + n
			if end > len(src) {
				return errors.New("truncated MessagePack bin payload")
			}
			out.Write(src[pos:end])
			pos = end
		case 0xc7, 0xc8, 0xc9: // ext8, ext16, ext32
			hdrLen := 1 << (b - 0xc7)
			if pos+1+hdrLen+1 > len(src) {
				return errors.New("truncated MessagePack ext header")
			}
			n := readBEInt(src[pos+1 : pos+1+hdrLen])
			end := pos + 1 + hdrLen + 1 + n
			if end > len(src) {
				return errors.New("truncated MessagePack ext payload")
			}
			out.Write(src[pos:end])
			pos = end
		case 0xca: // float32
			return copyFixed(src, &pos, &out, 5)
		case 0xcb: // float64
			return copyFixed(src, &pos, &out, 9)
		case 0xcc, 0xd0: // uint8, int8
			return copyFixed(src, &pos, &out, 2)
		case 0xcd, 0xd1: // uint16, int16
			return copyFixed(src, &pos, &out, 3)
		case 0xce, 0xd2: // uint32, int32
			return copyFixed(src, &pos, &out, 5)
		case 0xcf, 0xd3: // uint64, int64
			return copyFixed(src, &pos, &out, 9)
		case 0xd4: // fixext1
			return copyFixed(src, &pos, &out, 3)
		case 0xd5: // fixext2
			return copyFixed(src, &pos, &out, 4)
		case 0xd6: // fixext4
			return copyFixed(src, &pos, &out, 6)
		case 0xd7: // fixext8
			return copyFixed(src, &pos, &out, 10)
		case 0xd8: // fixext16
			return copyFixed(src, &pos, &out, 18)
		case 0xd9, 0xda, 0xdb: // str8, str16, str32
			hdrLen := 1 << (b - 0xd9)
			if pos+1+hdrLen > len(src) {
				return errors.New("truncated MessagePack str header")
			}
			n := readBEInt(src[pos+1 : pos+1+hdrLen])
			pos += 1 + hdrLen
			if pos+n > len(src) {
				return errors.New("truncated MessagePack str payload")
			}
			s := string(src[pos : pos+n])
			pos += n
			if repl, ok := translate(s); ok && repl != s {
				writeMsgPackStr(&out, repl)
				changed++
			} else {
				writeMsgPackStr(&out, s)
			}
		case 0xdc, 0xdd: // array16, array32
			hdrLen := 2 << (b - 0xdc)
			if pos+1+hdrLen > len(src) {
				return errors.New("truncated MessagePack array header")
			}
			n := readBEInt(src[pos+1 : pos+1+hdrLen])
			out.Write(src[pos : pos+1+hdrLen])
			pos += 1 + hdrLen
			for i := 0; i < n; i++ {
				if err := walk(); err != nil {
					return err
				}
			}
		case 0xde, 0xdf: // map16, map32
			hdrLen := 2 << (b - 0xde)
			if pos+1+hdrLen > len(src) {
				return errors.New("truncated MessagePack map header")
			}
			n := readBEInt(src[pos+1 : pos+1+hdrLen])
			out.Write(src[pos : pos+1+hdrLen])
			pos += 1 + hdrLen
			for i := 0; i < n*2; i++ {
				if err := walk(); err != nil {
					return err
				}
			}
		default:
			return fmt.Errorf("unsupported MessagePack tag 0x%02x at offset %d", b, pos)
		}
		return nil
	}

	if err := walk(); err != nil {
		return nil, 0, err
	}
	if pos != len(src) {
		return nil, 0, fmt.Errorf("trailing bytes in MessagePack stream: %d != %d", pos, len(src))
	}
	if changed == 0 {
		cp := make([]byte, len(src))
		copy(cp, src)
		return cp, 0, nil
	}
	return out.Bytes(), changed, nil
}

func readBEInt(b []byte) int {
	switch len(b) {
	case 1:
		return int(b[0])
	case 2:
		return int(binary.BigEndian.Uint16(b))
	case 4:
		return int(binary.BigEndian.Uint32(b))
	default:
		return 0
	}
}

func copyFixed(src []byte, pos *int, out *bytes.Buffer, n int) error {
	if *pos+n > len(src) {
		return errors.New("truncated MessagePack fixed value")
	}
	out.Write(src[*pos : *pos+n])
	*pos += n
	return nil
}

func writeMsgPackStr(out *bytes.Buffer, s string) {
	n := len(s)
	switch {
	case n <= 31:
		out.WriteByte(byte(0xa0 | n))
	case n <= 0xff:
		out.WriteByte(0xd9)
		out.WriteByte(byte(n))
	case n <= 0xffff:
		out.WriteByte(0xda)
		var b [2]byte
		binary.BigEndian.PutUint16(b[:], uint16(n))
		out.Write(b[:])
	default:
		out.WriteByte(0xdb)
		var b [4]byte
		binary.BigEndian.PutUint32(b[:], uint32(n))
		out.Write(b[:])
	}
	out.WriteString(s)
}
