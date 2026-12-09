// Copyright (c) 2026 Storm Dragon
// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"git.stormux.org/storm/fenrir/internal/command"
	"git.stormux.org/storm/fenrir/internal/config"
	"git.stormux.org/storm/fenrir/internal/input"
	"git.stormux.org/storm/fenrir/internal/presentation"
	"git.stormux.org/storm/fenrir/internal/punctuation"
	"git.stormux.org/storm/fenrir/internal/screen"
)

func TestCopyReviewedCharacterPastesSourceRune(t *testing.T) {
	for _, profile := range []string{"builtin", "default", "fr"} {
		var processor *punctuation.Processor
		if profile != "builtin" {
			var err error
			processor, _, err = punctuation.Load([]string{"../../config/punctuation/" + profile + ".toml"})
			if err != nil {
				t.Fatal(err)
			}
		}
		for _, level := range []string{"none", "all"} {
			for _, muted := range []bool{false, true} {
				for _, char := range "-=?! \tÉ界🙂" {
					t.Run(fmt.Sprintf("%s/%s/muted=%t/%U", profile, level, muted, char), func(t *testing.T) {
						source := &fakeSource{snapshot: screen.Snapshot{Terminal: 2, Active: true, Rows: 1, Cols: 1, Cells: []rune{char}}}
						voice := &fakeVoice{muted: muted}
						worker := &fakeTransfers{}
						settings := config.Defaults()
						settings.Reading.Automatic = false
						settings.Reading.RaisePitchForCapitals = false
						settings.Reading.BeepForCapitals = false
						settings.Reading.SayCapForCapitals = false
						settings.Reading.PunctuationLevel = level
						settings.Presentation.Speech.Enabled = !muted
						settings.Presentation.Sound.Enabled = false
						settings.Clipboard.Sync = false
						keys := &fakeKeys{poll: func(_ bool, handle func(input.Decision)) error {
							voice.messages = nil
							handle(input.Decision{Command: command.CurrentChar, Keypress: true, Interrupt: true})
							want := presentation.Character(char)
							if processor != nil {
								want = processor.Character(char)
							}
							if muted {
								want = ""
							}
							if got := strings.Join(voice.messages, "|"); got != want {
								t.Fatalf("character speech = %q, want %q", got, want)
							}
							for _, id := range []command.ID{command.CopyLastEcho, command.PasteClipboard, command.Quit} {
								handle(input.Decision{Command: id, Keypress: true, Interrupt: true})
							}
							return nil
						}}
						if err := run(context.Background(), source, keys, voice, nil, RunOptions{Settings: settings, Punctuation: processor, Clipboard: worker}); err != nil {
							t.Fatal(err)
						}
						if len(worker.requests) != 1 || worker.requests[0].Command != command.PasteClipboard || worker.requests[0].Text != string(char) {
							t.Fatalf("paste requests = %+v, want one paste containing %q", worker.requests, string(char))
						}
					})
				}
			}
		}
	}
}
