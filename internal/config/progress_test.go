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

package config

import (
	"path/filepath"
	"testing"
)

func TestProgressDefaultsAndPersistence(t *testing.T) {
	for _, version := range []string{"1", "2", "3"} {
		settings, err := Decode([]byte("version=" + version + "\n"))
		if err != nil || !settings.Presentation.Progress.Enabled {
			t.Fatal(version, settings, err)
		}
	}
	settings, err := Decode([]byte("version=3\n[presentation.progress]\nenabled=false\nonly_when_speech_off=true\n"))
	if err != nil || settings.Presentation.Progress.Enabled || !settings.Presentation.Progress.OnlyWhenSpeechOff {
		t.Fatal(settings, err)
	}
	path := filepath.Join(t.TempDir(), "settings.toml")
	if err := Save(path, settings); err != nil {
		t.Fatal(err)
	}
	got, _, err := Load(path, nil)
	if err != nil || got.Presentation.Progress.Enabled || !got.Presentation.Progress.OnlyWhenSpeechOff {
		t.Fatal(got, err)
	}
}
