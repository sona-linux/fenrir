// Copyright (c) 2026 Storm Dragon
// SPDX-License-Identifier: GPL-3.0-or-later

package review

import "git.stormux.org/storm/fenrir/internal/i18n"

func (r *Review) screenLastCharacter() string {
	r.x, r.y = r.screen.Cols-1, r.screen.Rows-1
	if r.tableMode {
		r.syncTableColumn()
	}
	return r.currentCharacter() + " " + i18n.T("last character in screen")
}
