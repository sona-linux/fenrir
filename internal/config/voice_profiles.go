// Copyright (c) 2026 Storm Dragon
// SPDX-License-Identifier: GPL-3.0-or-later

package config

import "git.stormux.org/storm/screenreader-common/voiceprofiles"

func Primary_voice(settings Settings) voiceprofiles.Profile {
	s := settings.Presentation.Speech
	p := voiceprofiles.Profile{Driver: s.Driver, Module: s.Module, Language: s.Language, Voice: s.Voice, Rate: s.Rate, Pitch: s.Pitch, Volume: s.Volume}
	if s.Driver != "speech-dispatcher" {
		p.Module = ""
		p.Language = ""
		p.Voice = ""
		p.Device = s.HardwareDevice
		p.BaudRate = s.HardwareBaudRate
		if s.Driver == "dectalk-usb" {
			p.Device = ""
			p.BaudRate = 0
		}
	}
	return p
}

func Apply_primary_voice(settings Settings, p voiceprofiles.Profile) (Settings, error) {
	if err := p.Normalize().Validate(); err != nil {
		return settings, err
	}
	s := settings.Presentation.Speech
	s.Driver = p.Driver
	s.Module = p.Module
	s.Language = p.Language
	s.Voice = p.Voice
	s.Rate = p.Rate
	s.Pitch = p.Pitch
	s.Volume = p.Volume
	if p.Driver != "speech-dispatcher" {
		s.HardwareDevice = p.Device
		s.HardwareBaudRate = p.BaudRate
	}
	settings.Presentation.Speech = s
	return settings, settings.Validate()
}
