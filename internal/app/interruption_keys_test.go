// Fenrir console screen reader.
// Copyright (c) 2026 Storm Dragon
// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"slices"
	"strings"
	"testing"

	"git.stormux.org/storm/fenrir/internal/input"
	"git.stormux.org/storm/fenrir/internal/preferences"
	"git.stormux.org/storm/screenreader-common/internalui"
	"git.stormux.org/storm/screenreader-common/interruption"
)

func TestSpeechInterruptionSettingGatesForwardedKeys(t *testing.T) {
	letter := input.Decision{Code: input.KeyF, Forward: true, Keypress: true, Typing: true, Interrupt: true}
	shift := input.Decision{Code: input.KeyShift, Forward: true, Keypress: true}
	up := input.Decision{Code: input.KeyUp, Forward: true, Keypress: true, Interrupt: true}
	repeat := input.Decision{Code: input.KeyUp, Forward: true, Interrupt: true}
	release := input.Decision{Forward: true}
	readerCommand := input.Decision{Interrupt: true}
	for _, tc := range []struct {
		settings interruption.Settings
		want     int
	}{
		{interruption.Settings{Mode: interruption.All}, 4},
		{interruption.Settings{Mode: interruption.Common}, 3},
		{interruption.Settings{Mode: interruption.Custom, Keys: []string{"Shift_L"}}, 2},
	} {
		a, voice := persistenceApplication(t, false)
		a.settings.live.Keyboard.Interruption = tc.settings
		before := voice.interrupts
		for _, decision := range []input.Decision{letter, shift, up, repeat, release, readerCommand} {
			a.handleInput(decision)
		}
		if got := voice.interrupts - before; got != tc.want {
			t.Fatalf("mode %+v interrupted %d times, want %d", tc.settings, got, tc.want)
		}
	}
}

func pressRecorded(a *application, code uint16, held ...uint16) {
	a.handleInput(input.Decision{Learn: &input.LearnKey{Code: code, Held: held}, UI: &internalui.Key{Name: "x"}, Keypress: true, Interrupt: true})
}

func TestRecordingInterruptionKeysInFenrirMenu(t *testing.T) {
	a, voice := persistenceApplication(t, false)
	a.openSettings()
	receiveUi(t, a.ui)
	if !a.ui.session.FocusControl("keyboard", "interruption.mode") {
		t.Fatal("cannot focus interruption mode")
	}
	a.ui.handle(internalui.Key{Name: "down"})
	a.ui.handle(internalui.Key{Name: "down"})
	if a.ui.session.Values()["keyboard.interruption.record"].Hidden {
		t.Fatal("record button hidden after choosing defined keys")
	}
	a.ui.action(preferences.RecordInterruptionAction, a.ui.session)
	if !strings.HasPrefix(voice.messages[len(voice.messages)-1], "Press each key") {
		t.Fatalf("instructions not spoken: %q", voice.messages)
	}
	pressRecorded(a, input.KeyTab)
	pressRecorded(a, input.KeyEsc)
	pressRecorded(a, input.KeyShift)
	a.handleInput(input.Decision{Released: input.KeyShift})
	pressRecorded(a, input.KeyCtrl)
	pressRecorded(a, input.KeyEnter, input.KeyCtrl)
	a.handleInput(input.Decision{Released: input.KeyCtrl})
	if !a.ui.active || a.ui.recording != nil {
		t.Fatal("finishing left recording active or closed the menu")
	}
	choices := a.ui.session.Values()["keyboard.interruption.keys"].Choices
	var keys []string
	for _, choice := range choices {
		keys = append(keys, choice.ID)
	}
	if !slices.Equal(keys, []string{"Tab", "Escape", "Shift_L"}) {
		t.Fatalf("recorded %v", keys)
	}
	if !slices.Contains(voice.messages, "Left Shift") || !strings.HasPrefix(voice.messages[len(voice.messages)-1], "Recording finished") {
		t.Fatalf("speech = %q", voice.messages)
	}
	// Cancelling keeps the previous draft.
	a.ui.action(preferences.RecordInterruptionAction, a.ui.session)
	pressRecorded(a, input.KeyF)
	pressRecorded(a, input.KeyEsc, input.KeyRightCtrl)
	if a.ui.recording != nil || len(a.ui.session.Values()["keyboard.interruption.keys"].Choices) != 3 {
		t.Fatal("cancelled recording changed the draft")
	}
	// Closing the menu ends a recording in progress.
	a.ui.action(preferences.RecordInterruptionAction, a.ui.session)
	a.ui.close()
	if a.ui.recording != nil {
		t.Fatal("recording survived closing the menu")
	}
}
