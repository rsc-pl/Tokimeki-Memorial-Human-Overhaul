package fullenglish

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"tokimemo/internal/patchplan"
	"tokimemo/internal/ps1"
	"tokimemo/internal/script"
)

// The native festival loader publishes three row/control tables. Only
// control-zero cells reached by the verified selection paths are eligible.
// Eligibility follows native pointers rather than dialogue text or name data.
type dialogueAlignmentResource struct {
	file, digest         string
	size, rows, controls int
	cells                [][2]int
}

var dialogueAlignmentResources = []dialogueAlignmentResource{
	{"CDROM/BUNKA/KT_S6B.BIN", "e2b8b5c4758dcbcdc6b5847834fa7871fd7ed9e542a95656cc3a65e203fdf502", 24576, 0x346c, 0x3784, [][2]int{{12, 1}, {13, 1}, {14, 1}, {22, 3}, {23, 1}, {24, 3}, {25, 1}, {26, 3}, {27, 1}, {29, 1}}},
	{"CDROM/BUNKA/FU_S6.BIN", "57d332fee126fec9a5a2fb19cb83ab8df4a07a2c09f50bfb0cca4bc133700a5c", 34816, 0x47f8, 0x4d50, [][2]int{{115, 3}, {121, 3}}},
	{"CDROM/BUNKA/FU_S6B.BIN", "01d5bc68bac491c24b09ff1856c083bb162e022c4cd6c62464e9f9ff1de7e284", 49152, 0x6af0, 0x71f4, [][2]int{{86, 5}, {92, 5}, {118, 3}, {144, 1}, {145, 1}, {146, 1}}},
	{"CDROM/BUNKA/KS_S6B.BIN", "eb667c6df8b675988168622a0c2139c540fd485f97dfcf1785c622ea56eb0e11", 22528, 0x2e58, 0x3114, [][2]int{{26, 1}, {28, 1}, {30, 1}, {32, 1}}},
	{"CDROM/BUNKA/HI_S6.BIN", "f8ab534ff53821ded7201e4720f47232319aece51ec20746fbba8c57c0297aea", 53248, 0x701c, 0x7838, [][2]int{{17, 3}, {146, 0}, {150, 0}, {24, 0}, {25, 0}, {57, 0}, {58, 0}}},
	{"CDROM/BUNKA/HI_S6B.BIN", "5caa5da1cf67d292bf119b1ad7e5347108c247eadb502c90d1df4f2ff1b81e6f", 20480, 0x2ae8, 0x2d98, [][2]int{{32, 3}}},
	{"CDROM/BUNKA/KT_S62.BIN", "9588325d5dd206e52015ec56f77162f74ce1526f9ab23a60b1906862ec65a6cd", 47104, 0x6578, 0x6c8c, [][2]int{{13, 0}}},
	{"CDROM/BUNKA/NI_S6.BIN", "bacd87650bb80675edd6b595e74ea733cc96c565337180cd6345d8db465272a8", 20480, 0x2968, 0x2ca8, [][2]int{{4, 0}}},
	{"CDROM/BUNKA/FU_S6W.BIN", "779a907efb7c0dc9945355d4788e1a031d7f3fc92a287f98964bc796ca645a28", 30720, 0x3dec, 0x4320, [][2]int{{74, 1}, {78, 1}, {82, 1}}},
	{"CDROM/BUNKA/KS_S6O.BIN", "2e757fe52b0aafd204961f7e01e24f0a5f191f58199083f3e8dc5732a41e1f93", 14336, 0x1c78, 0x1e44, [][2]int{{13, 0}}},
	{"CDROM/BUNKA/KY_S6W.BIN", "198e4bf5efc8c87439ac08046655895867fb0a57be9a2381ec6f5e99fd077a1d", 32768, 0x4134, 0x463c, [][2]int{{63, 1}, {64, 1}, {65, 1}}},
	{"CDROM/BUNKA/KS_S61.BIN", "9b56af42175ff8cf2405a81f0788df5e1a9496a780bdf87a26aaaca1b7e1479e", 40960, 0x59e0, 0x5fe8, [][2]int{{42, 1}, {43, 1}}},
}

func composeDialogueAlignment(source patchplan.Reader, batch patchplan.Batch, english map[string][]byte) (int, error) {
	total := 0
	for _, resource := range dialogueAlignmentResources {
		count, err := composeAlignmentResource(source, batch, english, resource)
		if err != nil {
			return 0, err
		}
		total += count
	}
	return total, nil
}

func composeAlignmentResource(source patchplan.Reader, batch patchplan.Batch, english map[string][]byte, resource dialogueAlignmentResource) (int, error) {
	bank := resource.file
	const base uint32 = 0x801e8000
	selected := -1
	for i := range batch.Dialogue {
		if batch.Dialogue[i].File != bank {
			continue
		}
		if selected >= 0 {
			return 0, fmt.Errorf("dialogue alignment: multiple blocks for resource")
		}
		selected = i
	}
	if selected < 0 {
		return 0, nil
	}
	b, err := source.ReadFile(bank)
	if err != nil {
		return 0, err
	}
	if len(b) != resource.size || fullHash(b) != resource.digest || batch.Dialogue[selected].Base != base {
		return 0, fmt.Errorf("dialogue alignment: resource identity")
	}
	// Other operation types must not modify the authenticated table resource.
	for _, p := range batch.Strings {
		if p.File == bank {
			return 0, fmt.Errorf("dialogue alignment: overlapping string edits")
		}
	}
	for _, p := range batch.Images {
		if p.File == bank {
			return 0, fmt.Errorf("dialogue alignment: overlapping image edits")
		}
	}
	for _, p := range batch.Bytes {
		if p.File == bank {
			return 0, fmt.Errorf("dialogue alignment: overlapping byte edits")
		}
	}
	var pointers []int
	for _, cell := range resource.cells {
		row, col := cell[0], cell[1]
		if resource.rows+4*(row+1) > resource.controls || resource.controls+4*(row+1) > len(b) {
			return 0, fmt.Errorf("dialogue alignment: table bounds")
		}
		v := int(binary.LittleEndian.Uint32(b[resource.rows+4*row:]) - base)
		c := int(binary.LittleEndian.Uint32(b[resource.controls+4*row:]) - base)
		if v < 0 || v > len(b)-4*(col+1) || c < 0 || c > len(b)-col-1 || b[c+col] != 0 {
			return 0, fmt.Errorf("dialogue alignment: native cell bounds or control")
		}
		for _, control := range b[c : c+col] {
			if control == 0xff {
				return 0, fmt.Errorf("dialogue alignment: cell after terminator")
			}
		}
		pointers = append(pointers, v+4*col)
	}
	block := batch.Dialogue[selected]
	repacked := bytes.Clone(b)
	stats, err := script.ApplyDialogue(b, repacked, block, nil)
	if err != nil {
		return 0, err
	}
	checksum := ps1.TailChecksumValid(b)
	if checksum {
		if err = ps1.FixTailChecksum(repacked); err != nil {
			return 0, err
		}
	}
	if !bytes.Equal(english[bank], repacked) {
		return 0, fmt.Errorf("dialogue alignment: packed resource differs")
	}
	count, err := tagDialogueAlignment(repacked, block, stats, pointers)
	if err != nil {
		return 0, err
	}
	if count == 0 {
		return 0, nil
	}
	if checksum {
		if err = ps1.FixTailChecksum(repacked); err != nil {
			return 0, err
		}
	}
	english[bank] = repacked
	return count, nil
}
