// Copyright (c) 2026 Storm Dragon
// SPDX-License-Identifier: GPL-3.0-or-later

package review

import "git.stormux.org/storm/fenrir/internal/command"

func (r *Review) phonetic_character() string { return r.spelling_text(command.CurrentChar, true) }
