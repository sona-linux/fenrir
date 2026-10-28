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

package review

import (
	"testing"

	"git.stormux.org/storm/fenrir/internal/command"
	"git.stormux.org/storm/fenrir/internal/presentation"
	"git.stormux.org/storm/fenrir/internal/screen"
)

func TestCuesDoNotChangeWordsOrLeakToNextCommand(t *testing.T) {
	var r Review
	r.Update(screen.Snapshot{Terminal: 1, Active: true, Rows: 2, Cols: 3, Cells: []rune("abc   ")})
	result := r.Execute(command.PreviousLine)
	if text := result.Text; text != "start of screen" || result.Cue != presentation.Top {
		t.Fatal(text, result.Cue)
	}
	result = r.Execute(command.CurrentLine)
	if text := result.Text; text != "abc" || result.Cue != "" {
		t.Fatal(text, result.Cue)
	}
	result = r.Execute(command.NextLine)
	if text := result.Text; text != "blank" || result.Cue != presentation.Blank {
		t.Fatal(text, result.Cue)
	}
	result = r.Execute(command.NextLine)
	if text := result.Text; text != "end of screen" || result.Cue != presentation.Bottom {
		t.Fatal(text, result.Cue)
	}
	result = r.Execute(command.PreviousChar)
	if text := result.Text; text != "c" || result.Cue != "" || result.After.Text != "line break" || result.After.Cue != presentation.LineEnd {
		t.Fatal(text, result.Cue)
	}
}
