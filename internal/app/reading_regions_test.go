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
	source := &fakeSource{snapshot: promptSnapshot("compose", "status")}
	voice := &fakeVoice{}
	a, err := newApplication(context.Background(), source, &fakeKeys{}, voice, RunOptions{Settings: settings})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.ui.close)
	if err := a.readScreen(); err != nil {
		t.Fatal(err)
	}
	a.handleCommand(command.CurrentLine)
	a.handleCommand(command.SetMark)
	a.handleCommand(command.SetLiveRegion)
	a.handleInput(input.Decision{Command: command.TempDisableSpeech, Interrupt: true})
	voice.messages = nil
	source.snapshot = promptSnapshot("compose", "Worked for 19s • 7:46 PM")
	if err := a.readScreen(); err != nil {
		t.Fatal(err)
	}
	if !a.temporarySilence || len(voice.messages) != 0 {
		t.Fatal("ignored completion restored speech", a.temporarySilence, voice.messages)
	}
	a.handleCommand(command.ClearLiveRegions)
	if err := a.readScreen(); err != nil {
		t.Fatal(err)
	}
	if !a.temporarySilence || len(voice.messages) != 0 {
		t.Fatal("clearing replayed excluded completion", a.temporarySilence, voice.messages)
	}
	source.snapshot = promptSnapshot("compose", "Password:")
	if err := a.readScreen(); err != nil {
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
			source := &fakeSource{snapshot: promptSnapshot("outer", "IN allowed OUT")}
			a, err := newApplication(context.Background(), source, &fakeKeys{}, &fakeVoice{}, RunOptions{Settings: settings, TerminalMode: true})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(a.ui.close)
			if err := a.readScreen(); err != nil {
				t.Fatal(err)
			}
			request := func(uid int, text string) string {
				t.Helper()
				reply := make(chan string, 1)
				a.remoteRequest(control.Request{UID: uid, Text: section + " " + text, Reply: reply})
				return <-reply
			}
			if reply := request(os.Geteuid(), "WINDOW 9 1 3 1"); reply != "" || a.engine.AutomaticSnapshot().Text(1) != "   allowed" {
				t.Fatal("valid reversed window", reply, a.engine.AutomaticSnapshot().Text(1))
			}
			for _, text := range []string{"WINDOW", "WINDOW 0 0 1", "WINDOW 0 0 1 1 extra", "WINDOW -1 0 1 1", "WINDOW 0 0 9999999999999999999999 1", "WINDOW 0 0 80 1", "WINDOW 0 0 1 2", "WINDOW 0 x 1 1", "RESETWINDOW 1"} {
				revision := a.engine.RegionRevision()
				if reply := request(os.Geteuid(), text); reply == "" || a.engine.RegionRevision() != revision {
					t.Fatal("invalid request changed window", text, reply)
				}
			}
			revision := a.engine.RegionRevision()
			if reply := request(os.Geteuid()+1, "RESETWINDOW"); reply == "" || a.engine.RegionRevision() != revision {
				t.Fatal("unauthorized reset", reply)
			}
			if section == "COMMAND" {
				a.settings.live.Remote.EnableCommandRemote = false
			} else {
				a.settings.live.Remote.EnableSettingsRemote = false
			}
			if reply := request(os.Geteuid(), "RESETWINDOW"); reply == "" || a.engine.RegionRevision() != revision {
				t.Fatal("disabled remote gate bypassed", reply)
			}
			a.settings.live.Remote = settings.Remote
			if reply := request(os.Geteuid(), "RESETWINDOW"); reply != "" || a.engine.AutomaticSnapshot().Text(1) != "IN allowed OUT" {
				t.Fatal("window reset", reply)
			}
		})
	}
}
