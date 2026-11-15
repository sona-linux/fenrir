// Copyright (c) 2026 Storm Dragon
// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"log/slog"
	"time"

	"git.stormux.org/storm/fenrir/internal/config"
	"git.stormux.org/storm/fenrir/internal/speech"
)

// speechPreview lets the Fenrir Menu speak with its unsaved voice. The event
// loop owns every field. One candidate is prepared at a time; newer form
// values replace the queued one. Closing the menu, or committing a save,
// returns the transport to the live settings.
type speechPreview struct {
	active     bool
	busy       bool
	selection  config.Speech
	parameters speech.Parameters
	queued     *config.Speech
	announce   string
	idle       []func()
	results    chan speechPreviewResult
}

type speechPreviewResult struct {
	selected config.Speech
	err      error
}

func previewable_selection(driverID string) bool {
	driver, err := speech.Find_driver(driverID)
	return err == nil && !driver.Hardware && driver.Voices != nil
}

// preview_menu_speech applies unsaved menu values to the running voice.
// Hardware synthesizers keep their explicit voice test instead.
func (a *application) preview_menu_speech(selected config.Speech) {
	live := a.settings.live
	if !a.settings.speechAvailable || a.speechPending || a.saver.busy || selected.Driver != live.Presentation.Speech.Driver {
		return
	}
	parameters := speech.Parameters{Rate: selected.Rate, Pitch: selected.Pitch, Volume: selected.Volume}
	if parameters.Validate() != nil {
		return
	}
	preview := &a.preview
	if !preview.active {
		preview.active = true
		preview.selection = live.Presentation.Speech
		preview.parameters = speech_parameters(live)
	}
	if parameters != preview.parameters {
		preview.parameters = parameters
		a.voice.Configure(parameters)
	}
	if previewable_selection(selected.Driver) {
		a.preview_selection(selected)
	}
}

func (a *application) preview_selection(selected config.Speech) {
	preview := &a.preview
	if preview.busy {
		preview.queued = &selected
		return
	}
	if same_speech_selection(selected, preview.selection) {
		return
	}
	preview.busy = true
	go func() {
		prepared, err := a.prepareSpeech(selected)
		if err == nil {
			err = a.replace_speech(prepared)
		}
		select {
		case preview.results <- speechPreviewResult{selected: selected, err: err}:
		case <-a.ctx.Done():
		}
	}()
}

func (a *application) speech_preview_result(result speechPreviewResult) {
	preview := &a.preview
	preview.busy = false
	if result.err == nil {
		preview.selection = result.selected
	} else {
		slog.Warn("speech preview unavailable", "error", result.err, "at", time.Now())
	}
	if queued := preview.queued; queued != nil {
		preview.queued = nil
		a.preview_selection(*queued)
	}
	if preview.busy {
		return
	}
	if announce := preview.announce; announce != "" {
		preview.announce = ""
		a.voice.Say(announce)
	}
	if same_speech_selection(preview.selection, a.settings.live.Presentation.Speech) &&
		preview.parameters == speech_parameters(a.settings.live) {
		preview.active = false
	}
	idle := preview.idle
	preview.idle = nil
	for _, run := range idle {
		run()
	}
}

// restore_speech_preview returns the running voice to the live settings.
func (a *application) restore_speech_preview() {
	preview := &a.preview
	if !preview.active {
		return
	}
	live := a.settings.live
	if parameters := speech_parameters(live); parameters != preview.parameters {
		preview.parameters = parameters
		a.voice.Configure(parameters)
	}
	if previewable_selection(preview.selection.Driver) {
		a.preview_selection(live.Presentation.Speech)
	}
	if !preview.busy && same_speech_selection(preview.selection, live.Presentation.Speech) {
		preview.active, preview.queued = false, nil
	}
}

// after_speech_preview runs work once no preview candidate is in flight, so a
// save's own transport replacement cannot be overtaken by an older preview.
func (a *application) after_speech_preview(run func()) bool {
	if !a.preview.busy {
		return false
	}
	a.preview.idle = append(a.preview.idle, run)
	return true
}

// defer_preview_speech keeps only the newest menu announcement until the
// candidate connection is speaking.
func (a *application) defer_preview_speech(text string) bool {
	if !a.preview.busy {
		return false
	}
	a.preview.announce = text
	return true
}
