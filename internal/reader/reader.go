// Fenrir console screen reader.
// Copyright (c) 2026 Storm Dragon
// SPDX-License-Identifier: GPL-3.0-or-later
//
// This program is free software: you can redistribute it and/or modify it
// under the terms of the GNU General Public License as published by the Free
// Software Foundation, either version 3 of the License, or (at your option)
// any later version.
//
// This program is distributed in the hope that it will be useful, but WITHOUT
// ANY WARRANTY; without even the implied warranty of MERCHANTABILITY or
// FITNESS FOR A PARTICULAR PURPOSE. See the GNU General Public License for
// more details.
//
// You should have received a copy of the GNU General Public License along with
// this program. If not, see <https://www.gnu.org/licenses/gpl-3.0.html>.

// Package reader produces automatic output and dispatches review commands.
package reader

import (
	"slices"
	"strconv"
	"time"

	"git.stormux.org/storm/fenrir/internal/applicationoverrides"
	"git.stormux.org/storm/fenrir/internal/command"
	"git.stormux.org/storm/fenrir/internal/diagnostic"
	"git.stormux.org/storm/fenrir/internal/i18n"
	"git.stormux.org/storm/fenrir/internal/presentation"
	"git.stormux.org/storm/fenrir/internal/progress"
	"git.stormux.org/storm/fenrir/internal/review"
	"git.stormux.org/storm/fenrir/internal/screen"
)

type Reader struct {
	progress                                 progress.Monitor
	progressEnabled                          bool
	progressDeletionAt                       time.Time
	screen                                   screen.Snapshot
	regions                                  map[int]*terminalRegions
	regionRevision                           uint64
	review                                   review.Review
	automatic                                bool
	cursorEcho                               bool
	trackingMode                             string
	keepReviewOnCursorChange                 bool
	characterEcho, wordEcho, echoOnCapsLock  bool
	inputCount                               int
	inputBoundary                            bool
	completedWords                           []string
	lastCompletedWord                        string
	inputAt                                  time.Time
	applicationInputAt                       time.Time
	historyInput                             bool
	applicationActivity                      bool
	applicationActivityAt                    time.Time
	attributeConfigured, attributeResumeMode string
	attributeMode, attributeFormat           string
	lastAttribute                            screen.Attribute
	attributeKnown                           bool
	indentationMode                          string
	lastIndent                               int
	indentKnown                              bool
}

func New() *Reader {
	r := &Reader{automatic: true, cursorEcho: true, characterEcho: true, trackingMode: "cursor"}
	r.ConfigureAttributes("none", presentation.DefaultAttributeFormat)
	return r
}

func (r *Reader) Configure(automatic, cursorEcho bool) {
	r.automatic, r.cursorEcho = automatic, cursorEcho
}

func (r *Reader) ConfigureTracking(mode string) {
	r.trackingMode = mode
	r.review.SetTableMode(mode == "table")
}

func (r *Reader) TrackingMode() string   { return r.trackingMode }
func (r *Reader) AutomaticReading() bool { return r.automatic }

func (r *Reader) ConfigureReview(lineBreak, endOfScreen, leaveOnCursorChange, leaveOnScreenChange bool) {
	r.review.Configure(lineBreak, endOfScreen, leaveOnScreenChange)
	r.keepReviewOnCursorChange = !leaveOnCursorChange
}
func (r *Reader) SetMark() presentation.Message          { return r.review.SetMark() }
func (r *Reader) ClearMarks()                            { r.review.ClearMarks() }
func (r *Reader) MarkedText(copying bool) (string, bool) { return r.review.MarkedText(copying) }

func (r *Reader) Update(next screen.Snapshot) []presentation.Message {
	return r.UpdateApplication(next, applicationoverrides.Frame{})
}

func (r *Reader) UpdateApplication(next screen.Snapshot, frame applicationoverrides.Frame) (output []presentation.Message) {
	r.completedWords = nil
	previous := r.screen
	history := !frame.OwnsPresentation && r.historyChanged(previous, next)
	r.applicationActivity = next.Active && frame.Recognized && frame.OwnsPresentation && frame.Activity && r.progressEnabled
	// Python runs cursor-change commands only after recent direct application
	// input (300 ms). Reader commands and passive output must preserve review.
	if !r.keepReviewOnCursorChange && r.review.Active() && !r.applicationInputAt.IsZero() && time.Since(r.applicationInputAt) < 300*time.Millisecond &&
		previous.Active && next.Active && previous.Terminal == next.Terminal && previous.Generation == next.Generation &&
		previous.Rows == next.Rows && previous.Cols == next.Cols && (previous.X != next.X || previous.Y != next.Y || history || frame.Recognized && frame.FocusChanged) {
		r.review.ResumeTracking()
	}
	switched := r.review.Update(next)
	if history || switched || !next.Active || previous.Y != next.Y || frame.OwnsPresentation {
		r.historyInput = false
	}
	r.screen = next
	path := "screen-changes"
	if diagnostic.Enabled() {
		pendingInput := r.inputCount
		defer func() { r.traceUpdate(previous, next, switched, pendingInput, path, output) }()
	}
	if frame.Recognized && frame.OwnsPresentation {
		path = "application"
		defer func() {
			if !next.Active || !r.automatic {
				return
			}
			if !r.review.Active() {
				output = append(output, frame.Focus...)
			}
			output = append(output, frame.Updates...)
		}()
	}
	defer func() {
		if frame.OwnsPresentation {
			return
		}
		if message := r.automaticAttributes(previous, next, switched); message != nil {
			output = append([]presentation.Message{*message}, output...)
		}
		if message := r.automaticIndentation(previous, next, switched); message != nil {
			output = append([]presentation.Message{*message}, output...)
		}
	}()
	if switched || !next.Active {
		r.lastCompletedWord = ""
		r.inputCount = 0
		r.inputBoundary = false
		r.applicationInputAt = time.Time{}
		r.progressDeletionAt = time.Time{}
	}
	if !next.Active {
		r.progress.Reset()
		path = "inactive"
		return nil
	}
	if switched {
		r.progress.Reset()
		path = "session-change"
		if !r.automatic {
			path = "automatic-disabled"
			return nil
		}
		if frame.OwnsPresentation {
			return nil
		}
		output := []presentation.Message{{Text: i18n.Format("screen {0}", strconv.Itoa(next.Terminal)), Cue: presentation.TTYChanged}}
		if r.regionState().allows(next.X, next.Y, next.Cols, true, true) {
			output = append(output, presentation.LineMessage(r.AutomaticSnapshot(), next.Y))
		}
		return output
	}
	regions := r.regionState()
	typingPrevious := regions.filteredSnapshot(previous, false, true)
	typingNext := regions.filteredSnapshot(next, false, true)
	if frame.OwnsPresentation {
		if frame.Input == nil {
			r.inputCount = 0
		} else {
			typingPrevious = inputSnapshot(typingPrevious, *frame.Input)
			typingNext = inputSnapshot(typingNext, *frame.Input)
		}
	}
	cursorInput := r.inputCount == 0
	if echo, matched := r.typingEcho(typingPrevious, typingNext); matched {
		r.progress.Reset()
		if !frame.OwnsPresentation && r.progressEnabled && regions.hasLive() {
			// Typing can update a ruler/progress region in the same snapshot.
			// Inspect only live regions here, so typed percentages elsewhere
			// cannot become progress cues, even on the same physical row.
			r.progress.Update(regions.liveSnapshot(previous), regions.liveSnapshot(next), -1)
		}
		path = "typing-echo"
		return echo
	}
	deleted := r.matchDeletion(previous, next)
	if frame.OwnsPresentation && frame.Input == nil {
		deleted = nil
	}
	if frame.OwnsPresentation {
		r.progress.Reset()
	}
	if !frame.OwnsPresentation && r.progressEnabled {
		deletionRow := -1
		if len(deleted) > 0 || history {
			deletionRow = next.Y
		}
		r.progress.Update(regions.progressSnapshot(previous), regions.progressSnapshot(next), deletionRow)
	}
	if len(deleted) > 0 {
		path = "deletion-echo"
		if !r.automatic || frame.OwnsPresentation {
			return deletionEcho(deleted)
		}
		// Read other output once, without diffing the edited row as passive
		// output or losing deletion feedback to a simultaneous status redraw.
		before := regions.filteredSnapshot(previous, true, true)
		after := r.AutomaticSnapshot()
		before.Cells = slices.Clone(before.Cells)
		copy(before.Line(next.Y), after.Line(next.Y))
		return append(changes(before, after, false), deletionEcho(deleted)...)
	}
	if !r.automatic {
		path = "automatic-disabled"
		return nil
	}
	if frame.OwnsPresentation {
		if frame.InputCursor && frame.Input != nil && r.cursorEcho && !r.review.Active() &&
			!r.applicationInputAt.IsZero() && time.Since(r.applicationInputAt) < 300*time.Millisecond &&
			frame.Input.Contains(previous.X, previous.Y, next.Cols) && frame.Input.Contains(next.X, next.Y, next.Cols) &&
			regions.allows(next.X, next.Y, next.Cols, true, true) {
			return inputCursorFeedback(typingPrevious, typingNext)
		}
		return nil
	}
	readingPrevious := regions.filteredSnapshot(previous, true, true)
	readingNext := r.AutomaticSnapshot()
	if history && r.trackingMode == "cursor" && r.cursorEcho && !r.review.Active() && regions.allows(next.X, next.Y, next.Cols, true, true) {
		path = "history"
		message := historyMessage(readingPrevious, readingNext)
		// Exclude only the recalled row from ordinary diff speech. Concurrent
		// game messages and status changes must still be announced once.
		return append(changesExceptRow(readingPrevious, readingNext, false, next.Y), message)
	}
	if r.trackingMode == "highlight" && !r.review.Active() {
		if output := highlights(readingPrevious, readingNext); len(output) > 0 {
			path = "highlight"
			return output
		}
	}
	if cursorInput && r.trackingMode == "cursor" && r.cursorEcho && !r.review.Active() {
		if feedback := r.directCursorFeedback(previous, next); len(feedback) > 0 {
			path = "cursor-feedback"
			return append(changes(readingPrevious, readingNext, false), feedback...)
		}
	}
	return changes(readingPrevious, readingNext, r.trackingMode == "cursor" && r.cursorEcho && !r.review.Active() && regions.allows(next.X, next.Y, next.Cols, true, true))
}

// Command returns the complete feedback for one action, without retaining
// presentation state for callers to retrieve after dispatch.
func (r *Reader) Command(id command.ID) presentation.CommandResult {
	r.historyInput = false
	r.applicationInputAt = time.Time{}
	r.progressDeletionAt = time.Time{}
	if result, handled := r.regionCommand(id); handled {
		return result
	}
	switch id {
	case command.ToggleAttributes:
		return presentation.CommandResult{Text: r.toggleAttributes()}
	case command.ToggleTracking:
		switch r.trackingMode {
		case "cursor":
			r.ConfigureTracking("table")
			return presentation.CommandResult{Text: i18n.T("table mode")}
		case "table":
			r.ConfigureTracking("highlight")
			return presentation.CommandResult{Text: i18n.T("highlight tracking")}
		default:
			r.ConfigureTracking("cursor")
			return presentation.CommandResult{Text: i18n.T("cursor tracking")}
		}
	case command.AutoRead:
		r.automatic = !r.automatic
		if r.automatic {
			return presentation.CommandResult{Text: i18n.T("autoread enabled")}
		}
		return presentation.CommandResult{Text: i18n.T("autoread disabled")}
	case command.Unbound:
		return presentation.CommandResult{Text: i18n.T("unbound"), Cue: presentation.Error}
	}
	beforeAttribute, beforeKnown := r.review.Attribute()
	previousRow := r.review.Row()
	result := r.review.Execute(id)
	afterAttribute, afterKnown := r.review.Attribute()
	result.Attributes = r.attributeFeedback(id != command.AttributeCursor && beforeKnown && afterKnown && beforeAttribute != afterAttribute)
	result.Indentation = r.indentationFeedback(r.review.Row() != previousRow)
	return result
}
