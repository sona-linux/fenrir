// Copyright (c) 2026 Storm Dragon
// SPDX-License-Identifier: GPL-3.0-or-later
package app

import (
	"errors"
	"git.stormux.org/storm/fenrir/internal/command"
	"git.stormux.org/storm/fenrir/internal/config"
	"git.stormux.org/storm/fenrir/internal/interaction"
	"git.stormux.org/storm/fenrir/internal/preferences"
	"git.stormux.org/storm/fenrir/internal/speech"
	"git.stormux.org/storm/screenreader-common/voiceprofiles"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestVoiceProfileMenuAddCancelPersistAndRemove(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.toml")
	a := settings_ui_application(t, &fakeKeys{}, &fakeVoice{}, path)
	a.ui.open_settings(config.Defaults(), path)
	receive_ui(t, a.ui)
	activate := func(id string) {
		t.Helper()
		if !a.ui.session.Focus_control("voice-profiles", id) {
			t.Fatal("missing profile control", id)
		}
		a.ui.handle(interaction.Key{Name: "enter"})
	}
	activate("add")
	if c, _ := a.ui.session.Focused_control(); c.ID != "name" {
		t.Fatal(c)
	}
	a.ui.handle(interaction.Key{Text: "Discarded"})
	a.ui.handle(interaction.Key{Name: "escape"})
	if !a.ui.active || a.ui.session.Values()["voice-profiles.profiles"].ID != "" {
		t.Fatal("child cancel changed catalog or closed menu")
	}
	activate("add")
	a.ui.handle(interaction.Key{Text: "Reading"})
	a.ui.session.Focus_control(voiceprofiles.PageID, "rate")
	a.ui.handle(interaction.Key{Name: "right"})
	a.ui.session.Focus_control(voiceprofiles.PageID, "save")
	a.ui.handle(interaction.Key{Name: "enter"})
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("child dialog saved before parent confirmation", err)
	}
	activate("edit")
	if a.ui.session.Values()[voiceprofiles.PageID+".rate"].Number != 10 {
		t.Fatal("rate did not survive add")
	}
	a.ui.handle(interaction.Key{Name: "escape"})
	a.ui.session.Focus_control("presentation", "ok")
	a.ui.handle(interaction.Key{Name: "enter"})
	finish_persistence(t, a, false)
	loaded, _, err := config.Load(path, nil)
	if err != nil || len(loaded.VoiceProfiles.Profiles) != 1 || loaded.VoiceProfiles.Profiles[0].Name != "Reading" {
		t.Fatal(loaded.VoiceProfiles, err)
	}
	a.ui.open_settings(loaded, path)
	receive_ui(t, a.ui)
	activate("remove")
	a.ui.session.Focus_control("presentation", "ok")
	a.ui.handle(interaction.Key{Name: "enter"})
	finish_persistence(t, a, false)
	loaded, _, err = config.Load(path, nil)
	if err != nil || len(loaded.VoiceProfiles.Profiles) != 0 {
		t.Fatal(loaded.VoiceProfiles, err)
	}
}
func TestQuickVoiceProfileFailureBackendChangeAndWrap(t *testing.T) {
	settings := config.Defaults()
	settings.VoiceProfiles.Profiles = []voiceprofiles.Profile{{Name: "Reading", Driver: "speech-dispatcher", Rate: 30, Volume: 80}, {Name: "Hardware", Driver: "dectalk", Device: "/dev/fixture", BaudRate: 9600, Rate: 40, Volume: 90}}
	menu, voice := new_quick_settings("speech-dispatcher"), &fakeVoice{}
	for range 6 {
		menu.command(command.NextQuickEntry, &settings, voice)
	}
	before := settings
	menu.selectSpeech = func(_ config.Speech, done func(error, bool)) { done(errors.New("fixture failed"), true) }
	menu.command(command.NextQuickValue, &settings, voice)
	if !reflect.DeepEqual(settings, before) || menu.selectionChanged {
		t.Fatal("failed selection changed speech settings")
	}
	menu.selectSpeech = func(_ config.Speech, done func(error, bool)) { done(nil, true) }
	for _, name := range []string{"Reading", "Hardware", "Reading", "Hardware"} {
		menu.command(command.NextQuickValue, &settings, voice)
		if got := settings.VoiceProfiles.Matching(config.Primary_voice(settings)); got != name {
			t.Fatal(got, name, voice.messages)
		}
	}
	if !reflect.DeepEqual(settings.Keyboard, before.Keyboard) || !menu.selectionChanged {
		t.Fatal("profile changed echo or missed selection")
	}
	saved := before
	copy_speech_selection(&saved.Presentation.Speech, settings.Presentation.Speech)
	if saved.Presentation.Speech.Driver != "dectalk" || saved.Presentation.Speech.HardwareDevice != "/dev/fixture" {
		t.Fatal("quick save lost backend")
	}
}

func TestMenuVoiceProfileRestoresSavedBackendAfterQuickChange(t *testing.T) {
	a, _, path := selection_application(t, true)
	draft := a.settings.saveDraft
	profile := config.Primary_voice(draft)
	profile.Name = "Saved voice"
	draft.VoiceProfiles.Profiles = []voiceprofiles.Profile{profile}
	a.settings.live.Presentation.Speech.Module = "temporary"
	prepared := false
	a.prepareSpeech = func(selected config.Speech) (speech.Transport, error) { prepared = true; return &preparedVoice{}, nil }
	doc, err := config.Open_document(path, draft)
	if err != nil {
		t.Fatal(err)
	}
	if !a.save_menu_settings(doc, draft, func(err error) {
		if err != nil {
			t.Error(err)
		}
	}) {
		t.Fatal("save not admitted")
	}
	a.settings_save_result(committed_menu_result(t, a))
	if !prepared || a.settings.live.Presentation.Speech.Module != "" {
		t.Fatal("menu profile left temporary backend active")
	}
}

func TestQuickVoiceProfilePreservesLaterNumericAdjustment(t *testing.T) {
	settings := config.Defaults()
	settings.VoiceProfiles.Profiles = []voiceprofiles.Profile{{Name: "Reading", Driver: "speech-dispatcher", Rate: 30, Volume: 80}}
	menu, voice := new_quick_settings("speech-dispatcher"), &fakeVoice{}
	var complete func(error, bool)
	menu.selectSpeech = func(_ config.Speech, done func(error, bool)) { complete = done }
	for range 6 {
		menu.command(command.NextQuickEntry, &settings, voice)
	}
	menu.command(command.NextQuickValue, &settings, voice)
	menu.command(command.NextQuickEntry, &settings, voice) // wraps to the module
	quick_select_rate(menu, &settings, voice)
	menu.command(command.NextQuickValue, &settings, voice)
	complete(nil, true)
	if settings.Presentation.Speech.Rate != 10 || settings.Presentation.Speech.Volume != 80 {
		t.Fatal(settings.Presentation.Speech)
	}
}

func TestCancelledProfileDiscoveryCannotReplaceNewerEditor(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.toml")
	a := settings_ui_application(t, &fakeKeys{}, &fakeVoice{}, path)
	a.ui.open_settings(config.Defaults(), path)
	receive_ui(t, a.ui)
	first, second := make(chan struct{}), make(chan struct{})
	requests := make(chan int, 2)
	a.ui.discoverChoices = func(settings config.Settings) preferences.Discovery {
		rate := settings.Presentation.Speech.Rate
		requests <- rate
		if rate == 0 {
			<-first
		} else {
			<-second
		}
		return preferences.Discovery{Driver: "speech-dispatcher"}
	}
	draft := config.Defaults()
	restore := func(next config.Settings) {
		session, err := preferences.New_session(next, nil)
		if err != nil {
			t.Fatal(err)
		}
		a.ui.session = session
		a.ui.returnToParent = nil
	}
	a.ui.manage_profiles("add-profile", a.ui.session, draft, preferences.Discovery{Driver: "dectalk"}, restore)
	<-requests
	a.ui.handle(interaction.Key{Name: "escape"})
	draft.Presentation.Speech.Rate = 20
	a.ui.manage_profiles("add-profile", a.ui.session, draft, preferences.Discovery{Driver: "dectalk"}, restore)
	<-requests
	close(first)
	receive_ui(t, a.ui)
	if a.ui.session != nil {
		t.Fatal("cancelled discovery reopened an older editor")
	}
	close(second)
	receive_ui(t, a.ui)
	if got := a.ui.session.Values()[voiceprofiles.PageID+".rate"].Number; got != 20 {
		t.Fatal("newer draft lost", got)
	}
}

func TestQuickVoiceProfileDefaultRestoresSavedVoice(t *testing.T) {
	settings := config.Defaults()
	settings.Presentation.Speech.Rate = 20
	settings.VoiceProfiles.Profiles = []voiceprofiles.Profile{{Name: "Reading", Driver: "speech-dispatcher", Module: "fixture", Rate: 30, Volume: 80}}
	saved := config.Primary_voice(settings)
	menu, voice := new_quick_settings("speech-dispatcher"), &fakeVoice{}
	menu.savedVoice = &saved
	menu.selectSpeech = func(_ config.Speech, done func(error, bool)) { done(nil, true) }
	for range 6 {
		menu.command(command.NextQuickEntry, &settings, voice)
	}
	if got := voice.messages[len(voice.messages)-1]; got != "Voice profile Default" {
		t.Fatal("saved voice not reported as Default", got)
	}
	menu.command(command.NextQuickValue, &settings, voice)
	if settings.Presentation.Speech.Module != "fixture" || settings.Presentation.Speech.Rate != 30 {
		t.Fatal("profile not applied", settings.Presentation.Speech)
	}
	menu.command(command.NextQuickValue, &settings, voice) // Wraps to Default.
	if !voiceprofiles.Same_voice(config.Primary_voice(settings), saved) {
		t.Fatal("Default did not restore the saved voice", settings.Presentation.Speech)
	}
	if got := voice.messages[len(voice.messages)-1]; got != "Default" {
		t.Fatal(voice.messages)
	}
	// A voice changed only for this session is Custom, with Default still offered.
	menu.command(command.PreviousQuickEntry, &settings, voice) // Volume.
	menu.command(command.PreviousQuickValue, &settings, voice)
	menu.command(command.NextQuickEntry, &settings, voice)
	if got := voice.messages[len(voice.messages)-1]; got != "Voice profile Custom" {
		t.Fatal("session voice not Custom", got)
	}
	menu.command(command.NextQuickValue, &settings, voice)
	if !voiceprofiles.Same_voice(config.Primary_voice(settings), saved) {
		t.Fatal("Default unavailable from a custom voice", settings.Presentation.Speech)
	}
}

func TestQuickVoiceProfileOfferedWithoutProfiles(t *testing.T) {
	settings := config.Defaults()
	saved := config.Primary_voice(settings)
	menu, voice := new_quick_settings("speech-dispatcher"), &fakeVoice{}
	menu.savedVoice = &saved
	for range 6 {
		menu.command(command.NextQuickEntry, &settings, voice)
	}
	if got := voice.messages[len(voice.messages)-1]; got != "Voice profile Default" {
		t.Fatal("saved voice without profiles not reported as Default", got)
	}
}

func TestVoiceProfileEditorPreviewsAndRestoresParentDraft(t *testing.T) {
	a, voice, _, prepared := preview_application(t)
	a.open_settings()
	receive_ui(t, a.ui)
	if !a.ui.session.Focus_control("voice-profiles", "add") {
		t.Fatal("missing Add Voice Profile")
	}
	a.ui.handle(interaction.Key{Name: "enter"})
	a.ui.session.Focus_control(voiceprofiles.PageID, "rate")
	a.ui.handle(interaction.Key{Name: "right"})
	if got := last_parameters(t, voice); got.Rate != 10 {
		t.Fatal("profile rate was not previewed", got)
	}
	// Module changes use the same silent preparation as ordinary settings.
	control := a.ui.session.Values()[voiceprofiles.PageID+".module"]
	control.Choices = append(control.Choices, interaction.Choice{ID: "fixture", Label: "fixture", Literal: true})
	a.ui.session.Replace_choices(voiceprofiles.PageID, "module", control.Choices, "fixture")
	a.ui.handle(interaction.Key{Name: "tab"})
	if got := <-prepared; got.Module != "fixture" {
		t.Fatal("profile module was not previewed", got)
	}
	finish_preview(t, a, voice)
	if a.settings.live.Presentation.Speech.Rate != 0 || a.settings.live.Presentation.Speech.Module != "" {
		t.Fatal("preview committed the profile")
	}
	a.ui.handle(interaction.Key{Name: "escape"})
	if got := last_parameters(t, voice); got.Rate != 0 {
		t.Fatal("cancel did not restore parent rate", got)
	}
	if got := <-prepared; got.Module != "" {
		t.Fatal("cancel did not restore parent module", got)
	}
	finish_preview(t, a, voice)
}

func TestNewVoiceProfileCanBeConfirmedOnItsTabAndSelectedImmediately(t *testing.T) {
	a, voice, path, _ := preview_application(t)
	a.open_settings()
	receive_ui(t, a.ui)
	a.ui.session.Focus_control("voice-profiles", "add")
	a.ui.handle(interaction.Key{Name: "enter"})
	a.ui.handle(interaction.Key{Text: "Reading"})
	a.ui.session.Focus_control(voiceprofiles.PageID, "rate")
	a.ui.handle(interaction.Key{Name: "right"})
	a.ui.session.Focus_control(voiceprofiles.PageID, "save")
	a.ui.handle(interaction.Key{Name: "enter"})
	if !a.ui.session.Focus_control("voice-profiles", "ok") {
		t.Fatal("profile tab has no way to confirm its changes")
	}
	a.ui.handle(interaction.Key{Name: "enter"})
	finish_persistence(t, a, false)
	loaded, _, err := config.Load(path, nil)
	if err != nil || len(loaded.VoiceProfiles.Profiles) != 1 || len(a.settings.live.VoiceProfiles.Profiles) != 1 {
		t.Fatal("new profile missing from disk or runtime", loaded.VoiceProfiles, a.settings.live.VoiceProfiles, err)
	}
	for range 6 {
		a.handle_command(command.NextQuickEntry)
	}
	a.handle_command(command.NextQuickValue)
	finish_selection(t, a)
	if got := a.settings.live.Presentation.Speech.Rate; got != 10 {
		t.Fatal("new profile not immediately selectable", got, voice.messages)
	}
}

func TestUseVoiceProfilePreviewsWithoutCommittingPrimary(t *testing.T) {
	a, voice, path, prepared := preview_application(t)
	draft := a.settings.live
	draft.VoiceProfiles.Profiles = []voiceprofiles.Profile{{Name: "Reading", Driver: "speech-dispatcher", Module: "fixture", Rate: 30, Volume: 80}}
	if err := config.Save(path, draft); err != nil {
		t.Fatal(err)
	}
	a.open_settings()
	receive_ui(t, a.ui)
	a.ui.session.Focus_control("voice-profiles", "use")
	a.ui.handle(interaction.Key{Name: "enter"})
	if got := <-prepared; got.Module != "fixture" {
		t.Fatal("Use Voice Profile did not preview the module", got)
	}
	finish_preview(t, a, voice)
	if got := last_parameters(t, voice); got.Rate != 30 || got.Volume != 80 {
		t.Fatal("Use Voice Profile did not preview its numbers", got)
	}
	if a.settings.live.Presentation.Speech.Module != "" {
		t.Fatal("Use Voice Profile committed before parent confirmation")
	}
	a.ui.handle(interaction.Key{Name: "escape"})
	if got := <-prepared; got.Module != "" {
		t.Fatal("menu Cancel did not restore its original module", got)
	}
	finish_preview(t, a, voice)
}
