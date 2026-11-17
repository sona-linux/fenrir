// Copyright (c) 2026 Storm Dragon
// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"testing"
	"time"

	"git.stormux.org/storm/fenrir/internal/config"
	"git.stormux.org/storm/fenrir/internal/speech"
	"git.stormux.org/storm/screenreader-common/internalui"
)

func previewApplication(t *testing.T) (*application, *selectingVoice, string, chan config.Speech) {
	t.Helper()
	a, voice, path := selectionApplication(t, true)
	prepared := make(chan config.Speech, 8)
	a.prepareSpeech = func(selected config.Speech) (speech.Transport, error) {
		prepared <- selected
		return &preparedVoice{}, nil
	}
	return a, voice, path, prepared
}

func finishPreview(t *testing.T, a *application, voice *selectingVoice) {
	t.Helper()
	select {
	case result := <-a.preview.results:
		if result.err == nil {
			(<-voice.replaced).Close()
		}
		a.speechPreviewResult(result)
	case <-time.After(time.Second):
		t.Fatal("speech preview stalled")
	}
}

func lastParameters(t *testing.T, voice *selectingVoice) speech.Parameters {
	t.Helper()
	if len(voice.parameters) == 0 {
		t.Fatal("no speech parameters were configured")
	}
	return voice.parameters[len(voice.parameters)-1]
}

func TestMenuSpeechPreviewAppliesUnsavedVoiceAndRestoresOnClose(t *testing.T) {
	a, voice, _, prepared := previewApplication(t)
	live := a.settings.live.Presentation.Speech
	selected := live
	selected.Module, selected.Rate = "fixture", 40
	a.previewMenuSpeech(selected)
	if got := lastParameters(t, voice); got.Rate != 40 {
		t.Fatalf("rate preview = %+v", got)
	}
	if got := <-prepared; got.Module != "fixture" {
		t.Fatalf("prepared module = %q", got.Module)
	}
	// A newer form value waits for the candidate in flight.
	newer := selected
	newer.Module = "second"
	a.previewMenuSpeech(newer)
	finishPreview(t, a, voice)
	if got := <-prepared; got.Module != "second" {
		t.Fatalf("queued module = %q", got.Module)
	}
	finishPreview(t, a, voice)
	if a.preview.selection.Module != "second" || a.settings.live.Presentation.Speech.Module != live.Module {
		t.Fatal("preview changed live settings", a.preview.selection, a.settings.live.Presentation.Speech)
	}
	a.restoreSpeechPreview()
	if got := lastParameters(t, voice); got != speechParameters(a.settings.live) {
		t.Fatalf("restored parameters = %+v", got)
	}
	if got := <-prepared; got.Module != live.Module {
		t.Fatalf("restored module = %q", got.Module)
	}
	finishPreview(t, a, voice)
	if a.preview.active {
		t.Fatal("preview still active after restore")
	}
}

func TestMenuSaveWaitsForPreviewAndKeepsPreviewedVoice(t *testing.T) {
	a, voice, path, prepared := previewApplication(t)
	selected := a.settings.live.Presentation.Speech
	selected.Module = "fixture"
	a.previewMenuSpeech(selected)
	<-prepared
	doc, err := config.OpenDocument(path, a.settings.live)
	if err != nil {
		t.Fatal(err)
	}
	draft := doc.Settings
	draft.Presentation.Speech.Module = "fixture"
	var outcome error
	if !a.saveMenuSettings(doc, draft, func(err error) { outcome = err }) {
		t.Fatal("save not admitted")
	}
	if a.saver.busy {
		t.Fatal("save overtook the preview in flight")
	}
	finishPreview(t, a, voice)
	if !a.saver.busy {
		t.Fatal("deferred save did not start")
	}
	finishPersistence(t, a, false)
	if outcome != nil || a.settings.live.Presentation.Speech.Module != "fixture" || a.preview.active {
		t.Fatal("save did not commit the previewed voice", outcome, a.settings.live.Presentation.Speech, a.preview)
	}
	select {
	case extra := <-prepared:
		t.Fatal("save reconnected the previewed voice", extra)
	default:
	}
}

func TestHardwareSelectionIsNotPreviewed(t *testing.T) {
	a, voice, _, prepared := previewApplication(t)
	selected := a.settings.live.Presentation.Speech
	selected.Driver, selected.Rate = "dectalk", 30
	a.previewMenuSpeech(selected)
	if len(voice.parameters) != 0 || a.preview.active {
		t.Fatal("a different driver changed the running voice")
	}
	select {
	case got := <-prepared:
		t.Fatal("hardware selection was prepared", got)
	default:
	}
}

func TestMenuRateChangeIsHeardAndEscapeRestoresIt(t *testing.T) {
	a, voice := persistenceApplication(t, true)
	live := speechParameters(a.settings.live)
	a.openSettings()
	receiveUi(t, a.ui)
	tabToControl(t, a.ui, "speech.rate")
	a.ui.handle(internalui.Key{Name: "right"})
	if len(voice.parameters) == 0 || voice.parameters[len(voice.parameters)-1].Rate != live.Rate+1 {
		t.Fatal("menu rate change was not previewed", voice.parameters, live)
	}
	a.ui.handle(internalui.Key{Name: "escape"})
	if got := voice.parameters[len(voice.parameters)-1]; got != live || a.preview.active {
		t.Fatal("escape did not restore the live voice", got, live)
	}
}

func TestMenuAnnouncementWaitsForPreviewedVoice(t *testing.T) {
	a, voice, _, prepared := previewApplication(t)
	selected := a.settings.live.Presentation.Speech
	selected.Module = "fixture"
	a.previewMenuSpeech(selected)
	<-prepared
	a.ui.say("old announcement")
	a.ui.say("Speech Dispatcher module combo box fixture")
	for _, message := range voice.messages {
		if message == "Speech Dispatcher module combo box fixture" {
			t.Fatal("announcement reached the connection being replaced")
		}
	}
	finishPreview(t, a, voice)
	if got := voice.messages[len(voice.messages)-1]; got != "Speech Dispatcher module combo box fixture" {
		t.Fatal("announcement not spoken with the new voice", voice.messages)
	}
	for _, message := range voice.messages {
		if message == "old announcement" {
			t.Fatal("superseded announcement was spoken")
		}
	}
	a.ui.say("next")
	if got := voice.messages[len(voice.messages)-1]; got != "next" {
		t.Fatal("idle announcement was held", voice.messages)
	}
}

func TestSpeechChangeWaitsForClosingPreview(t *testing.T) {
	a, voice, _, prepared := previewApplication(t)
	selected := a.settings.live.Presentation.Speech
	selected.Module = "preview"
	a.previewMenuSpeech(selected)
	<-prepared
	a.restoreSpeechPreview()
	next := selected
	next.Module = "requested"
	a.changeSpeech(next, func(err error) {
		if err != nil {
			t.Error(err)
		}
	})
	if !a.speechPending {
		t.Fatal("deferred selection did not retain admission")
	}
	if len(a.preview.idle) != 1 {
		t.Fatal("selection did not wait for preview restoration")
	}
	select {
	case got := <-prepared:
		t.Fatal("selection overtook the closing preview", got)
	case <-a.speechResults:
		t.Fatal("selection completed before the closing preview")
	default:
	}
	finishPreview(t, a, voice)
	if got := <-prepared; got.Module != a.settings.live.Presentation.Speech.Module {
		t.Fatal("preview did not restore first", got)
	}
	finishPreview(t, a, voice)
	if got := <-prepared; got.Module != "requested" {
		t.Fatal("requested selection was not last", got)
	}
	finishSelection(t, a)
}

func TestOverrideRestorationWaitsForMenuPreview(t *testing.T) {
	a, voice, _, prepared := previewApplication(t)
	overrideRead(t, a, overrideScreen(1, "ninjam"))
	a.selectOverride("ninjam")
	overrideRead(t, a, overrideScreen(1, "ninjam"))
	current := a.overrideCurrent
	if current == nil {
		t.Fatal("application override did not activate")
	}
	selected := a.settings.live.Presentation.Speech
	selected.Module = "preview"
	a.previewMenuSpeech(selected)
	<-prepared
	a.ui.active = true
	a.ui.onClosed = a.restoreSpeechPreview
	completed := false
	if a.restoreOverride(func() { completed = true }) || completed || a.overrideCurrent != current {
		t.Fatal("application context changed before its preview restored")
	}
	finishPreview(t, a, voice)
	<-prepared
	finishPreview(t, a, voice)
	if !a.restoreOverride(func() { completed = true }) || !completed || a.overrideCurrent != nil {
		t.Fatal("application context did not restore after its preview")
	}
}
