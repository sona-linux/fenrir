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

package input

import "testing"

func TestResolveLockReportsOnlyThePressedKeysChange(t *testing.T) {
	for _, test := range []struct {
		name          string
		key           uint16
		before, after uint8
		want          LockChange
		changed       bool
	}{
		{"caps on", KeyCapsLock, 0, LockCaps, LockChange{KeyCapsLock, true}, true},
		{"caps off", KeyCapsLock, LockCaps | LockNum, LockNum, LockChange{KeyCapsLock, false}, true},
		{"num on", KeyNumLock, LockCaps, LockCaps | LockNum, LockChange{KeyNumLock, true}, true},
		{"num off", KeyNumLock, LockNum, 0, LockChange{KeyNumLock, false}, true},
		{"scroll on", KeyScrollLock, 0, LockScroll, LockChange{KeyScrollLock, true}, true},
		{"scroll off", KeyScrollLock, LockScroll, 0, LockChange{KeyScrollLock, false}, true},
		// Application keypad mode consumes Num Lock without toggling it.
		{"num unchanged", KeyNumLock, LockNum, LockNum, LockChange{}, false},
		// Another lock changing is not attributed to the pressed key.
		{"other lock changed", KeyNumLock, 0, LockCaps, LockChange{}, false},
		{"not a lock key", KeyShift, 0, LockCaps, LockChange{}, false},
	} {
		got, changed := ResolveLock(test.key, test.before, test.after)
		if got != test.want || changed != test.changed {
			t.Errorf("%s: got %+v %v, want %+v %v", test.name, got, changed, test.want, test.changed)
		}
	}
}
