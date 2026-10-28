// Copyright (c) 2026 Storm Dragon
// SPDX-License-Identifier: GPL-3.0-or-later

package config

import (
	"fmt"
	"path/filepath"
	"testing"
)

func TestSpellcheckDefaultsMigrationAndDisabledPersistence(t *testing.T) {
	for _, version := range []int{1, 2, 3} {
		settings, err := Decode([]byte(fmt.Sprintf("version=%d\n", version)))
		if err != nil || !settings.Reading.Spellcheck || !settings.Reading.SpellcheckSound || settings.Reading.SpellcheckReadWord || settings.Reading.SpellcheckSayMisspelled {
			t.Fatal(version, settings.Reading, err)
		}
		settings.Reading.Spellcheck = false
		settings.Reading.SpellcheckReadWord = true
		settings.Reading.SpellcheckSayMisspelled = true
		settings.Reading.SpellcheckSound = false
		path := filepath.Join(t.TempDir(), "settings.toml")
		if err := Save(path, settings); err != nil {
			t.Fatal(err)
		}
		saved, _, err := Load(path, nil)
		if err != nil || saved.Reading != settings.Reading {
			t.Fatal(saved.Reading, err)
		}
	}
}
