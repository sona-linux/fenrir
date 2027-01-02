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

package terminal

import "strings"

type marginState int

const (
	marginText marginState = iota
	marginEscape
	marginEscapeIntermediate
	marginSequence
	marginString
)

// Real ICH, DCH and DECSTBM parameters are a few digits. Longer ones are left
// for the emulator to handle alone.
const maxMarginParameters = 32

// marginTracker follows terminal output just closely enough to know the scroll
// region and to recognize insert and delete character. It keeps its place
// between reads, because a sequence can be split anywhere.
type marginTracker struct {
	state      marginState
	parameters []byte
	// region holds the parameters of the last DECSTBM, or nothing when the
	// whole screen scrolls.
	region string
}

// next consumes one byte. When that byte completes an insert or delete
// character sequence while a region is set, it returns the whole sequence.
func (m *marginTracker) next(value byte) string {
	switch value {
	case 0x1b:
		m.state = marginEscape
		return ""
	case 0x18, 0x1a: // CAN and SUB abandon any sequence.
		m.state = marginText
		return ""
	}
	switch m.state {
	case marginEscape, marginEscapeIntermediate:
		m.escape(value)
	case marginString:
		if value == 0x07 {
			m.state = marginText
		}
	case marginSequence:
		if value < 0x20 || value == 0x7f {
			return "" // Controls act without ending the sequence.
		}
		if value < 0x40 {
			if len(m.parameters) <= maxMarginParameters {
				m.parameters = append(m.parameters, value)
			}
			return ""
		}
		m.state = marginText
		return m.sequence(value)
	}
	return ""
}

func (m *marginTracker) escape(value byte) {
	switch {
	case value < 0x20 || value == 0x7f:
		return
	case value < 0x30:
		m.state = marginEscapeIntermediate
		return
	case m.state == marginEscapeIntermediate:
		m.state = marginText
		return
	}
	m.state = marginText
	switch value {
	case '[':
		m.state = marginSequence
		m.parameters = m.parameters[:0]
	case ']', 'P', 'X', '^', '_':
		m.state = marginString
	case 'c': // Full reset.
		m.region = ""
	}
}

func (m *marginTracker) sequence(final byte) string {
	parameters := string(m.parameters)
	if final == 'p' && parameters == "!" { // Soft reset.
		m.region = ""
		return ""
	}
	// Private markers and intermediates make other commands of these letters.
	if len(parameters) > maxMarginParameters || strings.Trim(parameters, "0123456789;") != "" {
		return ""
	}
	switch final {
	case 'r':
		m.region = parameters
	case '@', 'P':
		if m.region != "" {
			return "\x1b[" + parameters + string(final)
		}
	}
	return ""
}
