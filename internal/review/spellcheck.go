// Copyright (c) 2026 Storm Dragon
// SPDX-License-Identifier: GPL-3.0-or-later

package review

func (r *Review) Spellcheck_word() string {
	if !r.ready || r.screen.Cols <= 0 || len(r.screen.Cells) == 0 {
		return ""
	}
	return r.raw_word()
}
