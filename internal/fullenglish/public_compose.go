package fullenglish

// Production English composition using the authenticated in-process name
// conversion and overlay planner. Both GEKO variants are checked, while the
// currently selected bare layout remains provisional. This is not a decision
// about the translation's final wording or a proof of runtime memory safety.

import (
	"bytes"
	"encoding/json"
	"fmt"
)

func ComposeEnglish(root, cue string) (map[string][]byte, error) {
	files, _, err := ComposeEnglishWithSummary(root, cue)
	return files, err
}

// DialogueLayout identifies transformed records without exposing their text.
// Offsets refer to original resources. Visible row numbers start at one.
type DialogueLayout struct {
	Source, Resource    string
	Offset, Rows, Pairs int
	Expanded, Storage   bool
	CompactRows         []int
}

func (l *DialogueLayout) inspect(wire []byte) {
	l.CompactRows = nil
	l.Pairs = 0
	rowIdx := 0
	for _, alt := range bytes.Split(wire, []byte{'q'}) {
		for _, row := range bytes.Split(alt, []byte{0x20}) {
			rowIdx++
			before := l.Pairs
			for _, c := range row {
				for _, g := range dialogueLigatures {
					if c == g.code {
						l.Pairs++
						break
					}
				}
			}
			if l.Pairs > before {
				l.CompactRows = append(l.CompactRows, rowIdx)
			}
		}
	}
}

// CompositionSummary exposes successful planner transformations without
// exposing translation content or changing the corpus.
type CompositionSummary struct {
	DialogueLayouts           []DialogueLayout
	AutoWrappedDialogue       int
	CompactDialogue           int
	RecoveredDialogueBanks    int
	StorageCompactDialogue    int
	RecoveredDialogueBytes    int
	SharedDialogueSuffixBytes int
	ExtendedDialogue          int
	NamedExtendedDialogue     int
	ScrolledDialogue          int
	DateExtendedDialogue      int
	CustomGraphics            []CustomGraphicSummary
}

func ComposeEnglishWithSummary(root, cue string) (map[string][]byte, CompositionSummary, error) {
	var summary CompositionSummary
	var sink map[string][]byte
	var log bytes.Buffer
	if err := composeFullEnglishPlan(root, cue, &log, &sink); err != nil {
		return nil, summary, err
	}
	var result imageCompositionReport
	if err := json.Unmarshal(log.Bytes(), &result); err != nil {
		return nil, summary, fmt.Errorf("integrated plan report invalid: %w", err)
	}
	if result.Status != "TWO_GEKO_POLICIES_PASS_OFFLINE_NOT_RUNTIME" || len(result.Policies) != 2 || sink == nil {
		for _, p := range result.Policies {
			if p.Blocker != "" {
				return nil, summary, fmt.Errorf("%s: %s", p.Policy, p.Blocker)
			}
		}
		return nil, summary, fmt.Errorf("normal full-English composition refused: %s: %s", result.Status, result.RuntimeBlocker)
	}
	for _, p := range result.Policies {
		if p.Status != "COMPLETE_EN_N10_N20_PLAN_PASS_OFFLINE_ONLY" {
			return nil, summary, fmt.Errorf("unvalidated GEKO branch %s", p.Policy)
		}
	}
	summary.DialogueLayouts = result.DialogueLayouts
	summary.AutoWrappedDialogue = result.AutoWrappedDialogue
	summary.CompactDialogue = result.CompactDialogue
	summary.RecoveredDialogueBanks = result.RecoveredDialogueBanks
	summary.StorageCompactDialogue = result.StorageCompactDialogue
	summary.RecoveredDialogueBytes = result.RecoveredDialogueBytes
	summary.SharedDialogueSuffixBytes = result.SharedDialogueSuffixBytes
	summary.ExtendedDialogue = result.ExtendedDialogue
	summary.NamedExtendedDialogue = result.NamedExtendedDialogue
	summary.ScrolledDialogue = result.ScrolledDialogue
	summary.DateExtendedDialogue = result.DateExtendedDialogue
	summary.CustomGraphics = result.CustomGraphics
	return sink, summary, nil
}
