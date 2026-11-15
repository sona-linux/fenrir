// Copyright (c) 2026 Storm Dragon
// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"git.stormux.org/storm/fenrir/internal/config"
	"git.stormux.org/storm/fenrir/internal/i18n"
	"git.stormux.org/storm/fenrir/internal/interaction"
	"git.stormux.org/storm/fenrir/internal/preferences"
	sd "git.stormux.org/storm/screenreader-common/speechdispatcher"
	"git.stormux.org/storm/screenreader-common/voiceprofiles"
)

func (ui *internalUI) manage_profiles(action string, parent *interaction.Session, draft config.Settings, discovery preferences.Discovery, restore func(config.Settings)) {
	ui.profileSequence++
	sequence := ui.profileSequence
	index := -1
	if control, ok := parent.Values()["voice-profiles.profiles"]; ok {
		index = control.Selected
	}
	if action == "remove-profile" {
		draft.VoiceProfiles = draft.VoiceProfiles.Remove(index)
		restore(draft)
		return
	}
	if action == "use-profile" {
		if index < 0 || index >= len(draft.VoiceProfiles.Profiles) {
			return
		}
		next, err := config.Apply_primary_voice(draft, draft.VoiceProfiles.Profiles[index])
		if err != nil {
			ui.failed("Could not select voice profile: {0}", err)
			return
		}
		restore(next)
		return
	}
	p := config.Primary_voice(draft)
	p.Name = ""
	if p.Device == "" {
		p.Device = "/dev/ttyUSB0"
	}
	if p.BaudRate == 0 {
		p.BaudRate = 9600
	}
	if action == "edit-profile" {
		if index < 0 || index >= len(draft.VoiceProfiles.Profiles) {
			return
		}
		p = draft.VoiceProfiles.Profiles[index]
	} else {
		index = -1
	}
	catalog := sd.Catalog{}
	for module, voices := range discovery.Catalog.Voices {
		catalog[module] = voices
	}
	for _, module := range discovery.Catalog.Modules {
		if _, ok := catalog[module]; !ok {
			catalog[module] = nil
		}
	}
	open := func(catalog sd.Catalog) {
		editor := voiceprofiles.New_editor(p, voiceprofiles.Drivers(), catalog)
		child, err := interaction.New_session(editor.Form())
		if err != nil {
			ui.failed("Could not edit voice profiles: {0}", err)
			return
		}
		parent.Close()
		ui.session = child
		ui.returnToParent = func() { restore(draft) }
		ui.changed = func(session *interaction.Session) {
			editor.Refresh_session(session)
			if ui.previewSpeech == nil {
				return
			}
			profile, err := editor.Read(session.Values())
			if err != nil {
				return // An incomplete edit must leave the working voice available.
			}
			if next, err := config.Apply_primary_voice(draft, profile); err == nil {
				ui.previewSpeech(next.Presentation.Speech)
			}
		}
		ui.action = func(name string, session *interaction.Session) {
			if name != "save-profile" {
				return
			}
			profile, err := editor.Read(session.Values())
			if err != nil {
				ui.failed("Could not save voice profile: {0}", err)
				return
			}
			collection, err := draft.VoiceProfiles.Put(index, profile)
			if err != nil {
				ui.failed("Could not save voice profile: {0}", err)
				return
			}
			draft.VoiceProfiles = collection
			restore(draft)
		}
		ui.changed(child)
		ui.say(child.Open())
	}
	// Profiles can select Speech Dispatcher even when the current primary is hardware.
	if discovery.Driver != "speech-dispatcher" && ui.discoverChoices != nil {
		generation := ui.generation
		parent.Close()
		ui.session = nil
		ui.returnToParent = func() { restore(draft) }
		ui.voice.Say(i18n.T("Loading voices"))
		discover := ui.discoverChoices
		go func() {
			selected := draft
			selected.Presentation.Speech.Driver = "speech-dispatcher"
			result := discover(selected)
			ui.post(uiUpdate{generation: generation, apply: func() {
				if ui.profileSequence == sequence && ui.session == nil && ui.returnToParent != nil {
					open(sd.Catalog(result.Catalog.Voices))
				}
			}})
		}()
		return
	}
	open(catalog)
}
