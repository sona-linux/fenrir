// Copyright (c) 2026 Storm Dragon
// SPDX-License-Identifier: GPL-3.0-or-later

package reader

import (
	"reflect"
	"testing"

	"git.stormux.org/storm/fenrir/internal/command"
	"git.stormux.org/storm/fenrir/internal/presentation"
	"git.stormux.org/storm/fenrir/internal/screen"
)

func gameMessageSnapshot(text string) screen.Snapshot {
	// Match the reproduction: row 0 is replaced while the cursor stays at
	// column 0 of row 66, independently of the displayed message.
	snapshot := screen.Snapshot{Terminal: 1, Active: true, Rows: 67, Cols: 240, Y: 66}
	snapshot.Cells = make([]rune, snapshot.Rows*snapshot.Cols)
	for index := range snapshot.Cells {
		snapshot.Cells[index] = ' '
	}
	copy(snapshot.Line(0), []rune(text))
	return snapshot
}

func TestReplacedGameMessagesReadWholeLine(t *testing.T) {
	for _, name := range []string{"Player", "Joueuré"} {
		for _, input := range []bool{false, true} {
			r := New()
			entered, left := name+" entered the game.", name+" left the game."
			r.Update(gameMessageSnapshot(entered))
			for _, text := range []string{left, entered, left} {
				if input {
					// Game message review need not use shell-history keys.
					r.NoteInput(true, false, false)
				}
				next := gameMessageSnapshot(text)
				if got := r.Update(next); !reflect.DeepEqual(got, []presentation.Message{{Text: text}}) {
					t.Fatalf("input=%v: got %+v, want whole message %q", input, got, text)
				}
				if got := r.Update(next); len(got) != 0 {
					t.Fatal("unchanged message repeated", got)
				}
			}
		}
	}
}

func TestReplacedOutputRespectsReadingPolicy(t *testing.T) {
	for _, mode := range []string{"cursor off", "table", "highlight", "review", "automatic off", "live region", "window"} {
		t.Run(mode, func(t *testing.T) {
			r := New()
			r.Update(gameMessageSnapshot("Player entered the game."))
			switch mode {
			case "cursor off":
				r.Configure(true, false)
			case "table", "highlight":
				r.ConfigureTracking(mode)
			case "review":
				r.Command(command.CurrentLine)
			case "automatic off":
				r.Configure(false, true)
			case "live region":
				r.ensureRegions().live[0] = &screen.Region{Left: 0, Top: 0, Right: 239, Bottom: 0}
			case "window":
				if err := r.SetWindow(0, 1, 239, 66); err != nil {
					t.Fatal(err)
				}
			}
			var want []presentation.Message
			if mode != "automatic off" && mode != "live region" && mode != "window" {
				want = []presentation.Message{{Text: "Player left the game."}}
			}
			if got := r.Update(gameMessageSnapshot("Player left the game.")); !reflect.DeepEqual(got, want) {
				t.Fatalf("got %+v, want %+v", got, want)
			}
			if mode == "review" && !r.review.Active() {
				t.Fatal("passive output displaced review")
			}
		})
	}
}

func TestOutputInsertionsStayIncremental(t *testing.T) {
	for _, trial := range []struct{ before, after, want string }{
		{"Player", "Player entered the game.", "entered the game."},
		{"Player      left.", "Player has  left.", "has"},
		{"Player", "Players", "s"},
	} {
		r := New()
		r.Update(gameMessageSnapshot(trial.before))
		want := presentation.Message{Text: trial.want}
		if chars := []rune(trial.want); len(chars) == 1 {
			want = presentation.CharacterMessage(chars[0])
		}
		if got := r.Update(gameMessageSnapshot(trial.after)); !reflect.DeepEqual(got, []presentation.Message{want}) {
			t.Fatalf("%q -> %q: got %+v, want %+v", trial.before, trial.after, got, want)
		}
	}
}

func TestReplacedOutputDoesNotStripNamesOrSharedSuffixes(t *testing.T) {
	for _, trial := range []struct{ before, after string }{
		{"Player1 left the game.", "Player2 left the game."},
		{"Player entered the game.", "Visitor entered the game."},
		{"[notice] Player entered the game.", "[notice] Player left the game."},
	} {
		r := New()
		r.Update(gameMessageSnapshot(trial.before))
		if got := r.Update(gameMessageSnapshot(trial.after)); !reflect.DeepEqual(got, []presentation.Message{{Text: trial.after}}) {
			t.Fatalf("got %+v, want whole message %q", got, trial.after)
		}
	}
}
