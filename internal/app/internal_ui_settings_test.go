// Copyright (c) 2026 Storm Dragon
// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"strings"
	"testing"

	"git.stormux.org/storm/fenrir/internal/config"
	"git.stormux.org/storm/fenrir/internal/interaction"
)

func TestInternalUIMenuSaveAndCancel(t *testing.T) {
	a, voice := persistence_application(t, true)
	for _, save := range []bool{false, true} {
		a.open_settings()
		receive_ui(t, a.ui)
		for count := 0; a.ui.session.Describe() != "Internal UI tab"; count++ {
			if count > 20 {
				t.Fatal("Internal UI tab missing")
			}
			a.ui.handle(interaction.Key{Name: "right"})
		}
		for range 2 {
			a.ui.handle(interaction.Key{Name: "tab"})
			a.ui.handle(interaction.Key{Name: "space"})
		}
		if save {
			a.ui.action("save", a.ui.session)
			a.settings_save_result(committed_menu_result(t, a))
		} else {
			a.ui.handle(interaction.Key{Name: "escape"})
		}
		loaded, _, err := config.Load(a.options.ConfigPath, nil)
		want := config.InternalUI{AnnounceGridCoordinates: !save, AnnounceItemPosition: !save}
		if err != nil || loaded.InternalUI != want || a.settings.live.InternalUI != want {
			t.Fatal("save/cancel diverged", loaded.InternalUI, a.settings.live.InternalUI, err)
		}
		a.ui.open_emoji(a.clipboards)
		a.ui.handle(interaction.Key{Name: "tab"})
		got := voice.messages[len(voice.messages)-1]
		if strings.Contains(got, "row 1, column 1") != !save || strings.Contains(got, "1 of ") != !save {
			t.Fatal("Emoji did not use saved grid preferences", got)
		}
		a.ui.handle(interaction.Key{Name: "escape"})
	}
}
