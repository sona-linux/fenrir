// Copyright (c) 2026 Storm Dragon
// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"errors"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"git.stormux.org/storm/fenrir/internal/command"
	"git.stormux.org/storm/fenrir/internal/config"
	"git.stormux.org/storm/fenrir/internal/input"
	"git.stormux.org/storm/fenrir/internal/interaction"
	"git.stormux.org/storm/fenrir/internal/screen"
	"git.stormux.org/storm/fenrir/internal/speech"
)

func override_screen(terminal int, kind string) screen.Snapshot {
	s := screen.Snapshot{Terminal: terminal, Active: true, Rows: 24, Cols: 100, Y: 23, Cells: make([]rune, 2400), Attributes: make([]screen.Attribute, 2400)}
	for index := range s.Cells {
		s.Cells[index] = ' '
	}
	switch kind {
	case "ninjam":
		copy(s.Line(0), []rune("LOCAL"))
		copy(s.Line(1), []rune("  master: [ ]mute [0.0dB center] | metronome: [ ]mute [0.0dB center]"))
		copy(s.Line(16), []rune("CHAT"))
		copy(s.Line(23), []rune("[QUIT NINJAM] : fixture.invalid : 120.0BPM 16BPI"))
		s.Attributes[111] = screen.Attribute{Foreground: screen.ColorIndexed, Background: screen.ColorIndexed | 7}
	case "networkmanager":
		copy(s.Line(2), []rune("┌──────── NetworkManager TUI ─────────┐"))
	default:
		copy(s.Line(23), []rune(kind))
	}
	return s
}

func TestOverrideRestoresSynthesizerAndKeepsSaveBlockedUntilCompletion(t *testing.T) {
	for _, failed := range []bool{false, true} {
		a, voice, _ := selection_application(t, true)
		a.prepareSpeech = func(config.Speech) (speech.Transport, error) { return &preparedVoice{}, nil }
		override_read(t, a, override_screen(1, "ninjam"))
		a.select_override("ninjam")
		override_read(t, a, override_screen(1, "ninjam"))
		baseline := a.settings.saveDraft
		if response := request_selection(t, a, "SET speech#voice=Temporary;speech#module=fixture"); response != "" {
			t.Fatal(response)
		}
		if !reflect.DeepEqual(a.settings.saveDraft, baseline) {
			t.Fatal("temporary voice modified draft")
		}
		if failed {
			a.prepareSpeech = func(config.Speech) (speech.Transport, error) { return nil, errors.New("fixture unavailable") }
		}
		a.select_override("default")
		if !a.speechPending || !a.saves_unavailable() {
			t.Fatal("restoration did not retain save guard")
		}
		a.handle_command(command.NextQuickValue)
		if voice.messages[len(voice.messages)-1] != "Settings are busy" {
			t.Fatal("settings changed during restoration")
		}
		finish_selection(t, a)
		if failed {
			if !a.saves_unavailable() || !a.overrideRestoreFailed {
				t.Fatal("failed restoration released save guard")
			}
			override_read(t, a, override_screen(1, "shell output remains readable"))
			if a.overrideCurrent != nil || !strings.Contains(voice.messages[len(voice.messages)-1], "shell output remains readable") {
				t.Fatal("failed speech restoration suppressed ordinary reading", voice.messages)
			}
			a.prepareSpeech = func(config.Speech) (speech.Transport, error) { return &preparedVoice{}, nil }
			a.select_override("default")
			finish_selection(t, a)
		}
		if a.saves_unavailable() || !same_speech_selection(a.settings.live.Presentation.Speech, baseline.Presentation.Speech) {
			t.Fatal("speech selection not restored")
		}
	}
}

func TestExitWaitsForPendingSpeechChangeAndRestoresBeforeShellOutput(t *testing.T) {
	a, _, _ := selection_application(t, true)
	a.prepareSpeech = func(config.Speech) (speech.Transport, error) { return &preparedVoice{}, nil }
	override_read(t, a, override_screen(1, "ninjam"))
	a.select_override("ninjam")
	override_read(t, a, override_screen(1, "ninjam"))
	if response := request_selection(t, a, "SET speech#voice=Temporary;speech#module=fixture"); response != "" {
		t.Fatal(response)
	}
	override_read(t, a, override_screen(1, "[Username@host directory] $"))
	if !a.speechPending || a.overrides[1] == nil {
		t.Fatal("exit did not wait for restoration")
	}
	finish_selection(t, a)
	override_read(t, a, override_screen(1, "[Username@host directory] $"))
	if a.overrides[1] != nil || a.overrideCurrent != nil || a.engine.Tracking_mode() != "cursor" {
		t.Fatal("async exit missed")
	}
}

func override_read(t *testing.T, a *application, snapshot screen.Snapshot) {
	t.Helper()
	a.source.(*fakeSource).snapshot = snapshot
	if err := a.read_screen(); err != nil {
		t.Fatal(err)
	}
}

func TestApplicationsMenuActivatesOnlyOnEnterAndReleasesCapture(t *testing.T) {
	a, voice := persistence_application(t, true)
	override_read(t, a, override_screen(1, "ninjam"))
	a.open_applications()
	if !a.ui.active || !strings.Contains(voice.messages[len(voice.messages)-1], "Default") {
		t.Fatal(voice.messages)
	}
	for _, step := range []struct{ key, want string }{
		{"down", "NetworkManager"},
		{"down", "Ninjam"},
		{"down", "Default"},
		{"up", "Ninjam"},
	} {
		a.ui.handle(interaction.Key{Name: step.key})
		if got := voice.messages[len(voice.messages)-1]; got != step.want {
			t.Fatalf("%s announcement = %q, want %q", step.key, got, step.want)
		}
	}
	if len(a.overrides) != 0 {
		t.Fatal("navigation activated override")
	}
	a.ui.handle(interaction.Key{Name: "escape"})
	if len(a.overrides) != 0 || a.ui.active {
		t.Fatal("cancel activated override")
	}
	a.open_applications()
	a.ui.handle(interaction.Key{Name: "down"})
	a.ui.handle(interaction.Key{Name: "down"})
	a.ui.handle(interaction.Key{Name: "enter"})
	if a.ui.active || a.overrides[1] == nil || a.overrides[1].id != "ninjam" {
		t.Fatal("activation failed")
	}
	override_read(t, a, override_screen(1, "ninjam"))
	if a.engine.Tracking_mode() != "highlight" {
		t.Fatal("settings not applied")
	}
	a.open_applications()
	if a.ui.session.Values()["applications.application"].Selected != 2 {
		t.Fatal("active item not selected")
	}
	a.ui.handle(interaction.Key{Name: "tab"})
	a.ui.handle(interaction.Key{Name: "enter"})
	if a.ui.active || a.overrides[1] == nil {
		t.Fatal("Cancel button changed selection")
	}
	a.open_applications()
	a.ui.handle(interaction.Key{Name: "down"}) // list wraps to Default
	a.ui.handle(interaction.Key{Name: "enter"})
	if a.saves_unavailable() || a.engine.Tracking_mode() != "cursor" {
		t.Fatal("default failed")
	}
}

func TestApplicationsMenuPrefixSearch(t *testing.T) {
	a, voice := persistence_application(t, true)
	override_read(t, a, override_screen(1, "ninjam"))
	a.open_applications()
	for _, step := range []struct{ text, want string }{{"n", "NetworkManager"}, {"i", "Ninjam"}} {
		a.ui.handle(interaction.Key{Text: step.text})
		if got := voice.messages[len(voice.messages)-1]; got != step.want {
			t.Fatalf("typed %q: got %q, want %q", step.text, got, step.want)
		}
		if len(a.overrides) != 0 || !a.ui.active {
			t.Fatal("search activated an override or closed the menu")
		}
	}
	a.ui.handle(interaction.Key{Name: "enter"})
	if a.ui.active || a.overrides[1] == nil || a.overrides[1].id != "ninjam" {
		t.Fatal("Enter did not activate the search result")
	}
}

func TestOverrideCannotSaveOrContaminateDraftAndRestoresSession(t *testing.T) {
	a, voice := persistence_application(t, true)
	a.handle_command(command.NextQuickValue) // Preserve a pre-existing unsaved adjustment.
	a.handle_command(command.AutoRead)
	a.handle_command(command.ToggleAttributes)
	override_read(t, a, override_screen(1, "ninjam"))
	baseSettings, baseQuick, baseRuntime := a.settings, a.quick.revision, a.engine.Capture_session()
	before, err := os.ReadFile(a.options.ConfigPath)
	if err != nil {
		t.Fatal(err)
	}
	a.select_override("ninjam")
	override_read(t, a, override_screen(1, "ninjam"))
	for _, id := range []command.ID{command.NextQuickValue, command.ProgressMonitor, command.ToggleTracking, command.AutoRead, command.ToggleAttributes} {
		a.handle_command(id)
	}
	if response := a.apply_remote_settings("SET speech#rate=0.77;keyboard#word_echo=True"); response != "" {
		t.Fatal(response)
	}
	if !reflect.DeepEqual(a.settings.saveDraft, baseSettings.saveDraft) {
		t.Fatal("override modified save draft")
	}
	a.save_settings()
	if a.saver.busy || voice.messages[len(voice.messages)-1] != "Save unavailable." {
		t.Fatal("shortcut save admitted")
	}
	for _, text := range []string{"SETTING SAVE", "SETTING SAVEAS " + a.options.ConfigPath} {
		if got := runtime_request(a, text); got != "Save unavailable." {
			t.Fatal(text, got)
		}
	}
	a.open_settings()
	receive_ui(t, a.ui)
	for range 100 {
		if control, ok := a.ui.session.Focused_control(); ok && control.Action == "save" {
			break
		}
		a.ui.handle(interaction.Key{Name: "tab"})
	}
	a.ui.handle(interaction.Key{Name: "enter"})
	if !a.ui.active || a.saver.busy || voice.messages[len(voice.messages)-1] != "Save unavailable." {
		t.Fatal("menu save admitted", voice.messages)
	}
	a.ui.close()
	a.select_override("default")
	if !reflect.DeepEqual(a.settings, baseSettings) || a.quick.revision != baseQuick || !reflect.DeepEqual(a.engine.Capture_session(), baseRuntime) {
		t.Fatal("pre-override session was not restored")
	}
	after, _ := os.ReadFile(a.options.ConfigPath)
	if !slices.Equal(before, after) {
		t.Fatal("configuration changed")
	}
	a.save_settings()
	finish_persistence(t, a, false)
	saved, _, err := config.Load(a.options.ConfigPath, nil)
	if err != nil || saved.Presentation.Speech.Rate != baseSettings.live.Presentation.Speech.Rate || saved.Keyboard.WordEcho {
		t.Fatal("override leaked after clearing", saved, err)
	}
}

func TestOverridesSuspendPerTerminalAndClearOnlyOnFreshShell(t *testing.T) {
	a, _ := persistence_application(t, false)
	override_read(t, a, override_screen(1, "ninjam"))
	a.select_override("ninjam")
	override_read(t, a, override_screen(1, "ninjam"))
	a.handle_command(command.NextQuickValue)
	appRate := a.settings.live.Presentation.Speech.Rate
	override_read(t, a, override_screen(2, "other terminal"))
	if a.overrideCurrent != nil || a.engine.Tracking_mode() != "cursor" || a.settings.live.Presentation.Speech.Rate == appRate {
		t.Fatal("override leaked across VT")
	}
	override_read(t, a, override_screen(2, "networkmanager"))
	a.select_override("networkmanager")
	override_read(t, a, override_screen(2, "networkmanager"))
	if a.overrideCurrent == nil || a.overrideCurrent.id != "networkmanager" {
		t.Fatal("second terminal activation")
	}
	override_read(t, a, override_screen(1, "ninjam"))
	if a.overrideCurrent == nil || a.overrideCurrent.id != "ninjam" || a.settings.live.Presentation.Speech.Rate != appRate {
		t.Fatal("resume lost temporary state")
	}
	for _, text := range []string{"Password:", "Confirm? [y/n]", "unrecognized screen", "<Username> $"} {
		override_read(t, a, override_screen(1, text))
		if a.overrides[1] == nil || a.overrideCurrent != nil || a.engine.Tracking_mode() != "cursor" {
			t.Fatal("bad suspension", text)
		}
	}
	s := override_screen(1, "[Username@host directory] $")
	s.Generation = 2 // Returning from an alternate buffer must still detect exit.
	override_read(t, a, s)
	if a.overrides[1] != nil || a.overrides[2] == nil {
		t.Fatal("exit affected wrong terminal")
	}
	a.select_override("default")
	if a.overrides[2] == nil {
		t.Fatal("Default cleared another terminal")
	}
}

func TestOverrideRestoresUserRegionsAndPreservesRawReview(t *testing.T) {
	a, voice := persistence_application(t, true)
	override_read(t, a, override_screen(1, "ninjam"))
	a.engine.Command(command.CurrentLine)
	a.engine.Set_mark()
	a.engine.Command(command.SetLiveRegion)
	before := a.engine.Command(command.ReadLiveRegion1).Text
	a.select_override("ninjam")
	override_read(t, a, override_screen(1, "ninjam"))
	a.handle_command(command.ReadLiveRegion1)
	if voice.messages[len(voice.messages)-1] != "No chat message received" {
		t.Fatal(voice.messages)
	}
	a.handle_command(command.ReadScreen)
	if !strings.Contains(voice.messages[len(voice.messages)-1], "[ ]mute") {
		t.Fatal("raw screen replaced", voice.messages)
	}
	a.select_override("default")
	if after := a.engine.Command(command.ReadLiveRegion1).Text; after != before {
		t.Fatal("user region lost", before, after)
	}
}

func TestApplicationExitInvalidatesSettingsFormAndItsPreviews(t *testing.T) {
	a, _ := persistence_application(t, true)
	override_read(t, a, override_screen(1, "ninjam"))
	baseline := a.settings
	a.select_override("ninjam")
	override_read(t, a, override_screen(1, "ninjam"))
	a.open_settings()
	receive_ui(t, a.ui)
	generation := a.ui.generation
	reading := a.settings.live.Reading
	reading.Spellcheck = !reading.Spellcheck
	a.preview_spelling(reading)
	override_read(t, a, override_screen(1, "[Username@host directory] $"))
	if a.ui.active || !reflect.DeepEqual(a.settings, baseline) {
		t.Fatal("old form or preview survived exit")
	}
	a.ui.update(uiUpdate{generation: generation, apply: func() { t.Fatal("stale form callback applied") }})
	a.save_settings()
	finish_persistence(t, a, false)
	saved, _, err := config.Load(a.options.ConfigPath, nil)
	if err != nil || saved.Reading.Mode != baseline.saveDraft.Reading.Mode || saved.Reading.Spellcheck != baseline.saveDraft.Reading.Spellcheck {
		t.Fatal("old application form contaminated subsequent save", err)
	}
}

func TestActivationRejectsPendingOperationsAndRestartStartsWithoutOverride(t *testing.T) {
	a, _ := persistence_application(t, true)
	override_read(t, a, override_screen(1, "ninjam"))
	a.saver.busy = true
	a.select_override("ninjam")
	if len(a.overrides) != 0 {
		t.Fatal("activated during save")
	}
	a.saver.busy, a.speechPending = false, true
	a.select_override("ninjam")
	if len(a.overrides) != 0 {
		t.Fatal("activated during speech selection")
	}
	a.speechPending = false
	a.select_override("ninjam")
	override_read(t, a, override_screen(1, "ninjam"))
	saved, _, err := config.Load(a.options.ConfigPath, nil)
	if err != nil {
		t.Fatal(err)
	}
	fresh, err := new_application(a.ctx, &fakeSource{}, &fakeKeys{poll: func(bool, func(input.Decision)) error { return nil }}, &fakeVoice{}, RunOptions{Settings: saved})
	if err != nil || fresh.saves_unavailable() || fresh.engine.Tracking_mode() != "cursor" {
		t.Fatal("restart retained override", err)
	}
}
