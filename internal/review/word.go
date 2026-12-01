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
	"git.stormux.org/storm/fenrir/internal/i18n"
	"unicode"

	"git.stormux.org/storm/fenrir/internal/presentation"
)

// wordStart selects the containing word, or searches backward through whitespace.
// Coordinates are screen cells, so Unicode never becomes a byte offset.
func (r *Review) wordStart(position int) (int, bool) {
	s := r.screen
	for position >= 0 && unicode.IsSpace(s.Cells[position]) {
		position--
	}
	if position < 0 {
		return 0, false
	}
	for position%s.Cols > 0 && !unicode.IsSpace(s.Cells[position-1]) {
		position--
	}
	return position, true
}

func (r *Review) wordAt(position int) string {
	s := r.screen
	line := s.Line(position / s.Cols)
	start, end := position%s.Cols, position%s.Cols
	for end < len(line) && !unicode.IsSpace(line[end]) {
		end++
	}
	return string(line[start:end])
}

func (r *Review) screenBlank() bool {
	for _, char := range r.screen.Cells {
		if !unicode.IsSpace(char) {
			return false
		}
	}
	return true
}

func (r *Review) blankWord() string {
	r.result.Cue = presentation.Blank
	return i18n.T("blank")
}

func (r *Review) word() string {
	if r.screenBlank() {
		return r.blankWord()
	}
	start, ok := r.wordStart(r.y*r.screen.Cols + r.x)
	if !ok {
		return r.screenBoundary(false)
	}
	return r.selectWord(start)
}

// rawWord shares selection with spelling without moving the review cursor.
func (r *Review) rawWord() string {
	start, ok := r.wordStart(r.y*r.screen.Cols + r.x)
	if !ok {
		return ""
	}
	return r.wordAt(start)
}

func (r *Review) selectWord(position int) string {
	if r.y != position/r.screen.Cols {
		r.lineBreak()
	}
	r.x, r.y = position%r.screen.Cols, position/r.screen.Cols
	return r.wordAt(position)
}

func (r *Review) moveWord(forward bool) string {
	if r.screenBlank() {
		return r.blankWord()
	}
	s := r.screen
	position := r.y*s.Cols + r.x
	if !forward {
		start, ok := r.wordStart(position)
		if !ok {
			return r.screenBoundary(false)
		}
		previous, ok := r.wordStart(start - 1)
		if !ok {
			return r.screenBoundary(false)
		}
		return r.selectWord(previous)
	}
	for target := position + 1; target < s.Rows*s.Cols; target++ {
		if !unicode.IsSpace(s.Cells[target]) && (target%s.Cols == 0 || unicode.IsSpace(s.Cells[target-1])) {
			return r.selectWord(target)
		}
	}
	return r.screenBoundary(true)
}
