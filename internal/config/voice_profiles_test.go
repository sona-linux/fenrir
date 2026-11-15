// Copyright (c) 2026 Storm Dragon
// SPDX-License-Identifier: GPL-3.0-or-later
package config

import (
	"git.stormux.org/storm/screenreader-common/voiceprofiles"
	"path/filepath"
	"reflect"
	"testing"
)

func TestVoiceProfilesPersistenceAndPrimaryScope(t *testing.T) {
	settings := Defaults()
	p := voiceprofiles.Profile{Name: "Reading", Driver: "speech-dispatcher", Module: "fixture", Voice: "Reader", Language: "es", Rate: 30, Pitch: -5, Volume: 80}
	settings.VoiceProfiles.Profiles = []voiceprofiles.Profile{p}
	path := filepath.Join(t.TempDir(), "settings.toml")
	doc, err := Open_document(path, settings)
	if err != nil {
		t.Fatal(err)
	}
	if err = doc.Save(settings); err != nil {
		t.Fatal(err)
	}
	loaded, _, err := Load(path, nil)
	if err != nil || !reflect.DeepEqual(loaded.VoiceProfiles, settings.VoiceProfiles) {
		t.Fatal(loaded.VoiceProfiles, err)
	}
	original := loaded
	loaded, err = Apply_primary_voice(loaded, p)
	if err != nil || loaded.Presentation.Speech.Voice != "Reader" || loaded.Presentation.Speech.Rate != 30 {
		t.Fatal(loaded, err)
	}
	if !reflect.DeepEqual(loaded.Keyboard, original.Keyboard) || loaded.Reading != original.Reading || loaded.Presentation.Speech.Enabled != original.Presentation.Speech.Enabled {
		t.Fatal("profile changed unrelated settings")
	}
	loaded.VoiceProfiles = loaded.VoiceProfiles.Remove(0)
	doc, err = Open_document(path, loaded)
	if err != nil {
		t.Fatal(err)
	}
	if err = doc.Save(loaded); err != nil {
		t.Fatal(err)
	}
	loaded, _, err = Load(path, nil)
	if err != nil || len(loaded.VoiceProfiles.Profiles) != 0 {
		t.Fatal(loaded.VoiceProfiles, err)
	}
}
