package n20arch

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"tokimemo/internal/ps1"
)

// PlanEndingSubtitles enables the existing voiced-text visibility route in
// the ending overlay. The player-text route, audio state checks, reveal
// cadence and controller processing remain unchanged.
func PlanEndingSubtitles(original, current []byte) ([]byte, error) {
	const start, end, branch = 0x5730, 0x5aa8, 0x5a04
	if len(original) != 196608 || len(current) != len(original) || sha(original) != OverlaySHA["ENDING.EXN"] || !ps1.TailChecksumValid(current) {
		return nil, fmt.Errorf("ending subtitles: source identity or checksum")
	}
	if !bytes.Equal(original[start:end], current[start:end]) || binary.LittleEndian.Uint32(current[branch:]) != 0x13200014 || binary.LittleEndian.Uint32(current[branch+4:]) != 0 {
		return nil, fmt.Errorf("ending subtitles: visibility routine preimage mismatch")
	}
	out := bytes.Clone(current)
	binary.LittleEndian.PutUint32(out[branch:], 0)
	if err := ps1.FixTailChecksum(out); err != nil {
		return nil, err
	}
	return out, nil
}
