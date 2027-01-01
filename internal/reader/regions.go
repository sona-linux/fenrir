// Copyright (c) 2026 Storm Dragon
// SPDX-License-Identifier: GPL-3.0-or-later

package reader

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"git.stormux.org/storm/fenrir/internal/command"
	"git.stormux.org/storm/fenrir/internal/i18n"
	"git.stormux.org/storm/fenrir/internal/presentation"
	"git.stormux.org/storm/fenrir/internal/screen"
)

type terminalRegions struct {
	window *screen.Region
	live   [10]*screen.Region
}

var readLiveRegions = [...]command.ID{
	command.ReadLiveRegion1, command.ReadLiveRegion2, command.ReadLiveRegion3,
	command.ReadLiveRegion4, command.ReadLiveRegion5, command.ReadLiveRegion6,
	command.ReadLiveRegion7, command.ReadLiveRegion8, command.ReadLiveRegion9, command.ReadLiveRegion10,
}

var clearLiveRegions = [...]command.ID{
	command.ClearLiveRegion1, command.ClearLiveRegion2, command.ClearLiveRegion3,
	command.ClearLiveRegion4, command.ClearLiveRegion5, command.ClearLiveRegion6,
	command.ClearLiveRegion7, command.ClearLiveRegion8, command.ClearLiveRegion9, command.ClearLiveRegion10,
}

func (r *Reader) regionState() *terminalRegions { return r.regions[r.screen.Terminal] }

func (r *Reader) ensureRegions() *terminalRegions {
	if r.regions == nil {
		r.regions = make(map[int]*terminalRegions)
	}
	if r.regionState() == nil {
		r.regions[r.screen.Terminal] = &terminalRegions{}
	}
	return r.regionState()
}

func (s *terminalRegions) hasLive() bool {
	if s != nil {
		for _, region := range s.live {
			if region != nil {
				return true
			}
		}
	}
	return false
}

func (s *terminalRegions) allows(x, y, cols int, window, live bool) bool {
	if s == nil {
		return true
	}
	if window && s.window != nil && !s.window.Contains(x, y, cols) {
		return false
	}
	if live {
		for _, region := range s.live {
			if region != nil && region.Contains(x, y, cols) {
				return false
			}
		}
	}
	return true
}

// filteredSnapshot never alters the source snapshot. Masking before diffing
// keeps excluded churn out of typing/scroll classification, rather than trying
// to remove strings from an already flattened presentation.
func (s *terminalRegions) filteredSnapshot(snapshot screen.Snapshot, window, live bool) screen.Snapshot {
	if s == nil || (!window || s.window == nil) && (!live || !s.hasLive()) {
		return snapshot
	}
	snapshot.Cells = slices.Clone(snapshot.Cells)
	snapshot.Attributes = slices.Clone(snapshot.Attributes)
	for row := range snapshot.Rows {
		for col := range snapshot.Cols {
			if s.allows(col, row, snapshot.Cols, window, live) {
				continue
			}
			index := row*snapshot.Cols + col
			snapshot.Cells[index] = ' '
			if len(snapshot.Attributes) == len(snapshot.Cells) {
				snapshot.Attributes[index] = screen.Attribute{}
			}
		}
	}
	return snapshot
}

// AutomaticSnapshot is also used by prompt restoration: an excluded update
// must not restore speech or bypass the automatic-reading filter.
func (r *Reader) AutomaticSnapshot() screen.Snapshot {
	return r.regionState().filteredSnapshot(r.screen, true, true)
}

func (r *Reader) RegionRevision() uint64 { return r.regionRevision }

// CaptureReadingRegions returns an independent snapshot for a profile save.
// Nil represents a terminal with no reading window or live regions.
func (r *Reader) CaptureReadingRegions(terminal int) *screen.ReadingRegions {
	state := r.regions[terminal]
	if state == nil || state.window == nil && !state.hasLive() {
		return nil
	}
	state = cloneRegions(state)
	result := &screen.ReadingRegions{Window: state.window, Live: make(map[string]screen.Region)}
	for slot, region := range state.live {
		if region != nil {
			result.Live[strconv.Itoa(slot+1)] = *region
		}
	}
	return result
}

// RestoreReadingRegions installs validated profile coordinates. Coordinates
// outside the current screen remain saved and are clipped during reading.
func (r *Reader) RestoreReadingRegions(terminal int, regions *screen.ReadingRegions) error {
	if err := regions.Validate(); err != nil {
		return err
	}
	state := &terminalRegions{}
	if regions != nil {
		state.window = regions.Window
		for slot, region := range regions.Live {
			number, _ := strconv.Atoi(slot) // Validate established canonical slot numbers.
			state.live[number-1] = &region
		}
	}
	if r.regions == nil {
		r.regions = make(map[int]*terminalRegions)
	}
	r.regions[terminal] = cloneRegions(state)
	r.resetRegionFeedback()
	return nil
}

// liveSnapshot retains only live-region cells for progress detection alongside
// a confirmed typing edit. Unlike automatic speech, progress may inspect them.
func (s *terminalRegions) liveSnapshot(snapshot screen.Snapshot) screen.Snapshot {
	snapshot.Cells = slices.Clone(snapshot.Cells)
	for row := range snapshot.Rows {
		for col := range snapshot.Cols {
			if s.allows(col, row, snapshot.Cols, false, true) {
				snapshot.Cells[row*snapshot.Cols+col] = ' '
			}
		}
	}
	return snapshot
}

// An explicit live region remains eligible for progress even when it lies
// outside a reading window. The window otherwise excludes outside progress.
func (s *terminalRegions) progressSnapshot(snapshot screen.Snapshot) screen.Snapshot {
	if s == nil || s.window == nil {
		return snapshot
	}
	snapshot.Cells = slices.Clone(snapshot.Cells)
	for row := range snapshot.Rows {
		for col := range snapshot.Cols {
			if !s.window.Contains(col, row, snapshot.Cols) && s.allows(col, row, snapshot.Cols, false, true) {
				snapshot.Cells[row*snapshot.Cols+col] = ' '
			}
		}
	}
	return snapshot
}

func (r *Reader) resetRegionFeedback() {
	r.historyInput = false
	r.regionRevision++
	r.progress.Reset()
	r.inputCount, r.inputBoundary = 0, false
	r.lastCompletedWord = ""
	r.attributeKnown, r.indentKnown = false, false
}

// SetWindow is shared by marked keyboard commands and validated remote
// coordinates. Regions belong to the terminal, never a guessed process name.
func (r *Reader) SetWindow(x1, y1, x2, y2 int) error {
	if !r.screen.Active || min(x1, x2, y1, y2) < 0 || max(x1, x2) >= r.screen.Cols || max(y1, y2) >= r.screen.Rows {
		return fmt.Errorf("Window coordinates must be inside the active screen")
	}
	r.ensureRegions().window = &screen.Region{Left: min(x1, x2), Top: min(y1, y2), Right: max(x1, x2), Bottom: max(y1, y2)}
	r.resetRegionFeedback()
	return nil
}

func (r *Reader) ClearWindow() {
	if state := r.regionState(); state != nil {
		state.window = nil
	}
	r.resetRegionFeedback()
}

func (r *Reader) regionCommand(id command.ID) (presentation.CommandResult, bool) {
	readSlot, clearSlot := slices.Index(readLiveRegions[:], id), slices.Index(clearLiveRegions[:], id)
	known := readSlot >= 0 || clearSlot >= 0 || id == command.SetWindow || id == command.ClearWindow || id == command.SetLiveRegion ||
		id == command.ListReadingRegions || id == command.ClearLiveRegions || id == command.ClearReadingRegions
	if !known {
		return presentation.CommandResult{}, false
	}
	result := presentation.CommandResult{}
	if !r.screen.Active {
		return presentation.CommandResult{Text: i18n.T("no text console"), Cue: presentation.Error}, true
	}
	state := r.regionState()
	switch {
	case readSlot >= 0 || clearSlot >= 0:
		slot := max(readSlot, clearSlot)
		number := strconv.Itoa(slot + 1)
		if state == nil || state.live[slot] == nil {
			result.Text = i18n.Format("Live region {0} not set", number)
		} else if clearSlot >= 0 {
			state.live[slot] = nil
			r.resetRegionFeedback()
			result.Text = i18n.Format("Live region {0} cleared", number)
		} else {
			result.Text = state.live[slot].Text(r.screen)
			if state.live[slot].Left >= r.screen.Cols || state.live[slot].Top >= r.screen.Rows {
				result.Text = i18n.Format("Live region {0} outside screen", number)
			} else if strings.TrimSpace(result.Text) == "" {
				result.Text = i18n.T("blank")
			}
		}
	case id == command.SetLiveRegion:
		region, ok := r.review.MarkedRegion(true)
		if !ok {
			result.Text = i18n.T("One or two marks are needed")
			break
		}
		state = r.ensureRegions()
		slot := slices.Index(state.live[:], nil)
		if slot < 0 {
			result.Text = i18n.T("All 10 live regions are set")
			break
		}
		state.live[slot] = &region
		r.review.ClearMarks()
		r.resetRegionFeedback()
		result.Text = i18n.Format("Live region {0} set", strconv.Itoa(slot+1))
	case id == command.SetWindow:
		region, ok := r.review.MarkedRegion(false)
		if !ok {
			result.Text = i18n.T("Set window begin and end marks")
			break
		}
		r.ensureRegions().window = &region
		r.review.ClearMarks()
		r.resetRegionFeedback()
		result.Text = i18n.Format("Window Mode on for terminal {0}", strconv.Itoa(r.screen.Terminal))
	case id == command.ClearWindow:
		if state == nil || state.window == nil {
			result.Text = i18n.T("Not in window Mode")
		} else {
			r.ClearWindow()
			result.Text = i18n.Format("Window Mode off for terminal {0}", strconv.Itoa(r.screen.Terminal))
		}
	case id == command.ClearLiveRegions:
		if state != nil {
			state.live = [10]*screen.Region{}
		}
		r.resetRegionFeedback()
		result.Text = i18n.T("Live regions cleared")
	case id == command.ClearReadingRegions:
		delete(r.regions, r.screen.Terminal)
		r.resetRegionFeedback()
		result.Text = i18n.T("Reading regions cleared")
	case id == command.ListReadingRegions:
		var entries []string
		if state != nil {
			if state.window != nil {
				entries = append(entries, i18n.Format("Reading window: {0}", regionDescription(*state.window)))
			}
			for slot, region := range state.live {
				if region != nil {
					entries = append(entries, i18n.Format("Live region {0}: {1}", strconv.Itoa(slot+1), regionDescription(*region)))
				}
			}
		}
		result.Text = strings.Join(entries, ". ")
		if len(entries) == 0 {
			result.Text = i18n.T("No reading regions set")
		}
	}
	return result, true
}

func regionDescription(region screen.Region) string {
	if region.ToLineEnd {
		return i18n.Format("row {0}, column {1} to end of line", strconv.Itoa(region.Top+1), strconv.Itoa(region.Left+1))
	}
	return i18n.Format("row {0}, column {1} to row {2}, column {3}", strconv.Itoa(region.Top+1), strconv.Itoa(region.Left+1), strconv.Itoa(region.Bottom+1), strconv.Itoa(region.Right+1))
}
