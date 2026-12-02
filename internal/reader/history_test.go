// Copyright (c) 2026 Storm Dragon
// SPDX-License-Identifier: GPL-3.0-or-later

package reader

import (
	"reflect"
	"slices"
	"testing"
	"time"

	"git.stormux.org/storm/fenrir/internal/applicationoverrides"
	"git.stormux.org/storm/fenrir/internal/command"
	"git.stormux.org/storm/fenrir/internal/presentation"
	"git.stormux.org/storm/fenrir/internal/screen"
)

func historySnapshot(line string) screen.Snapshot {
	result := screen.Snapshot{Terminal: 2, Active: true, Cols: 80, Rows: 2, Y: 1, X: len([]rune(line)), Cells: make([]rune, 160)}
	for index := range result.Cells {
		result.Cells[index] = ' '
	}
	copy(result.Line(0), []rune("game output"))
	copy(result.Line(1), []rune(line))
	return result
}

func historyInput(r *Reader) {
	r.NoteInput(true, false, false)
	r.NoteHistory()
}

func TestHistoryReadsWholeCommandAndStripsOnlyKnownUnchangedPrompts(t *testing.T) {
	for _, trial := range []struct {
		name, before, after, want string
	}{
		{"plain", "/ooc hello person2", "/ooc hello person1", "/ooc hello person1"},
		{"dollar", "$ /ooc hello person2", "$ /ooc hello person1", "/ooc hello person1"},
		{"root", "# /ooc hello person2", "# /ooc hello person1", "/ooc hello person1"},
		{"shell", "Username@host:~$ /ooc hello person2", "Username@host:~$ /ooc hello person1", "/ooc hello person1"},
		{"brackets", "[Username@host ~]$ /ooc hello person2", "[Username@host ~]$ /ooc hello person1", "/ooc hello person1"},
		{"mud", "<100hp 50mp> /ooc hello person2", "<100hp 50mp> /ooc hello person1", "<100hp 50mp> /ooc hello person1"},
		{"literal markers", "/ooc #room costs $5 person2", "/ooc #room costs $5 person1", "/ooc #room costs $5 person1"},
		{"shell markers in command", "$ echo $PATH # comment2", "$ echo $PATH # comment1", "echo $PATH # comment1"},
		{"changed prefix", "Username@host1$ echo old", "Username@host2$ echo new", "Username@host2$ echo new"},
		{"unicode", "$ /ooc café person2", "$ /ooc café person1", "/ooc café person1"},
		{"shorter", "$ /ooc hello person2", "$ /ooc hello", "/ooc hello"},
		{"longer", "$ /ooc hello", "$ /ooc hello person1", "/ooc hello person1"},
		{"prompt only", "$ /ooc hello", "$ ", "blank"},
		{"blank", "/ooc hello", "", "blank"},
	} {
		t.Run(trial.name, func(t *testing.T) {
			r := New()
			r.ConfigureEcho(false, false, false)
			r.Update(historySnapshot(trial.before))
			historyInput(r)
			next := historySnapshot(trial.after)
			want := presentation.Message{Text: trial.want}
			if trial.want == "blank" {
				want.Cue = presentation.Blank
			}
			if got := r.Update(next); !reflect.DeepEqual(got, []presentation.Message{want}) {
				t.Fatalf("got %+v, want %+v", got, want)
			}
			if got := r.Update(next); len(got) != 0 {
				t.Fatal("unchanged recall repeated", got)
			}
		})
	}
}

func TestHistoryWaitsForRecallAndPreservesConcurrentOutput(t *testing.T) {
	r := New()
	r.ConfigureProgress(true)
	before := historySnapshot("$ echo 20%")
	r.Update(before)
	historyInput(r)
	if got := r.Update(before); len(got) != 0 {
		t.Fatal("read stale command before redraw", got)
	}
	background := historySnapshot("$ echo 20%")
	copy(background.Line(0), []rune("new message"))
	if got := r.Update(background); !reflect.DeepEqual(got, []presentation.Message{{Text: "new message"}}) {
		t.Fatal("background output consumed pending recall", got)
	}
	next := historySnapshot("$ echo 30%")
	copy(next.Line(0), []rune("newer alert"))
	if got := r.Update(next); !reflect.DeepEqual(got, []presentation.Message{{Text: "newer alert"}, {Text: "echo 30%"}}) {
		t.Fatal("lost output or repeated/diffed history", got)
	}
	if _, ok := r.NextProgress(time.Now().Add(time.Second)); ok {
		t.Fatal("recalled percentage became a progress cue")
	}
	// A history key must affect only one replacement, even within its timeout.
	next = historySnapshot("$ echo 40%")
	copy(next.Line(0), []rune("newer alert"))
	if got := r.Update(next); !reflect.DeepEqual(got, []presentation.Message{presentation.CharacterMessage('4')}) {
		t.Fatal("history key leaked into later passive output", got)
	}
}

func TestHistoryDoesNotCaptureOtherNavigationSessionsOrModes(t *testing.T) {
	for _, mode := range []string{"no key", "expired", "other input", "reader command", "vertical", "terminal", "buffer", "resize", "inactive", "bottom right", "automatic off", "cursor off", "highlight", "table", "keep review", "outside window", "live region", "override"} {
		t.Run(mode, func(t *testing.T) {
			r := New()
			before := historySnapshot("$ /ooc person2")
			r.Update(before)
			historyInput(r)
			next := historySnapshot("$ /ooc person1")
			frame := applicationoverrides.Frame{}
			switch mode {
			case "no key":
				r.historyInput = false
			case "expired":
				r.applicationInputAt = time.Now().Add(-time.Second)
			case "other input":
				r.NoteInput(true, false, false)
			case "reader command":
				r.Command(command.Time)
			case "vertical":
				next.Y = 0
			case "terminal":
				next.Terminal++
			case "buffer":
				next.Generation++
			case "resize":
				next.Rows++
				next.Cells = append(next.Cells, slices.Repeat([]rune{' '}, next.Cols)...)
			case "inactive":
				next.Active = false
			case "bottom right":
				next.X = next.Cols - 1
			case "automatic off":
				r.Configure(false, true)
			case "cursor off":
				r.Configure(true, false)
			case "highlight", "table":
				r.ConfigureTracking(mode)
			case "keep review":
				r.ConfigureReview(false, false, false, false)
				r.Command(command.CurrentLine)
				historyInput(r)
			case "outside window":
				if err := r.SetWindow(0, 0, 79, 0); err != nil {
					t.Fatal(err)
				}
				historyInput(r)
			case "live region":
				r.ensureRegions().live[0] = &screen.Region{Left: 0, Top: 1, Right: 79, Bottom: 1}
			case "override":
				frame = applicationoverrides.Frame{Recognized: true, OwnsPresentation: true}
			}
			got := r.UpdateApplication(next, frame)
			if slices.ContainsFunc(got, func(message presentation.Message) bool { return message.Text == "/ooc person1" }) {
				t.Fatal("history bypassed navigation/session/mode policy", got)
			}
			if mode == "automatic off" || mode == "inactive" || mode == "outside window" || mode == "live region" || mode == "override" {
				if len(got) != 0 {
					t.Fatal("history bypassed silence policy", got)
				}
			}
		})
	}
}

func TestHistoryResumesReviewForSameLengthCommands(t *testing.T) {
	r := New()
	r.Update(historySnapshot("$ /ooc person2"))
	r.Command(command.CurrentLine)
	historyInput(r)
	if got := r.Update(historySnapshot("$ /ooc person1")); !reflect.DeepEqual(got, []presentation.Message{{Text: "/ooc person1"}}) || r.review.Active() {
		t.Fatal("same-position recall did not resume tracking", got, r.review.Active())
	}
}

func TestHistoryWithScrollingOutput(t *testing.T) {
	r := New()
	before := fixture("first", "second", "third", "$ /ooc person2")
	before.Y, before.X = 3, 14
	r.Update(before)
	historyInput(r)
	next := fixture("second", "third", "new message", "$ /ooc person1")
	next.Y, next.X = before.Y, before.X
	want := []presentation.Message{{Text: "new message"}, {Text: "/ooc person1"}}
	if got := r.Update(next); !reflect.DeepEqual(got, want) {
		t.Fatal("scroll replayed old output or lost recall", got, want)
	}
}

func TestHistoryIgnoresExcludedChangesOnInputRow(t *testing.T) {
	for _, mode := range []string{"live region", "window"} {
		t.Run(mode, func(t *testing.T) {
			r := New()
			before := historySnapshot("$ /ooc person2   100hp")
			before.X = 14
			r.Update(before)
			if mode == "live region" {
				r.ensureRegions().live[0] = &screen.Region{Left: 17, Top: 1, Right: 79, Bottom: 1}
			} else if err := r.SetWindow(0, 1, 16, 1); err != nil {
				t.Fatal(err)
			}
			historyInput(r)
			background := historySnapshot("$ /ooc person2   200hp")
			background.X = before.X
			if got := r.Update(background); len(got) != 0 {
				t.Fatal("hidden status change spoke stale history", got)
			}
			next := historySnapshot("$ /ooc person1   200hp")
			next.X = before.X
			if got := r.Update(next); !reflect.DeepEqual(got, []presentation.Message{{Text: "/ooc person1"}}) {
				t.Fatal("hidden change consumed recall or leaked status", got)
			}
		})
	}
}
