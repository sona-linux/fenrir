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
)

func (r *Review) followCursor() string {
	if !r.reviewing {
		return i18n.T("Not in Review Mode")
	}
	r.Resume_tracking()
	return i18n.T("Exiting Review Mode")
}

// Resume_tracking silently returns review ownership to the application cursor.
func (r *Review) Resume_tracking() {
	r.reviewing = false
	r.x, r.y = r.screen.X, r.screen.Y
}
