// Copyright (c) 2026 Storm Dragon
// SPDX-License-Identifier: GPL-3.0-or-later

package review

import (
	"strconv"

	"git.stormux.org/storm/fenrir/internal/i18n"
)

func (r *Review) cursorLine() string {
	r.result.After.Text = r.cursorScope() + i18n.T(" line number")
	return strconv.Itoa(r.y + 1)
}
