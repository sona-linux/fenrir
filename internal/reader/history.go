// Copyright (c) 2026 Storm Dragon
// SPDX-License-Identifier: GPL-3.0-or-later

package reader

import (
	"strings"
	"time"

	"git.stormux.org/storm/fenrir/internal/i18n"
	"git.stormux.org/storm/fenrir/internal/presentation"
	"git.stormux.org/storm/fenrir/internal/prompt"
	"git.stormux.org/storm/fenrir/internal/screen"
)

// NoteHistory follows NoteInput for a forwarded bare Up/Down. Releases do not
// cancel it: an application can redraw after the user has released the key.
func (r *Reader) NoteHistory() { r.historyInput = true }

func (r *Reader) historyChanged(previous, next screen.Snapshot) bool {
	if !r.historyInput || r.applicationInputAt.IsZero() || time.Since(r.applicationInputAt) >= 300*time.Millisecond ||
		!previous.Active || !next.Active || previous.Terminal != next.Terminal || previous.Generation != next.Generation ||
		previous.Rows != next.Rows || previous.Cols != next.Cols || previous.Y != next.Y {
		return false
	}
	// Some dialog applications park the cursor at the bottom right instead of
	// placing it on an input field. Python excluded these from history too.
	if next.X == next.Cols-1 && next.Y == next.Rows-1 {
		return false
	}
	regions := r.regions[next.Terminal]
	if !regions.allows(next.X, next.Y, next.Cols, true, true) {
		return false
	}
	before, after := previous.Line(next.Y), next.Line(next.Y)
	for col, char := range before {
		if char != after[col] && regions.allows(col, next.Y, next.Cols, true, true) {
			return true
		}
	}
	return false
}

func historyMessage(previous, next screen.Snapshot) presentation.Message {
	before, after := previous.Text(next.Y), next.Text(next.Y)
	if prefix := prompt.ShellPrefix(before); prefix != "" && prefix == prompt.ShellPrefix(after) {
		after = strings.TrimLeft(after[len(prefix):], " \t")
	}
	if strings.TrimSpace(after) == "" {
		return presentation.Message{Text: i18n.T("blank"), Cue: presentation.Blank}
	}
	return presentation.Message{Text: after}
}
