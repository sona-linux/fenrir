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

const (
	KeyNumLock    = 69
	KeyScrollLock = 70
)

// Lock state bits use the kernel's KDGKBLED layout so console state needs no
// translation. X11 adapters convert their modifier masks to the same bits.
const (
	LockScroll uint8 = 1 << iota
	LockNum
	LockCaps
)

// LockChange is an observed lock transition caused by a lock key press.
type LockChange struct {
	Key uint16
	On  bool
}

// LockBit returns the state bit a lock key controls, or zero for other keys.
func LockBit(key uint16) uint8 {
	switch key {
	case KeyCapsLock:
		return LockCaps
	case KeyNumLock:
		return LockNum
	case KeyScrollLock:
		return LockScroll
	}
	return 0
}

// ResolveLock reports a change only when the pressed key's own lock differs
// between the state sampled before the press and the state after it. Keys
// the system consumed without toggling, such as Num Lock in application
// keypad mode, and lock changes caused by anything else are not reported.
func ResolveLock(key uint16, before, after uint8) (LockChange, bool) {
	bit := LockBit(key)
	if bit == 0 || before&bit == after&bit {
		return LockChange{}, false
	}
	return LockChange{Key: key, On: after&bit != 0}, true
}
