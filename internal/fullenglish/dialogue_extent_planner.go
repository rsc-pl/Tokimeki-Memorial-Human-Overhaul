package fullenglish

// Additional storage is supplied only by a validated dialogue bank extent.
import (
	"bytes"
	"encoding/binary"
	"fmt"
	"sort"
	"strings"
	"tokimemo/internal/script"
)

type span struct{ lo, hi int }
type plannedLine struct {
	line     script.DialogueLine
	newText  []byte
	pointers []int
	movable  bool
	where    string
}

func allZeroGrowth(b []byte) bool {
	for _, v := range b {
		if v != 0 {
			return false
		}
	}
	return true
}
func expandedDialogueInput(original []byte, sectors int) ([]byte, error) {
	if len(original) < 2048 || len(original)%2048 != 0 || sectors <= len(original)/2048 || sectors > 255 || !script.HasChecksum(original) {
		return nil, fmt.Errorf("invalid expansion")
	}
	out := make([]byte, sectors*2048)
	copy(out, original[:len(original)-4])
	copy(out[len(out)-2:], original[len(original)-2:])
	return out, script.FixChecksum(out)
}
func applyExpandedDialogue(original, data []byte, block script.DialogueBlock, pairs *script.PairEncoder) (script.PlanStats, error) {
	return applyDialogueBank(original, data, block, pairs, false)
}

func applyDialogueBank(original, data []byte, block script.DialogueBlock, pairs *script.PairEncoder, compact bool, ordinaryOffsets ...map[int]bool) (script.PlanStats, error) {
	var ordinary map[int]bool
	if len(ordinaryOffsets) > 0 {
		ordinary = ordinaryOffsets[0]
	}
	return applyDialogueBankWithRecovery(original, data, block, pairs, compact, ordinary, nil)
}

func applyDialogueBankWithRecovery(original, data []byte, block script.DialogueBlock, pairs *script.PairEncoder, compact bool, ordinaryOffsets map[int]bool, recovery *dialogueStorageRecovery, reports ...*[]DialogueLayout) (script.PlanStats, error) {
	return applyDialogueBankWithMode2(original, data, block, pairs, compact, ordinaryOffsets, nil, recovery, reports...)
}

func applyDialogueBankWithMode2(original, data []byte, block script.DialogueBlock, pairs *script.PairEncoder, compact bool, ordinaryOffsets map[int]bool, mode2 *dateReplyAuthorization, recovery *dialogueStorageRecovery, reports ...*[]DialogueLayout) (script.PlanStats, error) {
	return applyDialogueBankFull(original, data, block, pairs, compact, ordinaryOffsets, mode2, nil, recovery, reports...)
}

func applyDialogueBankFull(original, data []byte, block script.DialogueBlock, pairs *script.PairEncoder, compact bool, ordinaryOffsets map[int]bool, mode2 *dateReplyAuthorization, mode2Recoverable map[int]bool, recovery *dialogueStorageRecovery, reports ...*[]DialogueLayout) (script.PlanStats, error) {
	var result script.PlanStats
	layouts := map[int]DialogueLayout{}
	hasChecksum := script.HasChecksum(original)
	hasTrailer := len(original) >= 4 && original[len(original)-2] == 0x12 && original[len(original)-1] == 0x10
	checksumOK := hasChecksum && script.HasChecksum(data)
	if !checksumOK && len(data) == len(original) && !hasChecksum && hasTrailer && bytes.Equal(data[len(data)-4:], original[len(original)-4:]) {
		checksumOK = true
	}
	if len(original) < 2048 || len(original)%2048 != 0 || len(data)%2048 != 0 || len(data) < len(original) || (!compact && len(data) == len(original)) || len(data)/2048 > 255 || uint64(block.Base)+uint64(len(data)) > 0xffffffff || !checksumOK {
		return result, fmt.Errorf("%s (%s): invalid dialogue extent (orig=%d data=%d compact=%t base=%#x orig_cs=%t data_cs=%t)", block.Source, block.File, len(original), len(data), compact, block.Base, hasChecksum, script.HasChecksum(data))
	}
	if (len(data) == len(original) && !bytes.Equal(original, data)) || !bytes.Equal(original[:len(original)-4], data[:len(original)-4]) || !allZeroGrowth(data[len(original)-4:len(data)-4]) || !bytes.Equal(original[len(original)-2:], data[len(data)-2:]) {
		return result, fmt.Errorf("nonempty or changed added storage")
	}
	if pairs == nil {
		pairs = &script.PairEncoder{}
	}
	if mode2 != nil && len(data) > dateDialogueMaxSectors*2048 {
		return result, fmt.Errorf("mode-2 reply bank extent exceeds limit")
	}
	if mode2 != nil && (!compact || !mode2.matches(original, block)) {
		return result, fmt.Errorf("invalid mode-2 reply authorization")
	}
	maxCells := block.MaxCells
	if maxCells == 0 {
		maxCells = script.MaxCells
	}
	// Use a transactional scratch copy: errors must not leave half-written text.
	copyData := append([]byte(nil), data...)
	idx := script.NewWordIndex(original)
	if len(data) > len(original) && len(idx.PointersInto(block.Base, uint32(len(original)-4), uint32(len(data)-4))) != 0 {
		return result, fmt.Errorf("original pointer into growth region")
	}
	for pos := len(original) - 4; pos < len(data)-4; pos++ {
		if len(idx.CodeReferences(block.Base, uint32(pos), 8)) != 0 {
			return result, fmt.Errorf("original local direct reference into growth region")
		}
	}
	var jobs []plannedLine
	slots := map[int]int{}
	mode2Used := 0
	input := append([]script.DialogueLine(nil), block.Lines...)
	sort.SliceStable(input, func(i, j int) bool { return input[i].Offset < input[j].Offset })
	for _, line := range input {
		if line.Text == "" {
			continue
		}
		where := fmt.Sprintf("%s: %s @ %#x", block.Source, block.File, line.Offset)
		raw, err := script.EncodeOriginal(line.Original)
		if err != nil {
			return result, fmt.Errorf("%s: original: %w", where, err)
		}
		end := line.Offset + len(raw)
		if line.Offset < 0 || end < line.Offset || end >= len(original)-4 {
			return result, fmt.Errorf("%s: original outside file", where)
		}
		if !bytes.Equal(copyData[line.Offset:end], raw) || copyData[end] != 0 {
			return result, fmt.Errorf("%s: original text bytes or terminator differ", where)
		}
		capacity := len(raw) + 1
		for (line.Offset+capacity)%4 != 0 && line.Offset+capacity < len(original)-4 && copyData[line.Offset+capacity] == 0 {
			capacity++
		}
		var extension extendedDialoguePlan
		extra := false
		ordinary := ordinaryOffsets[line.Offset]
		var mode2Plan dateReplyPlan
		hasMode2 := false
		if mode2 != nil {
			mode2Plan, hasMode2 = mode2.plans[line.Offset]
		}
		if hasMode2 {
			mode2Used++
			if ordinary {
				return result, fmt.Errorf("%s: mode-2 reply overlaps ordinary admission", where)
			}
			if !dateReplyWrapPlanValid(line.Original, line.Text, mode2Plan, maxCells) {
				return result, fmt.Errorf("%s: invalid mode-2 reply plan", where)
			}
			line.Text = mode2Plan.text
		}
		if !hasMode2 && compact {
			if _, known, _ := lookupDialogueLayoutBank(block.File); known {
				extension, extra = planBankDialogueRecord(block.File, line.Original, line.Text, maxCells, ordinary)
				if extra {
					line.Text = extension.text
				}
			} else if isBunkaDialogueBank(block.File) {
				extension, extra = planBunkaDialogueRecord(block.File, line.Original, line.Text, maxCells, ordinary)
				if extra {
					line.Text = extension.text
				}
			} else if isAuxRowGrowthBank(block.File) {
				extension, extra = planAuxDialogueRecord(block.File, line.Original, line.Text, maxCells, ordinary)
				if extra {
					line.Text = extension.text
				}
			}
		}
		encoded, widths, err := script.EncodeEnglish(line.Text, pairs)
		if err != nil {
			return result, fmt.Errorf("%s: English: %w", where, err)
		}
		structureException := extra || (hasMode2 && mode2Plan.extraRows)
		if !structureException && script.Structure(line.Text) != script.Structure(line.Original) {
			return result, fmt.Errorf("%s: line breaks, choices or name codes differ", where)
		}
		// Match the original thought-closing punctuation.
		orgThought := strings.HasSuffix(strings.TrimRight(line.Original, "\n"), "）")
		enThought := strings.HasSuffix(strings.TrimRight(line.Text, "\n "), ")")
		if orgThought != enThought {
			return result, fmt.Errorf("%s: thought closing bracket differs", where)
		}
		fixedCompact := false
		if extra {
			// Extended records also report layouts without narrow pairs.
			encoded, widths = extension.wire, extension.widths
			if extension.compact {
				pairs.Used = true
			}
		} else if !hasMode2 && compact && (compactBankRecord(block.File, line.Original, line.Text, maxCells, ordinary) || compactBunkaRecord(block.File, line.Original, line.Text, maxCells, ordinary) || compactAuxRecord(block.File, line.Original, line.Text, maxCells, ordinary)) {
			if raw, ww, _, ok := compactBankWire(line.Original, line.Text, maxCells); ok {
				fixedCompact = true
				encoded, widths = raw, ww
				pairs.Used = true
			}
		}
		if extra || fixedCompact {
			layouts[line.Offset] = DialogueLayout{Source: block.Source, Resource: block.File, Offset: line.Offset, Rows: len(widths), Expanded: extra}
		}
		if hasMode2 && mode2Plan.extraRows {
			layouts[line.Offset] = DialogueLayout{Source: block.Source, Resource: block.File, Offset: line.Offset, Rows: len(widths), Expanded: true}
		}
		for n, w := range widths {
			if w > maxCells {
				return result, fmt.Errorf("%s: display line %d exceeds %d cells (%d)", where, n+1, maxCells, w)
			}
		}
		if line.Offset > int(^uint32(0))-int(block.Base) {
			return result, fmt.Errorf("%s: address overflow", where)
		}
		pointers := script.FindPointers(original, block.Base, uint32(line.Offset))
		movable := len(pointers) > 0 && len(idx.CodeReferences(block.Base, uint32(line.Offset), 8)) == 0
		if _, exists := slots[line.Offset]; exists {
			return result, fmt.Errorf("%s: duplicate original offset", where)
		}
		jobs = append(jobs, plannedLine{line, encoded, pointers, movable, where})
		slots[line.Offset] = line.Offset + capacity
	}
	if mode2 != nil && mode2Used != len(mode2.plans) {
		return result, fmt.Errorf("%s: unused mode-2 reply plan", block.File)
	}
	var starts []int
	for pos := range slots {
		starts = append(starts, pos)
	}
	sort.Ints(starts)
	var spans []span
	for _, start := range starts {
		stop := slots[start]
		if len(spans) > 0 && spans[len(spans)-1].hi > start {
			return result, fmt.Errorf("overlapping source strings")
		}
		if len(spans) > 0 && spans[len(spans)-1].hi == start {
			spans[len(spans)-1].hi = stop
		} else {
			spans = append(spans, span{start, stop})
		}
	}
	// Only this one separately reserved tail span is added. Do not reclaim old trailer.
	if len(data) > len(original) {
		spans = append(spans, span{len(original), len(data) - 4})
	}
	for _, s := range spans {
		for _, ptr := range idx.PointersInto(block.Base, uint32(s.lo), uint32(s.hi)) {
			if _, good := slots[int(ptr.TargetOffset)]; !good {
				return result, fmt.Errorf("%s: %s word at %#x points inside text at %#x, not string start", block.Source, block.File, ptr.WordOffset, ptr.TargetOffset)
			}
		}
		clear(copyData[s.lo:s.hi])
	}
	take := func(free *[]span, start, size int) bool {
		for i, s := range *free {
			if s.lo <= start && size <= s.hi-start {
				next := append([]span(nil), (*free)[:i]...)
				next = append(next, (*free)[i+1:]...)
				if s.lo < start {
					next = append(next, span{s.lo, start})
				}
				if start+size < s.hi {
					next = append(next, span{start + size, s.hi})
				}
				sort.Slice(next, func(i, j int) bool { return next[i].lo < next[j].lo })
				*free = next
				return true
			}
		}
		return false
	}
	free := append([]span(nil), spans...)
	pinned := make(map[int]int)
	for _, job := range jobs {
		if job.movable {
			continue
		}
		cap := slots[job.line.Offset] - job.line.Offset
		if len(job.newText)+1 > cap {
			result.Failure = &script.PackingFailure{Reason: "pinned_oversize", PinnedOffset: job.line.Offset, PinnedNeed: len(job.newText) + 1, PinnedSlot: cap}
			reason := "has no pointer to it"
			if len(job.pointers) > 0 {
				reason = "is referenced from code"
			}
			return result, fmt.Errorf("%s: string %s and needs %d bytes but has %d", job.where, reason, len(job.newText)+1, cap)
		}
		if !take(&free, job.line.Offset, len(job.newText)+1) {
			return result, fmt.Errorf("%s: pinned bytes are not free", job.where)
		}
		pinned[job.line.Offset] = job.line.Offset
	}
	for _, s := range spans {
		result.BytesAvailable += s.hi - s.lo
	}
	var aliases map[string]string
	needed := func() int {
		n := 0
		unique := map[string]bool{}
		for _, j := range jobs {
			key := string(j.newText)
			if block.ShareIdentical && j.movable {
				if unique[key] || aliases[key] != "" {
					continue
				}
				unique[key] = true
			}
			n += len(j.newText) + 1
		}
		return n
	}
	result.BytesNeeded = needed()
	var originalNeeded = result.BytesNeeded
	pack := func(order []plannedLine, bestFit bool) (map[int]int, *script.PackAttempt) {
		available := append([]span(nil), free...)
		placed := make(map[int]int, len(jobs))
		for k, v := range pinned {
			placed[k] = v
		}
		shared := map[string]int{}
		for _, job := range order {
			if !job.movable {
				continue
			}
			key := string(job.newText)
			if aliases[key] != "" {
				continue
			}
			if block.ShareIdentical {
				if at, ok := shared[key]; ok {
					placed[job.line.Offset] = at
					continue
				}
			}
			required := len(job.newText) + 1
			bestIdx := -1
			for i, s := range available {
				if s.hi-s.lo < required {
					continue
				}
				if bestIdx < 0 || (bestFit && (s.hi-s.lo < available[bestIdx].hi-available[bestIdx].lo || (s.hi-s.lo == available[bestIdx].hi-available[bestIdx].lo && s.lo < available[bestIdx].lo))) {
					bestIdx = i
				}
			}
			if bestIdx < 0 {
				info := &script.PackAttempt{FirstUnplacedOffset: job.line.Offset, Requested: required, PlacedCount: len(placed)}
				if bestFit {
					info.Strategy = "descending_best_fit"
				} else {
					info.Strategy = "original_first_fit"
				}
				for _, f := range available {
					n := f.hi - f.lo
					info.FreeTotal += n
					info.FreeSpans++
					if n > info.LargestContiguous {
						info.LargestContiguous = n
					}
				}
				return nil, info
			}
			at := available[bestIdx].lo
			placed[job.line.Offset] = at
			shared[key] = at
			if !take(&available, at, required) {
				return nil, &script.PackAttempt{Strategy: "internal_take_failure", FirstUnplacedOffset: job.line.Offset, Requested: required}
			}
		}
		for _, job := range order {
			if !job.movable {
				continue
			}
			key := string(job.newText)
			if parent := aliases[key]; parent != "" {
				at, ok := shared[parent]
				if !ok {
					return nil, &script.PackAttempt{Strategy: "suffix_parent_missing", FirstUnplacedOffset: job.line.Offset}
				}
				placed[job.line.Offset] = at + len(parent) - len(key)
			}
		}
		return placed, nil
	}
	tryPack := func() (map[int]int, *script.PackAttempt, *script.PackAttempt) {
		placed, first := pack(jobs, false)
		if placed != nil {
			return placed, first, nil
		}
		ordered := append([]plannedLine(nil), jobs...)
		sort.SliceStable(ordered, func(i, j int) bool {
			if len(ordered[i].newText) == len(ordered[j].newText) {
				return ordered[i].line.Offset < ordered[j].line.Offset
			}
			return len(ordered[i].newText) > len(ordered[j].newText)
		})
		placed, second := pack(ordered, true)
		result.UsedBestFit = true
		if placed == nil && result.BytesNeeded <= result.BytesAvailable {
			if alt, _ := pack(ordered, false); alt != nil {
				return alt, first, second
			}
		}
		return placed, first, second
	}
	placed, firstAttempt, secondAttempt := tryPack()
	var recovered dialogueStorageRecovery
	if placed == nil && recovery != nil {
		recMode2 := mode2Recoverable
		if recMode2 == nil && mode2 != nil {
			recMode2 = map[int]bool{}
			for off := range mode2.plans {
				recMode2[off] = true
			}
		}
		aliases, recovered.SuffixBytes = dialogueStorageSuffixesWithMode2(jobs, ordinaryOffsets, recMode2, block.ShareIdentical)
		result.BytesNeeded = needed()
		if len(aliases) > 0 {
			placed, firstAttempt, secondAttempt = tryPack()
		}
		if placed == nil && !recovery.LosslessOnly {
			groups := dialogueStorageGroupsWithMode2(jobs, ordinaryOffsets, recMode2, block.ShareIdentical)
			baseJobs := append([]plannedLine(nil), jobs...)
			tryPrefix := func(k int) (map[int]int, *script.PackAttempt, *script.PackAttempt, map[string]string, int, int, []plannedLine) {
				trial := append([]plannedLine(nil), baseJobs...)
				for _, g := range groups[:k] {
					for _, idx := range g.indices {
						trial[idx].newText = g.wire
					}
				}
				jobs = trial
				al, sfx := dialogueStorageSuffixesWithMode2(jobs, ordinaryOffsets, recMode2, block.ShareIdentical)
				aliases = al
				need := needed()
				result.BytesNeeded = need
				p, a1, a2 := tryPack()
				return p, a1, a2, al, sfx, need, trial
			}
			// Find the smallest prefix of highest-saving groups that fits:
			// double until first fit, then binary search the exact minimum.
			lo, hi := 0, 8
			var bestPlaced map[int]int
			var bestA1, bestA2 *script.PackAttempt
			var bestAliases map[string]string
			var bestSfx, bestNeed, bestK int
			var bestJobs []plannedLine
			for len(groups) > 0 {
				if hi > len(groups) {
					hi = len(groups)
				}
				p, a1, a2, al, sfx, need, trial := tryPrefix(hi)
				if p != nil {
					bestPlaced, bestA1, bestA2, bestAliases, bestSfx, bestNeed, bestK, bestJobs = p, a1, a2, al, sfx, need, hi, trial
					break
				}
				firstAttempt, secondAttempt = a1, a2
				if hi == len(groups) {
					break
				}
				lo = hi
				hi *= 2
			}
			if bestPlaced != nil {
				left, right := lo+1, bestK
				for left < right {
					mid := (left + right) / 2
					p, a1, a2, al, sfx, need, trial := tryPrefix(mid)
					if p != nil {
						bestPlaced, bestA1, bestA2, bestAliases, bestSfx, bestNeed, bestK, bestJobs = p, a1, a2, al, sfx, need, mid, trial
						right = mid
					} else {
						left = mid + 1
					}
				}
				jobs = bestJobs
				aliases = bestAliases
				result.BytesNeeded = bestNeed
				placed, firstAttempt, secondAttempt = bestPlaced, bestA1, bestA2
				recovered.SuffixBytes = bestSfx
				for _, g := range groups[:bestK] {
					for _, idx := range g.indices {
						recovered.CompactRecords++
						j := jobs[idx]
						l := layouts[j.line.Offset]
						rowCount := strings.Count(j.line.Text, "\n") + strings.Count(j.line.Text, "{q}") + 1
						l.Source, l.Resource, l.Offset, l.Rows, l.Storage = block.Source, block.File, j.line.Offset, rowCount, true
						layouts[j.line.Offset] = l
					}
				}
			} else {
				jobs = baseJobs
			}
		}
		if placed != nil {
			recovered.SavedBytes = originalNeeded - result.BytesNeeded
		}
	}
	if placed == nil {
		reason := "fragmented_or_strategy"
		if result.BytesNeeded > result.BytesAvailable {
			reason = "total_capacity"
		}
		result.Failure = &script.PackingFailure{Reason: reason}
		if firstAttempt != nil {
			result.Failure.Attempts = append(result.Failure.Attempts, *firstAttempt)
		}
		if secondAttempt != nil {
			result.Failure.Attempts = append(result.Failure.Attempts, *secondAttempt)
		}
		return result, fmt.Errorf("%s: %s: the English does not fit in the allocated slots (%d needed, %d available)", block.Source, block.File, result.BytesNeeded, result.BytesAvailable)
	}
	for _, job := range jobs {
		at := placed[job.line.Offset]
		copy(copyData[at:], job.newText)
		copyData[at+len(job.newText)] = 0
		for _, p := range job.pointers {
			binary.LittleEndian.PutUint32(copyData[p:], block.Base+uint32(at))
		}
		result.Placements = append(result.Placements, script.Placement{Offset: job.line.Offset, At: at, Pinned: !job.movable, Pointers: append([]int(nil), job.pointers...)})
	}
	// Verify all placed wires and every updated pointer before committing.
	writable := make([]bool, len(data))
	for _, s := range spans {
		for i := s.lo; i < s.hi; i++ {
			writable[i] = true
		}
	}
	for _, job := range jobs {
		at := placed[job.line.Offset]
		if at < 0 || at+len(job.newText) >= len(copyData)-4 || !bytes.Equal(copyData[at:at+len(job.newText)], job.newText) || copyData[at+len(job.newText)] != 0 {
			return result, fmt.Errorf("dialogue placement readback")
		}
		for _, p := range job.pointers {
			if p < 0 || p+4 > len(original)-4 || binary.LittleEndian.Uint32(copyData[p:]) != block.Base+uint32(at) {
				return result, fmt.Errorf("dialogue pointer readback")
			}
			for i := p; i < p+4; i++ {
				writable[i] = true
			}
		}
	}
	for i := 0; i < len(data)-4; i++ {
		if !writable[i] && copyData[i] != data[i] {
			return result, fmt.Errorf("unowned byte changed at %#x", i)
		}
	}
	result.Lines = len(jobs)
	seen := map[int]bool{}
	for _, at := range placed {
		seen[at] = true
	}
	result.Copies = len(seen)
	if hasChecksum {
		if err := script.FixChecksum(copyData); err != nil {
			return result, err
		}
	} else if !bytes.Equal(copyData[len(copyData)-4:], original[len(original)-4:]) {
		return result, fmt.Errorf("%s (%s): edit modified checksum trailer", block.Source, block.File)
	}
	copy(data, copyData)
	// Publish only the successful placement, after pointer and wire readback.
	if len(reports) > 0 && reports[0] != nil {
		for _, j := range jobs {
			l, ok := layouts[j.line.Offset]
			if !ok {
				continue
			}
			at := placed[j.line.Offset]
			l.inspect(data[at : at+len(j.newText)])
			*reports[0] = append(*reports[0], l)
		}
	}
	if recovery != nil {
		*recovery = recovered
		if recovered.CompactRecords > 0 {
			pairs.Used = true
		}
	}
	return result, nil
}
