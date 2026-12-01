// Fenrir console screen reader.
// Copyright (c) 2026 Storm Dragon
// SPDX-License-Identifier: GPL-3.0-or-later

package preferences

import (
	"reflect"
	"testing"

	"git.stormux.org/storm/fenrir/internal/config"
	"git.stormux.org/storm/screenreader-common/internalui"
	"git.stormux.org/storm/screenreader-common/interruption"
)

func TestInterruptionControlsRoundTripAndHideRecording(t *testing.T) {
	base := config.Defaults()
	session, err := NewSession(base, nil)
	if err != nil {
		t.Fatal(err)
	}
	values := session.Values()
	mode := values["keyboard.interruption.mode"]
	if mode.Kind != internalui.ComboBox || len(mode.Choices) != 3 || mode.Choices[mode.Selected].ID != interruption.All {
		t.Fatalf("mode control = %+v", mode)
	}
	if !values["keyboard.interruption.record"].Hidden || !values["keyboard.interruption.keys"].Hidden {
		t.Fatal("recording controls visible for all keys")
	}
	if !session.FocusControl("keyboard", "interruption.mode") {
		t.Fatal("cannot focus interruption mode")
	}
	session.Handle(internalui.Key{Name: "down"})
	session.Handle(internalui.Key{Name: "down"})
	RefreshInterruption(session)
	values = session.Values()
	if values["keyboard.interruption.record"].Hidden || values["keyboard.interruption.keys"].Hidden {
		t.Fatal("recording controls hidden for defined keys")
	}
	if _, err := Settings(session, base); err == nil {
		t.Fatal("saved defined keys mode without keys")
	}
	SetInterruptionKeys(session, []string{"Tab", "Up", "Control_R"})
	keys := session.Values()["keyboard.interruption.keys"]
	if len(keys.Choices) != 3 || keys.Choices[1].Label != "Up Arrow" || keys.Choices[2].Label != "Right Control" {
		t.Fatalf("recorded list = %+v", keys.Choices)
	}
	saved, err := Settings(session, base)
	if err != nil {
		t.Fatal(err)
	}
	want := interruption.Settings{Mode: interruption.Custom, Keys: []string{"Tab", "Up", "Control_R"}}
	if !reflect.DeepEqual(saved.Keyboard.Interruption, want) {
		t.Fatalf("saved %+v, want %+v", saved.Keyboard.Interruption, want)
	}
	reopened, err := NewSession(saved, nil)
	if err != nil {
		t.Fatal(err)
	}
	if again, err := Settings(reopened, saved); err != nil || !reflect.DeepEqual(again.Keyboard.Interruption, want) {
		t.Fatalf("reopened %+v, %v", again.Keyboard.Interruption, err)
	}
}
