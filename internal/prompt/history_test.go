// Copyright (c) 2026 Storm Dragon
// SPDX-License-Identifier: GPL-3.0-or-later

package prompt

import "testing"

func TestShellPrefixBeforeHistoryCommand(t *testing.T) {
	for _, trial := range []struct{ text, want string }{
		{"$ echo $PATH", "$"},
		{"# echo hi", "#"},
		{"Username@host:~$ echo hi", "Username@host:~$"},
		{"[Username@host ~]$ echo hi", "[Username@host ~]$"},
		{"  $ echo hi", "  $"},
		{"$", "$"},
		{"> echo hi", ">"},
		{"$\techo hi", "$"},
		{"echo $PATH # comment", ""},
		{"Username@host:~$echo $PATH # comment", ""},
		{"Username@host:~$echo hi > output", ""},
		{"/ooc # hello person1", ""},
		{"echo > output", ""},
		{"<100hp 50mp> /ooc hi", ""},
	} {
		if got := ShellPrefix(trial.text); got != trial.want {
			t.Errorf("ShellPrefix(%q) = %q, want %q", trial.text, got, trial.want)
		}
	}
}
