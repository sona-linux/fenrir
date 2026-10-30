// Copyright (c) 2026 Storm Dragon
// SPDX-License-Identifier: GPL-3.0-or-later

package config

import (
	"path/filepath"
	"testing"
)

func TestHardwareSettingsRoundTripWithoutAccessingDevice(t *testing.T) {
	for _, driver := range []string{"dectalk", "dectalk-usb", "litetalk", "doubletalk", "tripletalk"} {
		settings := Defaults()
		settings.Presentation.Speech.Driver = driver
		settings.Presentation.Speech.HardwareDevice = "/dev/fixture-synth"
		settings.Presentation.Speech.HardwareBaudRate = 19200
		path := filepath.Join(t.TempDir(), "settings.toml")
		if err := Save(path, settings); err != nil {
			t.Fatal(driver, err)
		}
		loaded, _, err := Load(path, nil)
		if err != nil || loaded.Presentation.Speech != settings.Presentation.Speech {
			t.Fatal(driver, loaded, err)
		}
		loaded.Presentation.Speech.Voice = "unsupported"
		if err := loaded.Validate(); err == nil {
			t.Fatal("unsupported voice accepted", driver)
		}
	}
}
