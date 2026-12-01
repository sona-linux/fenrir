// Copyright (c) 2026 Storm Dragon
// SPDX-License-Identifier: GPL-3.0-or-later

package review

import "git.stormux.org/storm/fenrir/internal/command"

func (r *Review) phoneticCharacter() string { return r.spellingText(command.CurrentChar, true) }
