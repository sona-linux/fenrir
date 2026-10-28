// Fenrir console screen reader.
// Copyright (c) 2026 Storm Dragon
// SPDX-License-Identifier: GPL-3.0-or-later

package emoji

import (
	"git.stormux.org/storm/fenrir/internal/i18n"
	"strings"
	"testing"

	"git.stormux.org/storm/fenrir/internal/interaction"
)

func TestCategorySelectionAndIndependentSearches(t *testing.T) {
	session, err := New_session()
	if err != nil {
		t.Fatal(err)
	}
	if _, _, ok := Selection(session); ok {
		t.Fatal("tab strip has a selection")
	}
	session.Handle(interaction.Key{Name: "tab"})
	session.Handle(interaction.Key{Text: "j"})
	session.Handle(interaction.Key{Name: "right"})
	if value, _, _ := Selection(session); value != "🇯🇵" {
		t.Fatal("filtered All navigation", value)
	}
	session.Handle(interaction.Key{Name: "tab"})
	session.Handle(interaction.Key{Name: "right"})
	session.Handle(interaction.Key{Name: "right"})
	session.Handle(interaction.Key{Name: "tab"})
	session.Handle(interaction.Key{Text: "c"})
	if value, _, _ := Selection(session); value != "🐱" {
		t.Fatal("Nature selection came from another tab", value)
	}
	session.Handle(interaction.Key{Name: "tab", Shift: true})
	session.Handle(interaction.Key{Name: "left"})
	session.Handle(interaction.Key{Name: "left"})
	session.Handle(interaction.Key{Name: "tab"})
	if value, _, _ := Selection(session); value != "🇯🇵" {
		t.Fatal("All search/selection not retained", value)
	}
	other, err := New_session()
	if err != nil {
		t.Fatal(err)
	}
	other.Handle(interaction.Key{Name: "tab"})
	if value, _, _ := Selection(other); value != "👾" {
		t.Fatal("new session inherited previous search", value)
	}
}

func TestBundledTranslationSearchPreservesEmoji(t *testing.T) {
	previous := i18n.Use(i18n.New(t.TempDir(), "de"))
	t.Cleanup(func() { i18n.Use(previous) })
	session, err := New_session()
	if err != nil {
		t.Fatal(err)
	}
	if got := session.Open(); !strings.HasPrefix(got, "Emoji-Menü. Alle Registerkarte") {
		t.Fatal("untranslated picker", got)
	}
	session.Handle(interaction.Key{Name: "tab"})
	session.Handle(interaction.Key{Text: "Schmetter"})
	if value, label, ok := Selection(session); !ok || value != "🦋" || label != "Butterfly" {
		t.Fatalf("localized search changed identity: %q %q %v", value, label, ok)
	}
}
