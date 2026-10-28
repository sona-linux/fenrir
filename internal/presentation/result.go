// Copyright (c) 2026 Storm Dragon
// SPDX-License-Identifier: GPL-3.0-or-later

package presentation

// CommandResult contains all feedback from one reader or review command.
// Present Attributes and Indentation before the main text, spelling or character,
// then After. Results remain valid when subsequent commands or updates run.
type CommandResult struct {
	Text        string
	Cue         Cue
	Character   *rune
	Spelling    *Spelling
	Attributes  *Message
	Indentation *Message
	After       Message
}
