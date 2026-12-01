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

// keysymNames gives Linux key codes the XKB keysym names Cthulhu uses, so
// speech interruption settings and key lists are shared between the readers.
// Codes are physical keys; printable keys use their US layout names. Keypad
// keys use their base names, as Cthulhu records them, whatever Num Lock is.
var keysymNames = map[uint16]string{
	1: "Escape", 2: "1", 3: "2", 4: "3", 5: "4", 6: "5", 7: "6", 8: "7", 9: "8", 10: "9", 11: "0",
	12: "minus", 13: "equal", 14: "BackSpace", 15: "Tab",
	16: "q", 17: "w", 18: "e", 19: "r", 20: "t", 21: "y", 22: "u", 23: "i", 24: "o", 25: "p",
	26: "bracketleft", 27: "bracketright", 28: "Return", 29: "Control_L",
	30: "a", 31: "s", 32: "d", 33: "f", 34: "g", 35: "h", 36: "j", 37: "k", 38: "l",
	39: "semicolon", 40: "apostrophe", 41: "grave", 42: "Shift_L", 43: "backslash",
	44: "z", 45: "x", 46: "c", 47: "v", 48: "b", 49: "n", 50: "m",
	51: "comma", 52: "period", 53: "slash", 54: "Shift_R", 55: "KP_Multiply", 56: "Alt_L",
	57: "space", 58: "Caps_Lock",
	59: "F1", 60: "F2", 61: "F3", 62: "F4", 63: "F5", 64: "F6", 65: "F7", 66: "F8", 67: "F9", 68: "F10",
	69: "Num_Lock", 70: "Scroll_Lock",
	71: "KP_Home", 72: "KP_Up", 73: "KP_Prior", 74: "KP_Subtract", 75: "KP_Left", 76: "KP_Begin",
	77: "KP_Right", 78: "KP_Add", 79: "KP_End", 80: "KP_Down", 81: "KP_Next", 82: "KP_Insert", 83: "KP_Delete",
	86: "less", 87: "F11", 88: "F12",
	96: "KP_Enter", 97: "Control_R", 98: "KP_Divide", 99: "Print", 100: "Alt_R",
	102: "Home", 103: "Up", 104: "Prior", 105: "Left", 106: "Right", 107: "End", 108: "Down",
	109: "Next", 110: "Insert", 111: "Delete",
	113: "XF86AudioMute", 114: "XF86AudioLowerVolume", 115: "XF86AudioRaiseVolume",
	117: "KP_Equal", 119: "Pause", 125: "Super_L", 126: "Super_R", 127: "Menu",
	163: "XF86AudioNext", 164: "XF86AudioPlay", 165: "XF86AudioPrev", 166: "XF86AudioStop",
	183: "F13", 184: "F14", 185: "F15", 186: "F16", 187: "F17", 188: "F18",
	189: "F19", 190: "F20", 191: "F21", 192: "F22", 193: "F23", 194: "F24",
}

// KeysymName returns the shared name for a physical key, or empty if the key
// has none. Unnamed keys still interrupt in All mode.
func KeysymName(code uint16) string { return keysymNames[code] }
