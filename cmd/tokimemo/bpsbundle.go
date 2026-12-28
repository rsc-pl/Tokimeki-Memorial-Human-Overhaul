package main

import (
	"archive/zip"
	"bytes"
	"crypto/md5"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"tokimemo/internal/bps"
)

const patchReadmeName = "README.txt"

var deterministicZipTime = time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)

type fileChecksums struct {
	Name   string
	Size   int64
	CRC32  uint32
	MD5    string
	SHA256 string
}

func patchBundleName(cue string) string {
	base := filepath.Base(cue)
	return strings.TrimSuffix(base, filepath.Ext(base)) + ".zip"
}

func patchEntryName(dataTrack string) string {
	base := filepath.Base(dataTrack)
	return strings.TrimSuffix(base, filepath.Ext(base)) + ".bps"
}

func computeFileChecksums(path string) (fileChecksums, error) {
	var out fileChecksums
	f, err := os.Open(path)
	if err != nil {
		return out, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return out, err
	}
	c := crc32.NewIEEE()
	m := md5.New()
	s := sha256.New()
	if _, err := io.Copy(io.MultiWriter(c, m, s), f); err != nil {
		return out, err
	}
	out.Name = filepath.Base(path)
	out.Size = st.Size()
	out.CRC32 = c.Sum32()
	out.MD5 = hex.EncodeToString(m.Sum(nil))
	out.SHA256 = hex.EncodeToString(s.Sum(nil))
	return out, nil
}

func formatChecksumBlock(label string, fc fileChecksums) string {
	return fmt.Sprintf(
		"%s\n  File:    %s\n  Size:    %d bytes\n  CRC-32:  %08x\n  MD5:     %s\n  SHA-256: %s\n",
		label, fc.Name, fc.Size, fc.CRC32, fc.MD5, fc.SHA256,
	)
}

func buildPatchReadme(cueSum fileChecksums, audioSums []fileChecksums, sum bps.Summary, dataName, patchName string) string {
	var b strings.Builder
	b.WriteString("Tokimeki Memorial - Forever with You (Japan) (PlayStation the Best)\n")
	b.WriteString("English Patch - BPS1 Delta Distribution\n")
	b.WriteString("===================================================================\n\n")
	b.WriteString("Disc identity\n")
	b.WriteString("-------------\n")
	b.WriteString("Title:   Tokimeki Memorial - Forever with You (Japan) (PlayStation the Best)\n")
	b.WriteString("Serial:  SLPM-86053\n")
	b.WriteString("Layout:  2-track BIN/CUE (Track 1 MODE2/2352 data, Track 2 AUDIO)\n\n")
	b.WriteString("How to apply\n")
	b.WriteString("------------\n")
	b.WriteString("1. Verify that your original disc image matches the checksums below.\n")
	fmt.Fprintf(&b, "2. Apply %s to Track 1 ONLY using Floating IPS (Flips)\n", patchName)
	b.WriteString("   or RomPatcher.js.\n")
	b.WriteString("3. Keep the original CUE sheet and Track 2 audio BIN unchanged in the\n")
	b.WriteString("   same directory alongside the patched Track 1 BIN.\n")
	b.WriteString("4. Verify the patched Track 1 checksums below before launching.\n\n")
	b.WriteString("Checksums\n")
	b.WriteString("---------\n")
	b.WriteString(formatChecksumBlock("Required Original Track 1", fileChecksums{
		Name:   dataName,
		Size:   sum.SourceSize,
		CRC32:  sum.SourceCRC32,
		MD5:    sum.SourceMD5,
		SHA256: sum.SourceSHA256,
	}))
	b.WriteByte('\n')
	b.WriteString(formatChecksumBlock("Expected Patched Track 1", fileChecksums{
		Name:   dataName,
		Size:   sum.TargetSize,
		CRC32:  sum.TargetCRC32,
		MD5:    sum.TargetMD5,
		SHA256: sum.TargetSHA256,
	}))
	for _, a := range audioSums {
		b.WriteByte('\n')
		b.WriteString(formatChecksumBlock("Unchanged Track 2 Audio", a))
	}
	b.WriteByte('\n')
	b.WriteString(formatChecksumBlock("Unchanged CUE Sheet", cueSum))
	return b.String()
}

func appendPatchSection(readme, patchName string, patchBytes []byte, repoURL string) string {
	s := sha256.Sum256(patchBytes)
	c := crc32.ChecksumIEEE(patchBytes)
	var b strings.Builder
	b.WriteString(readme)
	b.WriteByte('\n')
	fmt.Fprintf(&b, "Patch File\n  File:    %s\n  Size:    %d bytes\n  CRC-32:  %08x\n  SHA-256: %s\n\n", patchName, len(patchBytes), c, hex.EncodeToString(s[:]))
	if repoURL != "" {
		b.WriteString("Project & Documentation\n")
		b.WriteString("-----------------------\n")
		b.WriteString("More information, documentation, updates and issue tracker:\n")
		fmt.Fprintf(&b, "  %s\n\n", repoURL)
	}
	b.WriteString("Distribution note\n")
	b.WriteString("-----------------\n")
	b.WriteString("This archive contains only the BPS1 binary delta patch and checksum\n")
	b.WriteString("documentation. It does not contain original disc data.\n")
	return b.String()
}

func projectRepoURL(root string) string {
	if root == "" {
		var err error
		root, err = rootDir()
		if err != nil {
			return ""
		}
	}
	slug := detectGitHubRepo(root)
	if slug == "" {
		return ""
	}
	return "https://github.com/" + slug
}

func writeZipEntry(zw *zip.Writer, name string, data []byte) error {
	hdr := &zip.FileHeader{
		Name:     name,
		Method:   zip.Deflate,
		Modified: deterministicZipTime,
	}
	hdr.SetMode(0644)
	w, err := zw.CreateHeader(hdr)
	if err != nil {
		return err
	}
	_, err = w.Write(data)
	return err
}

func writeStagedPatchBundle(cue string, info cueInfo, stage, dataTrack string) (string, int64, string, error) {
	return writeStagedPatchBundleWithRoot("", cue, info, stage, dataTrack)
}

func writeStagedPatchBundleWithRoot(root, cue string, info cueInfo, stage, dataTrack string) (string, int64, string, error) {
	patchBytes, sum, err := bps.CreateSameSize(info.Data, dataTrack)
	if err != nil {
		return "", 0, "", err
	}
	if err := bps.VerifySameSize(info.Data, dataTrack, patchBytes); err != nil {
		return "", 0, "", fmt.Errorf("BPS self-verification failed: %w", err)
	}
	cueSum, err := computeFileChecksums(cue)
	if err != nil {
		return "", 0, "", err
	}
	var audioSums []fileChecksums
	for _, p := range info.Inputs {
		if p == info.Data {
			continue
		}
		aSum, err := computeFileChecksums(p)
		if err != nil {
			return "", 0, "", err
		}
		audioSums = append(audioSums, aSum)
	}

	patchName := patchEntryName(info.Data)
	readme := appendPatchSection(
		buildPatchReadme(cueSum, audioSums, sum, filepath.Base(info.Data), patchName),
		patchName,
		patchBytes,
		projectRepoURL(root),
	)

	zipName := patchBundleName(cue)
	zipPath := filepath.Join(stage, zipName)
	f, err := os.OpenFile(zipPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return "", 0, "", err
	}
	zw := zip.NewWriter(f)
	if err := writeZipEntry(zw, patchName, patchBytes); err != nil {
		_ = zw.Close()
		_ = f.Close()
		return "", 0, "", err
	}
	if err := writeZipEntry(zw, patchReadmeName, []byte(readme)); err != nil {
		_ = zw.Close()
		_ = f.Close()
		return "", 0, "", err
	}
	if err := zw.Close(); err != nil {
		_ = f.Close()
		return "", 0, "", err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return "", 0, "", err
	}
	if err := f.Close(); err != nil {
		return "", 0, "", err
	}

	st, err := os.Stat(zipPath)
	if err != nil {
		return "", 0, "", err
	}
	zipSHA, err := auditPatchBundle(cue, info, zipPath, sum.SourceCRC32, sum.TargetCRC32, sum.SourceSize)
	if err != nil {
		return "", 0, "", err
	}
	return zipName, st.Size(), zipSHA, nil
}

func auditPatchBundle(cue string, info cueInfo, zipPath string, sourceCRC, targetCRC uint32, trackSize int64) (string, error) {
	st, err := os.Lstat(zipPath)
	if err != nil {
		return "", err
	}
	if !st.Mode().IsRegular() || st.Mode()&os.ModeSymlink != 0 {
		return "", errors.New("patch archive is not a regular file")
	}
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return "", fmt.Errorf("open patch archive: %w", err)
	}
	defer zr.Close()

	wantPatch := patchEntryName(info.Data)
	if len(zr.File) != 2 {
		return "", fmt.Errorf("patch archive must contain exactly 2 files, got %d", len(zr.File))
	}
	var sawPatch, sawReadme bool
	for _, zf := range zr.File {
		rc, err := zf.Open()
		if err != nil {
			return "", err
		}
		data, readErr := io.ReadAll(rc)
		closeErr := rc.Close()
		if readErr != nil {
			return "", readErr
		}
		if closeErr != nil {
			return "", closeErr
		}
		switch zf.Name {
		case wantPatch:
			if sawPatch {
				return "", errors.New("duplicate BPS entry in patch archive")
			}
			sawPatch = true
			sum, err := bps.Inspect(data)
			if err != nil {
				return "", fmt.Errorf("invalid BPS entry %s: %w", wantPatch, err)
			}
			if !sum.PatchCRC32Valid || sum.SourceSize != trackSize || sum.TargetSize != trackSize {
				return "", errors.New("BPS size mismatch in patch archive")
			}
			if sum.SourceCRC32 != sourceCRC || sum.TargetCRC32 != targetCRC {
				return "", errors.New("BPS CRC-32 mismatch against disc tracks")
			}
		case patchReadmeName:
			if sawReadme {
				return "", errors.New("duplicate README entry in patch archive")
			}
			sawReadme = true
			if len(data) == 0 || bytes.IndexByte(data, 0) >= 0 || !utf8.Valid(data) {
				return "", errors.New("invalid README.txt in patch archive")
			}
		default:
			return "", fmt.Errorf("unexpected file %q in patch archive", zf.Name)
		}
	}
	if !sawPatch || !sawReadme {
		return "", errors.New("patch archive missing required BPS or README entry")
	}
	_ = cue
	return diskSHA(zipPath)
}
