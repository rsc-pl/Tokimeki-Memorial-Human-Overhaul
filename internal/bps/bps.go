package bps

import (
	"bytes"
	"crypto/md5"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"os"
)

const (
	magic         = "BPS1"
	footerSize    = 12
	minPatchSize  = len(magic) + 3 + footerSize
	streamBufSize = 1 << 20
	maxReadChunk  = 1 << 20
	mergeGap      = 12

	actionSourceRead = 0
	actionTargetRead = 1
	actionSourceCopy = 2
	actionTargetCopy = 3
)

// Summary describes the header, checksums, and action counts of a BPS1 patch.
type Summary struct {
	SourceSize      int64
	TargetSize      int64
	SourceCRC32     uint32
	TargetCRC32     uint32
	PatchCRC32      uint32
	SourceMD5       string
	TargetMD5       string
	SourceSHA256    string
	TargetSHA256    string
	PatchCRC32Valid bool
	ChangedBytes    uint64
	ActionCount     uint64
}

func appendVLQ(dst []byte, data uint64) []byte {
	for {
		x := data & 0x7f
		data >>= 7
		if data == 0 {
			return append(dst, byte(0x80|x))
		}
		dst = append(dst, byte(x))
		data--
	}
}

func readVLQ(src []byte) (uint64, int, error) {
	var data uint64
	shift := uint64(1)
	for i := 0; i < len(src) && i < 10; i++ {
		x := src[i]
		part := uint64(x & 0x7f)
		if shift != 0 && part > (^uint64(0)-data)/shift {
			return 0, 0, errors.New("BPS VLQ overflow")
		}
		data += part * shift
		if x&0x80 != 0 {
			return data, i + 1, nil
		}
		if shift > (^uint64(0))>>7 {
			return 0, 0, errors.New("BPS VLQ shift overflow")
		}
		shift <<= 7
		if data > ^uint64(0)-shift {
			return 0, 0, errors.New("BPS VLQ overflow")
		}
		data += shift
	}
	return 0, 0, errors.New("unterminated or oversized BPS VLQ")
}

func decodeRelativeDelta(encoded uint64, cur int64, limit int64) (int64, error) {
	neg := encoded&1 != 0
	mag := encoded >> 1
	if mag > uint64(limit) {
		return 0, errors.New("BPS relative offset out of range")
	}
	var next int64
	if neg {
		next = cur - int64(mag)
	} else {
		next = cur + int64(mag)
	}
	if next < 0 || next > limit {
		return 0, errors.New("BPS relative offset out of bounds")
	}
	return next, nil
}

// CreateSameSize streams sourcePath and targetPath once, returning a valid BPS1
// patch using SourceRead and TargetRead actions together with checksums for
// both files.
func CreateSameSize(sourcePath, targetPath string) ([]byte, Summary, error) {
	var sum Summary
	srcFile, err := os.Open(sourcePath)
	if err != nil {
		return nil, sum, err
	}
	defer srcFile.Close()
	tgtFile, err := os.Open(targetPath)
	if err != nil {
		return nil, sum, err
	}
	defer tgtFile.Close()

	srcStat, err := srcFile.Stat()
	if err != nil {
		return nil, sum, err
	}
	tgtStat, err := tgtFile.Stat()
	if err != nil {
		return nil, sum, err
	}
	if !srcStat.Mode().IsRegular() || !tgtStat.Mode().IsRegular() {
		return nil, sum, errors.New("BPS inputs must be regular files")
	}
	if srcStat.Size() <= 0 || srcStat.Size() != tgtStat.Size() {
		return nil, sum, fmt.Errorf("BPS inputs must be equal non-empty size (%d != %d)", srcStat.Size(), tgtStat.Size())
	}
	size := srcStat.Size()
	sum.SourceSize = size
	sum.TargetSize = size

	var patch bytes.Buffer
	patch.WriteString(magic)
	hdr := appendVLQ(nil, uint64(size))
	hdr = appendVLQ(hdr, uint64(size))
	hdr = appendVLQ(hdr, 0)
	patch.Write(hdr)

	emitSourceRead := func(length uint64) {
		if length == 0 {
			return
		}
		var tmp [16]byte
		patch.Write(appendVLQ(tmp[:0], ((length-1)<<2)|actionSourceRead))
		sum.ActionCount++
	}
	emitTargetRead := func(data []byte) {
		for len(data) > 0 {
			n := len(data)
			if n > maxReadChunk {
				n = maxReadChunk
			}
			var tmp [16]byte
			patch.Write(appendVLQ(tmp[:0], (uint64(n-1)<<2)|actionTargetRead))
			patch.Write(data[:n])
			sum.ChangedBytes += uint64(n)
			sum.ActionCount++
			data = data[n:]
		}
	}

	srcCRC := crc32.NewIEEE()
	tgtCRC := crc32.NewIEEE()
	srcMD5 := md5.New()
	tgtMD5 := md5.New()
	srcSHA := sha256.New()
	tgtSHA := sha256.New()

	srcBuf := make([]byte, streamBufSize)
	tgtBuf := make([]byte, streamBufSize)

	var sameRun uint64
	var diffRun []byte
	var gapBuf [mergeGap]byte
	gapLen := 0

	flushDiff := func() {
		if len(diffRun) == 0 {
			return
		}
		emitTargetRead(diffRun)
		diffRun = diffRun[:0]
	}
	flushSame := func() {
		if sameRun == 0 {
			return
		}
		emitSourceRead(sameRun)
		sameRun = 0
	}

	var remaining = size
	for remaining > 0 {
		n := int64(streamBufSize)
		if remaining < n {
			n = remaining
		}
		sb := srcBuf[:n]
		tb := tgtBuf[:n]
		if _, err := io.ReadFull(srcFile, sb); err != nil {
			return nil, sum, err
		}
		if _, err := io.ReadFull(tgtFile, tb); err != nil {
			return nil, sum, err
		}
		_, _ = srcCRC.Write(sb)
		_, _ = tgtCRC.Write(tb)
		_, _ = srcMD5.Write(sb)
		_, _ = tgtMD5.Write(tb)
		_, _ = srcSHA.Write(sb)
		_, _ = tgtSHA.Write(tb)

		if bytes.Equal(sb, tb) {
			if len(diffRun) == 0 {
				sameRun += uint64(n)
			} else if gapLen+int(n) > mergeGap {
				flushDiff()
				sameRun += uint64(gapLen) + uint64(n)
				gapLen = 0
			} else {
				gapLen += copy(gapBuf[gapLen:], tb)
			}
			remaining -= n
			continue
		}

		for i := 0; i < int(n); i++ {
			if sb[i] == tb[i] {
				if len(diffRun) == 0 {
					sameRun++
				} else if gapLen == mergeGap {
					flushDiff()
					sameRun += uint64(gapLen) + 1
					gapLen = 0
				} else {
					gapBuf[gapLen] = tb[i]
					gapLen++
				}
				continue
			}
			if sameRun > 0 {
				flushSame()
			}
			if gapLen > 0 {
				if len(diffRun)+gapLen >= maxReadChunk {
					flushDiff()
				}
				diffRun = append(diffRun, gapBuf[:gapLen]...)
				gapLen = 0
			}
			diffRun = append(diffRun, tb[i])
			if len(diffRun) >= maxReadChunk {
				flushDiff()
			}
		}
		remaining -= n
	}

	if len(diffRun) > 0 {
		flushDiff()
	}
	if gapLen > 0 {
		sameRun += uint64(gapLen)
		gapLen = 0
	}
	flushSame()

	sum.SourceCRC32 = srcCRC.Sum32()
	sum.TargetCRC32 = tgtCRC.Sum32()
	sum.SourceMD5 = hex.EncodeToString(srcMD5.Sum(nil))
	sum.TargetMD5 = hex.EncodeToString(tgtMD5.Sum(nil))
	sum.SourceSHA256 = hex.EncodeToString(srcSHA.Sum(nil))
	sum.TargetSHA256 = hex.EncodeToString(tgtSHA.Sum(nil))

	var footer [footerSize]byte
	binary.LittleEndian.PutUint32(footer[0:4], sum.SourceCRC32)
	binary.LittleEndian.PutUint32(footer[4:8], sum.TargetCRC32)
	patch.Write(footer[:8])
	out := patch.Bytes()
	sum.PatchCRC32 = crc32.ChecksumIEEE(out[:len(out)])
	binary.LittleEndian.PutUint32(footer[8:12], sum.PatchCRC32)
	patch.Write(footer[8:12])
	sum.PatchCRC32Valid = true

	return patch.Bytes(), sum, nil
}

// Inspect validates the BPS1 magic, header bounds, metadata bounds, and patch
// CRC-32 footer, returning the decoded header and footer fields.
func Inspect(patch []byte) (Summary, error) {
	sum, _, _, err := parseHeader(patch)
	return sum, err
}

func parseHeader(patch []byte) (Summary, int, int, error) {
	var sum Summary
	if len(patch) < minPatchSize {
		return sum, 0, 0, errors.New("BPS patch too short")
	}
	if string(patch[:len(magic)]) != magic {
		return sum, 0, 0, errors.New("invalid BPS magic")
	}
	end := len(patch) - footerSize
	sum.SourceCRC32 = binary.LittleEndian.Uint32(patch[end : end+4])
	sum.TargetCRC32 = binary.LittleEndian.Uint32(patch[end+4 : end+8])
	sum.PatchCRC32 = binary.LittleEndian.Uint32(patch[end+8 : end+12])
	actualPatchCRC := crc32.ChecksumIEEE(patch[:len(patch)-4])
	if actualPatchCRC != sum.PatchCRC32 {
		return sum, 0, 0, fmt.Errorf("BPS patch CRC-32 mismatch: got %08x, want %08x", actualPatchCRC, sum.PatchCRC32)
	}
	sum.PatchCRC32Valid = true

	pos := len(magic)
	srcSize, n, err := readVLQ(patch[pos:end])
	if err != nil {
		return sum, 0, 0, err
	}
	pos += n
	tgtSize, n, err := readVLQ(patch[pos:end])
	if err != nil {
		return sum, 0, 0, err
	}
	pos += n
	metaSize, n, err := readVLQ(patch[pos:end])
	if err != nil {
		return sum, 0, 0, err
	}
	pos += n
	if metaSize > uint64(end-pos) {
		return sum, 0, 0, errors.New("BPS metadata exceeds patch bounds")
	}
	if srcSize > uint64(^uint64(0)>>1) || tgtSize > uint64(^uint64(0)>>1) {
		return sum, 0, 0, errors.New("BPS file size overflows int64")
	}
	pos += int(metaSize)
	sum.SourceSize = int64(srcSize)
	sum.TargetSize = int64(tgtSize)
	return sum, pos, end, nil
}

// VerifySameSize decodes patch against sourcePath while streaming comparisons
// against targetPath, checking every reconstructed byte and all three CRC-32
// checksums without loading either disc track into memory.
func VerifySameSize(sourcePath, targetPath string, patch []byte) error {
	sum, pos, end, err := parseHeader(patch)
	if err != nil {
		return err
	}
	srcFile, err := os.Open(sourcePath)
	if err != nil {
		return err
	}
	defer srcFile.Close()
	tgtFile, err := os.Open(targetPath)
	if err != nil {
		return err
	}
	defer tgtFile.Close()

	srcStat, err := srcFile.Stat()
	if err != nil {
		return err
	}
	tgtStat, err := tgtFile.Stat()
	if err != nil {
		return err
	}
	if srcStat.Size() != sum.SourceSize || tgtStat.Size() != sum.TargetSize {
		return fmt.Errorf("BPS size mismatch: source %d/%d target %d/%d", srcStat.Size(), sum.SourceSize, tgtStat.Size(), sum.TargetSize)
	}
	if sum.SourceSize != sum.TargetSize {
		return errors.New("BPS inputs must have equal size for streaming verification")
	}

	srcCRC := crc32.NewIEEE()
	tgtCRC := crc32.NewIEEE()
	srcBuf := make([]byte, streamBufSize)
	tgtBuf := make([]byte, streamBufSize)
	copyBuf := make([]byte, streamBufSize)

	var outOff, srcRelOff, tgtRelOff int64
	for pos < end {
		cmd, n, err := readVLQ(patch[pos:end])
		if err != nil {
			return err
		}
		pos += n
		action := cmd & 3
		length := int64((cmd >> 2) + 1)
		if length <= 0 || length > sum.TargetSize-outOff {
			return errors.New("BPS action length exceeds target bounds")
		}
		switch action {
		case actionSourceRead:
			rem := length
			for rem > 0 {
				chunk := rem
				if chunk > streamBufSize {
					chunk = streamBufSize
				}
				sb := srcBuf[:chunk]
				tb := tgtBuf[:chunk]
				if _, err := srcFile.ReadAt(sb, outOff); err != nil {
					return err
				}
				if _, err := tgtFile.ReadAt(tb, outOff); err != nil {
					return err
				}
				if !bytes.Equal(sb, tb) {
					return fmt.Errorf("BPS SourceRead mismatch at offset %d", outOff)
				}
				_, _ = srcCRC.Write(sb)
				_, _ = tgtCRC.Write(tb)
				outOff += chunk
				rem -= chunk
			}
		case actionTargetRead:
			if uint64(length) > uint64(end-pos) {
				return errors.New("BPS TargetRead exceeds patch bounds")
			}
			rem := length
			for rem > 0 {
				chunk := rem
				if chunk > streamBufSize {
					chunk = streamBufSize
				}
				sb := srcBuf[:chunk]
				tb := tgtBuf[:chunk]
				if _, err := srcFile.ReadAt(sb, outOff); err != nil {
					return err
				}
				if _, err := tgtFile.ReadAt(tb, outOff); err != nil {
					return err
				}
				if !bytes.Equal(patch[pos:pos+int(chunk)], tb) {
					return fmt.Errorf("BPS TargetRead mismatch at offset %d", outOff)
				}
				_, _ = srcCRC.Write(sb)
				_, _ = tgtCRC.Write(tb)
				pos += int(chunk)
				outOff += chunk
				rem -= chunk
			}
		case actionSourceCopy:
			rawDelta, n, err := readVLQ(patch[pos:end])
			if err != nil {
				return err
			}
			pos += n
			srcRelOff, err = decodeRelativeDelta(rawDelta, srcRelOff, sum.SourceSize)
			if err != nil {
				return err
			}
			if length > sum.SourceSize-srcRelOff {
				return errors.New("BPS SourceCopy exceeds source bounds")
			}
			rem := length
			for rem > 0 {
				chunk := rem
				if chunk > streamBufSize {
					chunk = streamBufSize
				}
				cb := copyBuf[:chunk]
				sb := srcBuf[:chunk]
				tb := tgtBuf[:chunk]
				if _, err := srcFile.ReadAt(cb, srcRelOff); err != nil {
					return err
				}
				if _, err := srcFile.ReadAt(sb, outOff); err != nil {
					return err
				}
				if _, err := tgtFile.ReadAt(tb, outOff); err != nil {
					return err
				}
				if !bytes.Equal(cb, tb) {
					return fmt.Errorf("BPS SourceCopy mismatch at offset %d", outOff)
				}
				_, _ = srcCRC.Write(sb)
				_, _ = tgtCRC.Write(tb)
				srcRelOff += chunk
				outOff += chunk
				rem -= chunk
			}
		case actionTargetCopy:
			rawDelta, n, err := readVLQ(patch[pos:end])
			if err != nil {
				return err
			}
			pos += n
			tgtRelOff, err = decodeRelativeDelta(rawDelta, tgtRelOff, outOff)
			if err != nil {
				return err
			}
			rem := length
			for rem > 0 {
				chunk := rem
				if chunk > streamBufSize {
					chunk = streamBufSize
				}
				sb := srcBuf[:chunk]
				tb := tgtBuf[:chunk]
				if _, err := srcFile.ReadAt(sb, outOff); err != nil {
					return err
				}
				if _, err := tgtFile.ReadAt(tb, outOff); err != nil {
					return err
				}
				for i := int64(0); i < chunk; i++ {
					var one [1]byte
					if _, err := tgtFile.ReadAt(one[:], tgtRelOff); err != nil {
						return err
					}
					if one[0] != tb[i] {
						return fmt.Errorf("BPS TargetCopy mismatch at offset %d", outOff+i)
					}
					tgtRelOff++
				}
				_, _ = srcCRC.Write(sb)
				_, _ = tgtCRC.Write(tb)
				outOff += chunk
				rem -= chunk
			}
		}
	}
	if outOff != sum.TargetSize {
		return fmt.Errorf("BPS output size mismatch: got %d, want %d", outOff, sum.TargetSize)
	}
	if got := srcCRC.Sum32(); got != sum.SourceCRC32 {
		return fmt.Errorf("BPS source CRC-32 mismatch: got %08x, want %08x", got, sum.SourceCRC32)
	}
	if got := tgtCRC.Sum32(); got != sum.TargetCRC32 {
		return fmt.Errorf("BPS target CRC-32 mismatch: got %08x, want %08x", got, sum.TargetCRC32)
	}
	return nil
}

// Apply decodes a complete in-memory BPS1 patch supporting all four BPS1
// actions (SourceRead, TargetRead, SourceCopy, TargetCopy) and verifies all
// three CRC-32 checksums.
func Apply(source, patch []byte) ([]byte, error) {
	sum, pos, end, err := parseHeader(patch)
	if err != nil {
		return nil, err
	}
	if int64(len(source)) != sum.SourceSize {
		return nil, fmt.Errorf("BPS source size mismatch: got %d, want %d", len(source), sum.SourceSize)
	}
	if got := crc32.ChecksumIEEE(source); got != sum.SourceCRC32 {
		return nil, fmt.Errorf("BPS source CRC-32 mismatch: got %08x, want %08x", got, sum.SourceCRC32)
	}

	target := make([]byte, sum.TargetSize)
	var outOff, srcRelOff, tgtRelOff int64
	for pos < end {
		cmd, n, err := readVLQ(patch[pos:end])
		if err != nil {
			return nil, err
		}
		pos += n
		action := cmd & 3
		length := int64((cmd >> 2) + 1)
		if length <= 0 || length > sum.TargetSize-outOff {
			return nil, errors.New("BPS action length exceeds target bounds")
		}
		switch action {
		case actionSourceRead:
			if outOff+length > sum.SourceSize {
				return nil, errors.New("BPS SourceRead exceeds source bounds")
			}
			copy(target[outOff:outOff+length], source[outOff:outOff+length])
			outOff += length
		case actionTargetRead:
			if uint64(length) > uint64(end-pos) {
				return nil, errors.New("BPS TargetRead exceeds patch bounds")
			}
			copy(target[outOff:outOff+length], patch[pos:pos+int(length)])
			pos += int(length)
			outOff += length
		case actionSourceCopy:
			rawDelta, n, err := readVLQ(patch[pos:end])
			if err != nil {
				return nil, err
			}
			pos += n
			srcRelOff, err = decodeRelativeDelta(rawDelta, srcRelOff, sum.SourceSize)
			if err != nil {
				return nil, err
			}
			if length > sum.SourceSize-srcRelOff {
				return nil, errors.New("BPS SourceCopy exceeds source bounds")
			}
			copy(target[outOff:outOff+length], source[srcRelOff:srcRelOff+length])
			srcRelOff += length
			outOff += length
		case actionTargetCopy:
			rawDelta, n, err := readVLQ(patch[pos:end])
			if err != nil {
				return nil, err
			}
			pos += n
			tgtRelOff, err = decodeRelativeDelta(rawDelta, tgtRelOff, outOff)
			if err != nil {
				return nil, err
			}
			for i := int64(0); i < length; i++ {
				target[outOff] = target[tgtRelOff]
				outOff++
				tgtRelOff++
			}
		}
	}
	if outOff != sum.TargetSize {
		return nil, fmt.Errorf("BPS output size mismatch: got %d, want %d", outOff, sum.TargetSize)
	}
	if got := crc32.ChecksumIEEE(target); got != sum.TargetCRC32 {
		return nil, fmt.Errorf("BPS target CRC-32 mismatch: got %08x, want %08x", got, sum.TargetCRC32)
	}
	return target, nil
}
