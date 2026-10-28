// Copyright (c) 2026 Storm Dragon
// SPDX-License-Identifier: GPL-3.0-or-later

package review

import "git.stormux.org/storm/fenrir/internal/i18n"

func (r *Review) screen_first_character() string {
	r.x, r.y = 0, 0
	if r.tableMode {
		r.sync_table_column()
	}
	return r.currentCharacter() + " " + i18n.T("first character in screen")
}
