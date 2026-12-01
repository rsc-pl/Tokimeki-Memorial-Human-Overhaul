package n20arch

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

// PlanYearThreeSurname redirects the school narrator's saved surname at
// the exact branch-delay caller, preserving its dialogue and exam paths.
func PlanYearThreeSurname(original, current []byte) ([]byte, error) {
	if len(original) != 196608 || len(current) != len(original) || sha(original) != OverlaySHA["ETC.EXN"] {
		return nil, fmt.Errorf("school narrator source identity drift")
	}
	const branch = int(0x8014b4b0 - OverlaySlotBase)
	const call = int(0x8014b4f0 - OverlaySlotBase)
	if !bytes.Equal(original[branch:branch+8], words(0x1441000f, OLSpeakerLUI)) ||
		!bytes.Equal(current[branch:branch+8], original[branch:branch+8]) ||
		!bytes.Equal(original[call:call+28], words(jalWord(OLOriginalSpeaker), OLSpeakerDelay, 0x3c048015, 0x24841794, 0x00002825, 0x0c0143a3, 0x2406000f)) ||
		!bytes.Equal(current[call:call+28], original[call:call+28]) ||
		binary.LittleEndian.Uint32(current[C10DistributedSourceFileOff:]) != C10Magic {
		return nil, fmt.Errorf("school narrator branch or speaker preimage drift")
	}
	out := bytes.Clone(current)
	binary.LittleEndian.PutUint32(out[call:], jalWord(C10EXEGuardF1))
	binary.BigEndian.PutUint16(out[len(out)-4:], packedTableChecksum(out))
	return out, nil
}
