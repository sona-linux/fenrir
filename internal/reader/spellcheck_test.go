// Copyright (c) 2026 Storm Dragon
// SPDX-License-Identifier: GPL-3.0-or-later

package reader

import (
	"git.stormux.org/storm/fenrir/internal/command"
	"git.stormux.org/storm/fenrir/internal/screen"
	"reflect"
	"strings"
	"testing"
)

func spellSnapshot(text string) screen.Snapshot {
	return screen.Snapshot{Terminal: 2, Active: true, Rows: 1, Cols: 80, X: len([]rune(text)), Cells: []rune(text + strings.Repeat(" ", 80-len([]rune(text))))}
}

func TestSpellcheckOnlyUsesConfirmedCompletedWords(t *testing.T) {
	for _, text := range []string{"helo ", "café!", "don't ", "one,two ", "https://example.com ", "foo.bar ", "./program ", "--option "} {
		r := New()
		r.ConfigureEcho(false, false, false)
		before := spellSnapshot("$ ")
		before.X = 2
		r.Update(before)
		for _, char := range text {
			r.NoteInput(true, true, char == ' ')
		}
		after := spellSnapshot("$ " + text)
		after.X = 2 + len([]rune(text))
		r.Update(after)
		want := map[string][]string{"helo ": {"helo"}, "café!": {"café"}, "don't ": {"don't"}, "one,two ": {"one", "two"}}[text]
		if !reflect.DeepEqual(r.CompletedWords(), want) {
			t.Fatal(text, r.CompletedWords(), want)
		}
		r.Update(after)
		if len(r.CompletedWords()) != 0 {
			t.Fatal("repeated unchanged word")
		}
	}
	for _, input := range []bool{false, true} {
		r := New()
		before := spellSnapshot("$ ")
		before.X = 2
		r.Update(before)
		if input {
			for range 8 {
				r.NoteInput(true, true, true)
			}
		}
		r.Update(before)
		if len(r.CompletedWords()) != 0 {
			t.Fatal("password input leaked")
		}
		r.NoteInput(false, false, false)
		after := fixture("$ typo ")
		after.X = 7
		r.Update(after)
		if len(r.CompletedWords()) != 0 {
			t.Fatal("passive output checked")
		}
		r.NoteInput(true, false, false)
		after.X--
		r.Update(after)
		if len(r.CompletedWords()) != 0 {
			t.Fatal("navigation checked")
		}
	}
}

func TestSpellcheckSourceRespectsReviewWithoutMovingCursors(t *testing.T) {
	r := New()
	snapshot := fixture("alpha beta")
	snapshot.X = 7
	r.Update(snapshot)
	if got := r.SpellcheckWord(); got != "beta" || r.review.Active() {
		t.Fatal(got, r.review.Active())
	}
	r.Command(command.PreviousWord)
	if got := r.SpellcheckWord(); got != "alpha" || !r.review.Active() || r.screen.X != 7 {
		t.Fatal(got, r.screen.X)
	}
}
