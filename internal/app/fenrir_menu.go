// Fenrir console screen reader.
// Copyright (c) 2026 Storm Dragon
// SPDX-License-Identifier: GPL-3.0-or-later
//
// This program is free software: you can redistribute it and/or modify it
// under the terms of the GNU General Public License as published by the Free
// Software Foundation, either version 3 of the License, or (at your option)
// any later version.
//
// This program is distributed in the hope that it will be useful, but WITHOUT
// ANY WARRANTY; without even the implied warranty of MERCHANTABILITY or
// FITNESS FOR A PARTICULAR PURPOSE. See the GNU General Public License for
// more details.
//
// You should have received a copy of the GNU General Public License along with
// this program. If not, see <https://www.gnu.org/licenses/gpl-3.0.html>.

package app

import (
	"context"
	"errors"
	"git.stormux.org/storm/fenrir/internal/config"
	"git.stormux.org/storm/fenrir/internal/i18n"
	"git.stormux.org/storm/fenrir/internal/interaction"
	"git.stormux.org/storm/fenrir/internal/preferences"
)

func (ui *internalUI) open_settings(settings config.Settings, path string, liveQuick ...config.Settings) {
	ui.open_settings_context(settings, path, nil, preferences.MenuTitle, "", liveQuick...)
}

func (ui *internalUI) open_application_settings(settings config.Settings, path string, base config.Settings, name string) {
	ui.open_settings_context(settings, path, &base, i18n.Format("{0} application settings", name), i18n.Format("{0} application settings saved.", name))
}

func (ui *internalUI) open_settings_context(settings config.Settings, path string, applicationBase *config.Settings, title string, savedMessage string, liveQuick ...config.Settings) {
	generation, err := ui.begin(title)
	if err != nil {
		ui.failed("Could not open Fenrir Menu: {0}", err)
		return
	}
	if ui.previewSpelling != nil {
		ui.onClosed = func() { ui.previewSpelling(settings.Reading) }
		ui.changed = func(session *interaction.Session) {
			values := session.Values()
			draft := settings.Reading
			draft.Spellcheck = values["reading.spellcheck"].Checked
			draft.SpellcheckReadWord = values["reading.spellcheck_read_word"].Checked
			draft.SpellcheckSayMisspelled = values["reading.spellcheck_say_misspelled"].Checked
			draft.SpellcheckSound = values["reading.spellcheck_sound"].Checked
			ui.previewSpelling(draft)
		}
	}
	previewChanged := ui.changed
	speechOverride := ui.speechOverride
	go func() {
		var doc *config.Document
		var err error
		if applicationBase != nil {
			doc, err = config.Open_application_document(path, *applicationBase)
			if err == nil {
				doc.Settings = settings
			}
		} else {
			doc, err = config.Open_document(path, settings)
		}
		if err != nil {
			ui.post(uiUpdate{generation: generation, close: true, speech: i18n.Format("Could not open Fenrir Menu: {0}", err.Error())})
			return
		}
		if doc.Settings.Keyboard.FenrirKeys == nil && settings.Keyboard.FenrirKeys != nil {
			doc.Settings.Keyboard.FenrirKeys = append([]string(nil), settings.Keyboard.FenrirKeys...)
		}
		if len(liveQuick) != 0 {
			copy_quick_settings(&doc.Settings, liveQuick[0])
		}
		if speechOverride != nil && speechOverride.Driver == doc.Settings.Presentation.Speech.Driver {
			copy_speech_selection(&doc.Settings.Presentation.Speech, *speechOverride)
		}
		var discovery preferences.Discovery
		if ui.discoverChoices != nil {
			discovery = ui.discoverChoices(doc.Settings)
		}
		var session *interaction.Session
		if applicationBase != nil {
			session, err = preferences.New_application_session(doc.Settings, doc.Order, title, discovery.Choices(doc.Settings))
		} else {
			session, err = preferences.New_session(doc.Settings, doc.Order, discovery.Choices(doc.Settings))
		}
		if err != nil {
			ui.post(uiUpdate{generation: generation, close: true, speech: i18n.Format("Could not open Fenrir Menu: {0}", err.Error())})
			return
		}
		readSettings := preferences.Settings
		if applicationBase != nil {
			readSettings = preferences.Application_settings
		}
		previous := doc.Settings
		catalogs := map[string]preferences.Discovery{previous.Presentation.Speech.Driver: discovery}
		pending := map[string]bool{}
		var tested config.Speech
		var testSequence uint64
		changed := func(session *interaction.Session) {
			if previewChanged != nil {
				previewChanged(session)
			}
			if ui.cancelTest != nil {
				draft, err := readSettings(session, doc.Settings)
				if err != nil || draft.Presentation.Speech != tested {
					ui.stop_test()
				}
			}
			if !discovery.Refresh_speech(session, &previous) {
				return
			}
			driverID := previous.Presentation.Speech.Driver
			if cached, ok := catalogs[driverID]; ok {
				discovery = cached
				discovery.Refresh_catalog(session, previous)
				return
			}
			discovery = preferences.Discovery{Driver: driverID}
			// Leave hidden selections alone. An uncached backend starts with
			// the existing default/saved choices until its worker returns.
			if pending[driverID] || ui.discoverChoices == nil {
				return
			}
			pending[driverID] = true
			discover := ui.discoverChoices
			go func(selected config.Settings) {
				result := discover(selected)
				ui.post(uiUpdate{generation: generation, apply: func() {
					if ui.session != session {
						return
					}
					delete(pending, driverID)
					catalogs[driverID] = result
					if previous.Presentation.Speech.Driver != driverID {
						return
					}
					discovery = result
					discovery.Refresh_catalog(session, previous)
					if ui.catalog != nil {
						ui.catalog(result)
					}
				}})
			}(previous)
		}
		var action func(string, *interaction.Session)
		action = func(name string, session *interaction.Session) {
			if name == "test-synthesizer" {
				draft, err := readSettings(session, doc.Settings)
				if err != nil {
					ui.test_failed(err)
					return
				}
				ui.stop_test()
				testSequence++
				sequence := testSequence
				testCtx, cancel := context.WithCancel(ui.ctx)
				ui.cancelTest = cancel
				tested = draft.Presentation.Speech
				previousDone := ui.testDone
				done := make(chan struct{})
				ui.testDone = done
				runTest := ui.testSpeech
				ui.voice.Say(i18n.T("Testing voice"))
				ui.testWorkers.Add(1)
				go func(selected config.Speech) {
					defer ui.testWorkers.Done()
					defer close(done)
					defer cancel()
					if previousDone != nil {
						select {
						case <-previousDone:
						case <-testCtx.Done():
							return
						}
					}
					err := runTest(testCtx, selected, settings.Presentation.Speech)
					update := uiUpdate{generation: generation, apply: func() {
						if ui.session != session || sequence != testSequence {
							return
						}
						ui.cancelTest = nil
						if err != nil && !errors.Is(err, context.Canceled) {
							ui.test_failed(err)
						}
					}}
					select {
					case ui.updates <- update:
					case <-testCtx.Done():
					}
				}(tested)
				return
			}
			if name != "save" {
				return
			}
			draft, err := readSettings(session, doc.Settings)
			if err != nil {
				ui.failed("Could not save settings: {0}", err)
				return
			}
			ui.stop_test()
			if ui.saveSettings(doc, draft, func(err error) {
				if err != nil {
					ui.update(uiUpdate{generation: generation, session: session, action: action, speech: i18n.Format("Could not save settings: {0}", err.Error())})
					return
				}
				if ui.active && ui.generation == generation {
					ui.onClosed = nil // Successful save commits the form preview.
				}
				ui.update(uiUpdate{generation: generation, close: true})
				if applicationBase != nil {
					ui.voice.Say(savedMessage)
				}
			}) {
				ui.session = nil
			}
		}
		ui.post(uiUpdate{generation: generation, session: session, action: action, speech: session.Open(), changed: changed, discovery: &discovery})
	}()
}
