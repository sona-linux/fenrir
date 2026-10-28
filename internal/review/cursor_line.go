// Copyright (c) 2026 Storm Dragon
// SPDX-License-Identifier: GPL-3.0-or-later

package review

import (
	"strconv"

	"git.stormux.org/storm/fenrir/internal/i18n"
)

func (r *Review) cursor_line() string {
	r.result.After.Text = r.cursor_scope() + i18n.T(" line number")
	return strconv.Itoa(r.y + 1)
}
