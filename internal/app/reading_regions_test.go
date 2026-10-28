// Copyright (c) 2026 Storm Dragon
// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"context"
	"os"
	"strings"
	"testing"

	"git.stormux.org/storm/fenrir/internal/command"
	"git.stormux.org/storm/fenrir/internal/config"
	"git.stormux.org/storm/fenrir/internal/control"
	"git.stormux.org/storm/fenrir/internal/input"
)

func TestLiveRegionCannotRestoreSpeechOrReplayAnOldPromptWhenCleared(t *testing.T) {
	settings := config.Defaults()
	settings.Presentation.Sound.Enabled = false
	source := &fakeSource{snapshot: prompt_snapshot("compose", "status")}
	voice := &fakeVoice{}
	a, err := new_application(context.Background(), source, &fakeKeys{}, voice, RunOptions{Settings: settings})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.ui.close)
	if err := a.read_screen(); err != nil {
		t.Fatal(err)
	}
	a.handle_command(command.CurrentLine)
	a.handle_command(command.SetMark)
	a.handle_command(command.SetLiveRegion)
	a.handle_input(input.Decision{Command: command.TempDisableSpeech, Interrupt: true})
	voice.messages = nil
	source.snapshot = prompt_snapshot("compose", "Worked for 19s • 7:46 PM")
	if err := a.read_screen(); err != nil {
		t.Fatal(err)
	}
	if !a.temporarySilence || len(voice.messages) != 0 {
		t.Fatal("ignored completion restored speech", a.temporarySilence, voice.messages)
	}
	a.handle_command(command.ClearLiveRegions)
	if err := a.read_screen(); err != nil {
		t.Fatal(err)
	}
	if !a.temporarySilence || len(voice.messages) != 0 {
		t.Fatal("clearing replayed excluded completion", a.temporarySilence, voice.messages)
	}
	source.snapshot = prompt_snapshot("compose", "Password:")
	if err := a.read_screen(); err != nil {
		t.Fatal(err)
	}
	if a.temporarySilence || !strings.Contains(strings.Join(voice.messages, " "), "Speech restored") {
		t.Fatal("new allowed prompt failed to restore", voice.messages)
	}
}

func TestRemoteWindowValidationAuthorizationAndSectionGates(t *testing.T) {
	for _, section := range []string{"COMMAND", "SETTING"} {
		t.Run(section, func(t *testing.T) {
			settings := config.Defaults()
			source := &fakeSource{snapshot: prompt_snapshot("outer", "IN allowed OUT")}
			a, err := new_application(context.Background(), source, &fakeKeys{}, &fakeVoice{}, RunOptions{Settings: settings, TerminalMode: true})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(a.ui.close)
			if err := a.read_screen(); err != nil {
				t.Fatal(err)
			}
			request := func(uid int, text string) string {
				t.Helper()
				reply := make(chan string, 1)
				a.remote_request(control.Request{UID: uid, Text: section + " " + text, Reply: reply})
				return <-reply
			}
			if reply := request(os.Geteuid(), "WINDOW 9 1 3 1"); reply != "" || a.engine.Automatic_snapshot().Text(1) != "   allowed" {
				t.Fatal("valid reversed window", reply, a.engine.Automatic_snapshot().Text(1))
			}
			for _, text := range []string{"WINDOW", "WINDOW 0 0 1", "WINDOW 0 0 1 1 extra", "WINDOW -1 0 1 1", "WINDOW 0 0 9999999999999999999999 1", "WINDOW 0 0 80 1", "WINDOW 0 0 1 2", "WINDOW 0 x 1 1", "RESETWINDOW 1"} {
				revision := a.engine.Region_revision()
				if reply := request(os.Geteuid(), text); reply == "" || a.engine.Region_revision() != revision {
					t.Fatal("invalid request changed window", text, reply)
				}
			}
			revision := a.engine.Region_revision()
			if reply := request(os.Geteuid()+1, "RESETWINDOW"); reply == "" || a.engine.Region_revision() != revision {
				t.Fatal("unauthorized reset", reply)
			}
			if section == "COMMAND" {
				a.settings.live.Remote.EnableCommandRemote = false
			} else {
				a.settings.live.Remote.EnableSettingsRemote = false
			}
			if reply := request(os.Geteuid(), "RESETWINDOW"); reply == "" || a.engine.Region_revision() != revision {
				t.Fatal("disabled remote gate bypassed", reply)
			}
			a.settings.live.Remote = settings.Remote
			if reply := request(os.Geteuid(), "RESETWINDOW"); reply != "" || a.engine.Automatic_snapshot().Text(1) != "IN allowed OUT" {
				t.Fatal("window reset", reply)
			}
		})
	}
}
