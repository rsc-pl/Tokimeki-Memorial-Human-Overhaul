package n20arch

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"tokimemo/internal/mips"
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

// PlanEndingShadowOffset keeps both native text sprites and their palette,
// changing the shadow displacement only for the voiced-text style in the
// ending scene. The original displacement is an identity operation.
func PlanEndingShadowOffset(original, current []byte, offset int) ([]byte, error) {
	if offset != 1 && offset != 2 {
		return nil, fmt.Errorf("ending shadow offset must be 1 or 2")
	}
	if offset == 1 {
		return current, nil
	}
	const start, end = 0x8004f024, 0x8004f0b4
	if err := validateEndingShadowRenderer(original, current); err != nil {
		return nil, err
	}
	at := func(pc uint32) int { return int(pc - Base) }
	// Reuse the screen-offset pointer for X and Y in this straight-line
	// block. The equality result is 1 only when scene=0x63 and style=1;
	// all other records retain a one-pixel displacement. Keep the existing
	// CLUT call at its original PC and preserve its arguments and delay slot.
	program := words(
		0x3c0b800b, 0x916b3f6a, 0x3c0f8012, 0x02eb0019,
		0x8defeca0, 0x3c03800e, 0x906e738e, 0x000fc040,
		0x0078c821, 0x87296294, 0x86280000, 0x92220004,
		0x01285021, 0x00006012, 0x014c6821,
		0x25ceff9d, // addiu t6,t6,-0x63
		0x2458ffff, // addiu t8,v0,-1
		0x01d87025, // or t6,t6,t8
		0x2dce0001, // sltiu t6,t6,1
		0x25ce0001, // addiu t6,t6,1
		0x01ae5021, 0xa60a0008, 0x86280002, 0x87296298,
		0xa213000d, 0x01285821, 0x016e5021, 0xa60a000a,
		0xa212000c, 0x30440008, 0x00046080, 0x30450007,
		0x24a501f8, 0x0c027b5d, 0x25840110, 0xa602000e,
	)
	if len(program) != end-start {
		return nil, fmt.Errorf("ending shadow: instruction extent mismatch")
	}
	out := bytes.Clone(current)
	copy(out[at(start):at(end)], program)
	return out, nil
}

func validateEndingShadowRenderer(original, current []byte) error {
	if len(original) != 667648 || len(current) != len(original) || sha(original) != OriginalEXESHA {
		return fmt.Errorf("ending shadow: executable identity")
	}
	at := func(pc uint32) int { return int(pc - Base) }
	// Verify the renderer, scene selector, scene-to-overlay lookup and CLUT
	// function before replacing the bounded, single-entry shadow block.
	for _, span := range [][2]uint32{
		{0x8004ee10, 0x8004f268}, {0x800429d8, 0x800429f4},
		{0x800b19e8, 0x800b1bec}, {0x800af5e8, 0x800af7ec}, {0x8009ed74, 0x8009ed8c},
	} {
		if !bytes.Equal(original[at(span[0]):at(span[1])], current[at(span[0]):at(span[1])]) {
			return fmt.Errorf("ending shadow: renderer or scene preimage mismatch at %#x", span[0])
		}
	}
	count := 0
	for _, scene := range SceneSlots(original) {
		if scene.LBA == 0x92ea {
			if scene.Scene != 0x63 || !scene.Loads {
				return fmt.Errorf("ending shadow: scene mapping mismatch")
			}
			count++
		}
	}
	if count != 1 {
		return fmt.Errorf("ending shadow: scene mapping count %d", count)
	}
	return nil
}

// PlanEndingShadowLayers supports one to four black copies of the voiced
// text in the ending scene. Offsets are relative to the unchanged foreground.
// A single diagonal offset matching the native displacement planner retains
// its existing implementation. Other settings reuse the native packet area.
func PlanEndingShadowLayers(original, current []byte, offsets [][2]int) ([]byte, error) {
	if len(offsets) < 1 || len(offsets) > 4 {
		return nil, fmt.Errorf("ending shadow: expected one to four offsets")
	}
	seen := map[[2]int]bool{}
	for _, p := range offsets {
		if p[0] < -3 || p[0] > 3 || p[1] < -3 || p[1] > 3 || p == [2]int{} || seen[p] {
			return nil, fmt.Errorf("ending shadow: offsets must be distinct pairs in -3..3, excluding (0,0)")
		}
		seen[p] = true
	}
	if len(offsets) == 1 && offsets[0][0] == offsets[0][1] && offsets[0][0] >= 1 && offsets[0][0] <= 2 {
		return PlanEndingShadowOffset(original, current, offsets[0][0])
	}
	if err := validateEndingShadowRenderer(original, current); err != nil {
		return nil, err
	}
	const start, end = 0x8004efe4, 0x8004f0dc
	at := func(pc uint32) int { return int(pc - Base) }
	// The native frame setup partitions two 0x10c00-byte packet areas.
	// The native allocator advances by four times each rounded request; the
	// ordering-table insertion prepends each packet. These exact routines
	// are required by the shadow loop and its register lifetime.
	for _, span := range [][2]uint32{
		{0x800422c8, 0x800423d4}, {0x800490c0, 0x80049140},
		{0x800493a8, 0x800494b8},
		{0x8009eed0, 0x8009ef0c}, {0x8009f090, 0x8009f0a4},
		{0x8009ef84, 0x8009efd8},
	} {
		if !bytes.Equal(original[at(span[0]):at(span[1])], current[at(span[0]):at(span[1])]) {
			return nil, fmt.Errorf("ending shadow: packet routine preimage mismatch at %#x", span[0])
		}
	}
	// Pack signed four-bit coordinates, one byte per copy. The native
	// ordering table prepends each packet, so later copies draw first.
	pack := func(p [2]int) int { return (p[0] & 15) | (p[1]&15)<<4 }
	first, packed := pack(offsets[0]), uint32(0)
	for i, p := range offsets {
		packed |= uint32(pack(p)) << (8 * i)
	}
	// Use the linked foreground for geometry and texture. Separate signed
	// additions preserve each coordinate. Reserve native counter units
	// for all remaining glyphs, final commands and 16 KiB of frame headroom.
	// Three additional copies require up to 104 units per glyph; round up
	// to 128 for the three- and four-copy paths. The alternate frame mode or insufficient
	// capacity keeps only the first configured copy.
	reserveShift := 6
	if len(offsets) >= 3 {
		reserveShift = 7
	}
	program, err := mips.Assemble(fmt.Sprintf(`
        lui t0,0x8012
        lw t5,-4960(t0)
        lui t1,0x800e
        lbu t2,0x738e(t1)
        lbu t3,4(s1)
        addiu t2,t2,-0x63
        addiu t3,t3,-1
        or t2,t2,t3
        bnez t2,draw
        addiu t4,zero,0x11
        addiu t4,zero,%d
        sltiu t2,t5,2
        beqz t2,draw
        sll t0,t5,1
        addu t0,t0,t5
        sll t0,t0,2
        addu t0,t0,t1
        lw t2,0x62a0(t0)
        lui t3,0x800b
        lh t3,0x3f62(t3)
        lbu t1,0x7388(t1)
        subu t3,t3,s4
        sll t3,t3,%d
        addu t2,t2,t3
        addiu t1,t1,-0x90
        sltiu t2,t2,0x32c1
        sltiu t1,t1,1
        sltu t2,t1,t2
        beqz t2,draw
        lui t3,%d
        ori t4,t3,%d
    draw:
        move a1,t5
        jal 0x800490f0
        addiu a0,zero,16
        lui t0,0x7c00
        sw t0,4(v0)
        addiu t0,zero,3
        sb t0,3(v0)
        lh t0,8(s0)
        lh t1,10(s0)
        sll t2,t4,28
        sra t2,t2,28
        addu t0,t0,t2
        sll t2,t4,24
        sra t2,t2,28
        addu t1,t1,t2
        sh t0,8(v0)
        sh t1,10(v0)
        lw t0,12(s0)
        lui t1,1
        addu t0,t0,t1
        sw t0,12(v0)
        lui t0,0x800f
        addiu t0,t0,-29536
        sll t1,t5,10
        addu t1,t1,s6
        addu a0,t0,t1
        jal 0x8009eed0
        move a1,v0
        srl t4,t4,8
        bnez t4,draw
        addiu at,zero,0x7f
`, first, reserveShift, packed>>16, packed&0xffff), start, nil)
	if err != nil || len(program) != end-start {
		return nil, fmt.Errorf("ending shadow: instruction extent %d: %v", len(program), err)
	}
	out := bytes.Clone(current)
	copy(out[at(start):at(end)], program)
	return out, nil
}
