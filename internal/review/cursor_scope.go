// Copyright (c) 2026 Storm Dragon
// SPDX-License-Identifier: GPL-3.0-or-later

package review

import "git.stormux.org/storm/fenrir/internal/i18n"

func (r *Review) cursor_scope() string {
	if r.reviewing {
		return i18n.T(" review cursor ")
	}
	return i18n.T(" text cursor ")
}
