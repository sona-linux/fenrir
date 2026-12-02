// Copyright (c) 2026 Storm Dragon
// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"strings"

	"git.stormux.org/storm/fenrir/internal/control"
)

func shellQuote(text string) string {
	return "'" + strings.ReplaceAll(text, "'", "'\"'\"'") + "'"
}

// The last simple command receives the arguments following the alias. Keep the
// optional reader request in an OR list so errexit cannot prevent the launch.
func applicationAlias(id, socketPath string) string {
	program := ""
	switch id {
	case "networkmanager":
		program = "nmtui"
	case "ninjam":
		program = "cninjam"
	case "default", "":
		return ""
	default:
		// Rogue, Codex and user profiles are named after their programs.
		program = id
	}
	if socketPath == "" {
		socketPath = control.MainSocket
	}
	body := "(echo " + shellQuote("command application "+id) + " | socat -T 2 - " + shellQuote("UNIX-CLIENT:"+socketPath) + ") || :; command " + program
	return "alias " + program + "=" + shellQuote(body)
}
