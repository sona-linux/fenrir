// Copyright (c) 2026 Storm Dragon
// SPDX-License-Identifier: GPL-3.0-or-later

package review

import (
	"strconv"

	"git.stormux.org/storm/fenrir/internal/i18n"
)

func (r *Review) cursor_column() string {
	r.result.After.Text = r.cursor_scope() + i18n.T(" column number")
	return strconv.Itoa(r.x + 1)
}
