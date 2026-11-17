// Copyright (c) 2026 Storm Dragon
// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"strings"

	"git.stormux.org/storm/fenrir/internal/control"
)

// Runs after the command authorization and enablement gates.
func (a *application) remoteApplication(parameter string, request control.Request) {
	id := strings.ToLower(strings.TrimSpace(parameter))
	switch id {
	case "default", "networkmanager", "ninjam", "rogue", "codex":
	default:
		remoteReply(request.Reply, "APPLICATION requires one ID: default, networkmanager, ninjam, rogue, codex")
		return
	}
	if a.saver.busy || a.speechPending || a.overrideTransition {
		remoteReply(request.Reply, "Settings are busy; try again after the current operation")
		return
	}
	if a.lastTerminal == 0 || !a.lastActive {
		remoteReply(request.Reply, "No active terminal for application selection")
		return
	}
	a.selectOverrideResult(id, func(response string) { remoteReply(request.Reply, response) })
}
