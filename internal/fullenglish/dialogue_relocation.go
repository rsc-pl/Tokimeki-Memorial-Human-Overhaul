package fullenglish

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"path"
	"sort"
	"strings"
	"tokimemo/internal/ps1"
)

// DialogueSectorChange binds each changed physical sector to its complete
// authenticated preimage. Callers must write to an isolated staging copy.
type DialogueSectorChange struct {
	LBA           int64
	Before, After []byte
}

type dialogueSectorView struct {
	parent  io.ReaderAt
	changes map[int64]DialogueSectorChange
}

func (v dialogueSectorView) ReadAt(p []byte, off int64) (int, error) {
	if off < 0 {
		return 0, fmt.Errorf("negative sector read")
	}
	n := 0
	for n < len(p) {
		lba := (off + int64(n)) / ps1.SectorSize
		within := int((off + int64(n)) % ps1.SectorSize)
		length := ps1.SectorSize - within
		if length > len(p)-n {
			length = len(p) - n
		}
		if c, ok := v.changes[lba]; ok {
			copy(p[n:n+length], c.After[within:within+length])
		} else {
			k, e := v.parent.ReadAt(p[n:n+length], off+int64(n))
			if e != nil {
				return n + k, e
			}
			if k != length {
				return n + k, io.ErrUnexpectedEOF
			}
		}
		n += length
	}
	return n, nil
}

func checkDialogueISO(original, after *ps1.ISO, alloc []dialogueAllocation) error {
	if after == nil || original.Volume != after.Volume || len(after.Entries) != len(original.Entries) {
		return fmt.Errorf("dialogue ISO directory drift")
	}
	modified := map[string]dialogueAllocation{}
	for _, a := range alloc {
		modified[a.bank.path] = a
	}
	for p, e := range original.Entries {
		if a, ok := modified[p]; ok {
			e.LBA = a.lba
			e.Size = int64(a.count * ps1.DataSize)
		}
		if got, ok := after.Entries[p]; !ok || got != e {
			return fmt.Errorf("dialogue ISO entry mismatch %s", p)
		}
	}
	return nil
}

// Locate the single directory record by the original, authenticated extent,
// identifier and both byte orders. Keep all other record fields intact.
func relocateDialogueDirectory(view dialogueSectorView, iso *ps1.ISO, a dialogueAllocation) error {
	dir, ok := iso.Entries[path.Dir(a.bank.path)]
	if !ok || !dir.IsDir || dir.Size <= 0 || dir.Size%ps1.DataSize != 0 {
		return fmt.Errorf("invalid dialogue parent directory")
	}
	name := path.Base(a.bank.path)
	found := 0
	for s := int64(0); s < dir.Size/ps1.DataSize; s++ {
		lba := dir.LBA + s
		raw, e := ps1.ReadSectorAt(view, lba)
		if e != nil {
			return e
		}
		if e = ps1.VerifyForm1(raw); e != nil {
			return e
		}
		data := raw[ps1.DataOffset : ps1.DataOffset+ps1.DataSize]
		for i := 0; i < len(data); {
			k := int(data[i])
			if k == 0 {
				break
			}
			if k < 34 || i+k > len(data) {
				return fmt.Errorf("malformed dialogue directory")
			}
			record := data[i : i+k]
			i += k
			n := int(record[32])
			if 33+n > len(record) {
				return fmt.Errorf("malformed dialogue name")
			}
			if strings.SplitN(string(record[33:33+n]), ";", 2)[0] != name {
				continue
			}
			oldSize := uint32(a.bank.count * ps1.DataSize)
			if record[25]&2 != 0 || binary.LittleEndian.Uint32(record[2:6]) != uint32(a.bank.lba) ||
				binary.BigEndian.Uint32(record[6:10]) != uint32(a.bank.lba) || binary.LittleEndian.Uint32(record[10:14]) != oldSize ||
				binary.BigEndian.Uint32(record[14:18]) != oldSize {
				return fmt.Errorf("dialogue directory preimage %s", a.bank.path)
			}
			found++
			binary.LittleEndian.PutUint32(record[2:6], uint32(a.lba))
			binary.BigEndian.PutUint32(record[6:10], uint32(a.lba))
			binary.LittleEndian.PutUint32(record[10:14], uint32(a.count*ps1.DataSize))
			binary.BigEndian.PutUint32(record[14:18], uint32(a.count*ps1.DataSize))
			if e = ps1.RegenerateForm1(raw); e != nil {
				return e
			}
			if e = ps1.VerifyForm1(raw); e != nil {
				return e
			}
			old, e := ps1.ReadSectorAt(iso.Reader, lba)
			if e != nil {
				return e
			}
			view.changes[lba] = DialogueSectorChange{lba, old, raw}
		}
	}
	if found != 1 {
		return fmt.Errorf("expected one directory record for %s, got %d", a.bank.path, found)
	}
	return nil
}

// PlanDialogueRelocations verifies blank non-overlapping Form1 sectors,
// authenticates the directory geometry and checks complete ISO readback.
// Same-size resources are handled by the ordinary writer.
func PlanDialogueRelocations(iso *ps1.ISO, physical map[string][]byte) ([]DialogueSectorChange, error) {
	alloc, e := dialogueAllocations(iso, physical)
	if e != nil {
		return nil, e
	}
	if len(alloc) == 0 {
		return nil, nil
	}
	raw, e := ps1.ReadSectorAt(iso.Reader, 16)
	if e != nil {
		return nil, e
	}
	pvd, e := ps1.Data(raw)
	if e != nil {
		return nil, e
	}
	if pvd[0] != 1 || string(pvd[1:6]) != "CD001" || binary.LittleEndian.Uint32(pvd[80:84]) != 317697 ||
		binary.BigEndian.Uint32(pvd[84:88]) != 317697 ||
		binary.LittleEndian.Uint32(pvd[140:144]) != 18 || binary.LittleEndian.Uint32(pvd[144:148]) != 19 ||
		binary.BigEndian.Uint32(pvd[148:152]) != 20 || binary.BigEndian.Uint32(pvd[152:156]) != 21 {
		return nil, fmt.Errorf("dialogue allocation volume geometry")
	}
	view := dialogueSectorView{iso.Reader, map[int64]DialogueSectorChange{}}
	for _, a := range alloc {
		data := physical[a.bank.path]
		for i := 0; i < a.count; i++ {
			lba := a.lba + int64(i)
			before, e := ps1.ReadSectorAt(iso.Reader, lba)
			if e != nil {
				return nil, e
			}
			if e = ps1.VerifyForm1(before); e != nil {
				return nil, fmt.Errorf("dialogue blank sector %d: %w", lba, e)
			}
			if !allZeroGrowth(before[ps1.DataOffset : ps1.DataOffset+ps1.DataSize]) {
				return nil, fmt.Errorf("dialogue allocation sector %d is not empty", lba)
			}
			if _, ok := view.changes[lba]; ok {
				return nil, fmt.Errorf("duplicate dialogue sector")
			}
			after := bytes.Clone(before)
			copy(after[ps1.DataOffset:ps1.DataOffset+ps1.DataSize], data[i*ps1.DataSize:(i+1)*ps1.DataSize])
			if e = ps1.RegenerateForm1(after); e != nil {
				return nil, e
			}
			if e = ps1.VerifyForm1(after); e != nil {
				return nil, e
			}
			view.changes[lba] = DialogueSectorChange{lba, before, after}
		}
		if e = relocateDialogueDirectory(view, iso, a); e != nil {
			return nil, e
		}
	}
	if e = verifyDialogueImage(iso, view, physical, alloc); e != nil {
		return nil, e
	}
	out := make([]DialogueSectorChange, 0, len(view.changes))
	for _, c := range view.changes {
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].LBA < out[j].LBA })
	return out, nil
}

func verifyDialogueImage(iso *ps1.ISO, after io.ReaderAt, physical map[string][]byte, alloc []dialogueAllocation) error {
	final, e := ps1.OpenISO(after, iso.Sectors)
	if e != nil {
		return e
	}
	if e = checkDialogueISO(iso, final, alloc); e != nil {
		return e
	}
	for _, a := range alloc {
		got := bytes.Buffer{}
		if e = ps1.ReadFileTo(after, iso.Sectors, a.lba, int64(a.count*ps1.DataSize), &got); e != nil {
			return e
		}
		if !bytes.Equal(got.Bytes(), physical[a.bank.path]) || !ps1.TailChecksumValid(got.Bytes()) {
			return fmt.Errorf("relocated dialogue readback %s", a.bank.path)
		}
		// This separately verifies that the old extent was not overwritten.
		for i := 0; i < a.bank.count; i++ {
			before, e := ps1.ReadSectorAt(iso.Reader, a.bank.lba+int64(i))
			if e != nil {
				return e
			}
			now, e := ps1.ReadSectorAt(after, a.bank.lba+int64(i))
			if e != nil {
				return e
			}
			if !bytes.Equal(before, now) {
				return fmt.Errorf("old dialogue extent modified: %s", a.bank.path)
			}
		}
	}
	return nil
}

// WriteDialogueRelocations applies a checked sector plan to an isolated
// staging track. Every preimage is checked before any relocation write.
// The caller owns staging and publication; this function never opens a path.
func WriteDialogueRelocations(track interface {
	io.ReaderAt
	io.WriterAt
}, changes []DialogueSectorChange) (int, error) {
	seen := map[int64]bool{}
	for _, c := range changes {
		if c.LBA < 0 || seen[c.LBA] || len(c.Before) != ps1.SectorSize || len(c.After) != ps1.SectorSize {
			return 0, fmt.Errorf("invalid dialogue sector plan %d", c.LBA)
		}
		seen[c.LBA] = true
		if err := ps1.VerifyForm1(c.Before); err != nil {
			return 0, err
		}
		if err := ps1.VerifyForm1(c.After); err != nil {
			return 0, err
		}
		raw, err := ps1.ReadSectorAt(track, c.LBA)
		if err != nil || !bytes.Equal(raw, c.Before) {
			return 0, fmt.Errorf("dialogue sector preimage mismatch %d", c.LBA)
		}
	}
	for i, c := range changes {
		n, err := track.WriteAt(c.After, c.LBA*ps1.SectorSize)
		if err != nil || n != len(c.After) {
			return i, fmt.Errorf("dialogue sector write %d: %v", c.LBA, err)
		}
		raw, err := ps1.ReadSectorAt(track, c.LBA)
		if err != nil || !bytes.Equal(raw, c.After) {
			return i, fmt.Errorf("dialogue sector readback %d", c.LBA)
		}
	}
	return len(changes), nil
}

// VerifyDialogueRelocations checks actual staging bytes after the ordinary
// writer and the relocation sectors have both completed.
func VerifyDialogueRelocations(iso *ps1.ISO, after io.ReaderAt, physical map[string][]byte) error {
	alloc, e := dialogueAllocations(iso, physical)
	if e != nil {
		return e
	}
	if len(alloc) == 0 {
		return nil
	}
	if e = verifyDialogueImage(iso, after, physical, alloc); e != nil {
		return e
	}
	overlays := map[string]bool{}
	for _, a := range alloc {
		if a.aux != nil {
			overlays[a.aux.overlay] = true
		} else if a.event {
			for _, r := range dialogueDispatches {
				overlays["CDROM/EXEDIR/"+r.name+".EXN"] = true
			}
		} else {
			overlays["CDROM/EXEDIR/DATE.EXN"] = true
		}
	}
	var checkList []string
	for p := range overlays {
		checkList = append(checkList, p)
	}
	sort.Strings(checkList)
	for _, p := range checkList {
		ent := iso.Entries[p]
		var b bytes.Buffer
		if e = ps1.ReadFileTo(after, iso.Sectors, ent.LBA, ent.Size, &b); e != nil {
			return e
		}
		if !bytes.Equal(b.Bytes(), physical[p]) || !ps1.TailChecksumValid(b.Bytes()) {
			return fmt.Errorf("staged dialogue reader %s", p)
		}
	}
	return nil
}
