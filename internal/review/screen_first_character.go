// Copyright (c) 2026 Storm Dragon
// SPDX-License-Identifier: GPL-3.0-or-later

package review

import "git.stormux.org/storm/fenrir/internal/i18n"

func (r *Review) screenFirstCharacter() string {
	r.x, r.y = 0, 0
	if r.tableMode {
		r.syncTableColumn()
	}
	return r.currentCharacter() + " " + i18n.T("first character in screen")
}
