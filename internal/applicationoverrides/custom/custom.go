// Copyright (c) 2026 Storm Dragon
// SPDX-License-Identifier: GPL-3.0-or-later

// Package custom is the adapter for user-created application profiles. It
// recognizes every screen; the shell-prompt detector ends the override.
package custom

import (
	"git.stormux.org/storm/fenrir/internal/applicationoverrides"
	"git.stormux.org/storm/fenrir/internal/command"
	"git.stormux.org/storm/fenrir/internal/config"
	"git.stormux.org/storm/fenrir/internal/presentation"
	"git.stormux.org/storm/fenrir/internal/screen"
)

type Adapter struct {
	ID string
}

// Name is the user's profile ID, which is not a translatable message.
func (a *Adapter) Name() string             { return a.ID }
func (*Adapter) Configure(*config.Settings) {}
func (*Adapter) Reset()                     {}
func (*Adapter) Close()                     {}
func (*Adapter) Observe(screen.Snapshot) applicationoverrides.Frame {
	return applicationoverrides.Frame{Recognized: true}
}
func (*Adapter) Command(command.ID) (presentation.CommandResult, bool) {
	return presentation.CommandResult{}, false
}
