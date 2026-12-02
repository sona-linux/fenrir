// Copyright (c) 2026 Storm Dragon
// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"context"
	"reflect"
	"slices"
	"testing"
	"time"

	"git.stormux.org/storm/fenrir/internal/command"
	"git.stormux.org/storm/fenrir/internal/config"
	"git.stormux.org/storm/fenrir/internal/input"
	"git.stormux.org/storm/fenrir/internal/screen"
)

func TestHistoryThroughSharedRouter(t *testing.T) {
	for _, key := range []uint16{input.KeyUp, input.KeyDown} {
		for _, mode := range []string{"press", "repeat", "modified", "muted", "speech disabled", "automatic off", "cursor off", "menu"} {
			t.Run(mode+"/"+map[uint16]string{input.KeyUp: "up", input.KeyDown: "down"}[key], func(t *testing.T) {
				router, err := input.NewRouter(input.Layout{Bindings: []input.Binding{{Name: "Quit", Keys: []string{"FENRIR", "Q"}, Command: command.Quit}}})
				if err != nil {
					t.Fatal(err)
				}
				before := "$ /ooc hello person2"
				source := &fakeSource{snapshot: screen.Snapshot{Terminal: 1, Active: true, Rows: 1, Cols: 40, X: len(before), Cells: make([]rune, 40)}, events: make(chan error, 1)}
				for index := range source.snapshot.Cells {
					source.snapshot.Cells[index] = ' '
				}
				copy(source.snapshot.Cells, []rune(before))
				keys := &fakeKeys{events: make(chan error, 1)}
				voice := &fakeVoice{muted: mode == "speech disabled"}
				reads, polls := 0, 0
				source.afterRead = func() {
					reads++
					if reads == 2 {
						keys.events <- nil
					}
				}
				keys.poll = func(_ bool, handle func(input.Decision)) error {
					polls++
					if polls == 1 {
						if mode == "muted" {
							handle(input.Decision{Command: command.Mute, Interrupt: true})
						}
						if mode == "modified" {
							handle(router.Key(0, input.KeyCtrl, 1, false, false))
						}
						if mode == "menu" {
							handle(input.Decision{Command: command.FenrirMenu, Interrupt: true})
						}
						if mode == "repeat" {
							_ = router.Key(0, key, 1, false, false)
							handle(router.Key(0, key, 2, false, false))
						} else {
							handle(router.Key(0, key, 1, false, false))
						}
						// Real application redraws can arrive after key release.
						handle(router.Key(0, key, 0, false, false))
						voice.messages = nil
						source.snapshot.Cells = slices.Clone(source.snapshot.Cells)
						copy(source.snapshot.Cells, []rune("$ /ooc hello person1"))
						source.events <- nil
					} else {
						handle(input.Decision{Command: command.Quit})
					}
					return nil
				}
				settings := config.Defaults()
				settings.Reading.Automatic = mode != "automatic off"
				settings.Reading.CursorEcho = mode != "cursor off"
				settings.Presentation.Speech.Enabled = mode != "speech disabled"
				ctx, cancel := context.WithTimeout(context.Background(), time.Second)
				defer cancel()
				if err := run(ctx, source, keys, voice, nil, RunOptions{Settings: settings}); err != nil || reads != 2 {
					t.Fatal(err, reads)
				}
				var want []string
				switch mode {
				case "press", "repeat":
					want = []string{"/ooc hello person1"}
				case "modified", "cursor off":
					want = []string{"1"}
				case "menu":
					// Menu loading is asynchronous; only assert that it owns input.
					for _, text := range voice.messages {
						if text == "/ooc hello person1" || text == "1" {
							t.Fatal("history escaped active menu", voice.messages)
						}
					}
					return
				}
				if !reflect.DeepEqual(voice.messages, want) {
					t.Fatal("history routing or speech policy", voice.messages, want)
				}
			})
		}
	}
}
