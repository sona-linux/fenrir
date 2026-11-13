// Copyright (c) 2026 Storm Dragon
// SPDX-License-Identifier: GPL-3.0-or-later

package presentation

import (
	"unicode"

	"git.stormux.org/storm/screenreader-common/phonetic"
)

// Phonetic_letter matches the shared spelling alphabet with Fenrir capitalization.
// Other runes use the active punctuation profile's character naming instead.
func Phonetic_letter(char rune) string {
	word := phonetic.Letter(char)
	if word == "" {
		return ""
	}
	if unicode.IsUpper(char) {
		word = string(unicode.ToUpper(rune(word[0]))) + word[1:]
	}
	return word
}
