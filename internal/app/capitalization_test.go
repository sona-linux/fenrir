// Copyright (c) 2026 Storm Dragon
// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"fmt"
	"strings"
	"testing"

	"git.stormux.org/storm/fenrir/internal/config"
	"git.stormux.org/storm/fenrir/internal/presentation"
	"git.stormux.org/storm/fenrir/internal/punctuation"
)

type capitalVoice struct {
	fakeVoice
	pitches []int
}

func (v *capitalVoice) Say_with_pitch(text string, pitch int) {
	v.pitches = append(v.pitches, pitch)
	v.Say(text)
}

func TestCapitalChoicesAreIndependentAndKeepOriginalEcho(t *testing.T) {
	processor, _, err := punctuation.Load([]string{"../../config/punctuation/default.toml"})
	if err != nil {
		t.Fatal(err)
	}
	for choices := range 8 {
		t.Run(fmt.Sprint(choices), func(t *testing.T) {
			settings := config.Defaults()
			settings.Reading.RaisePitchForCapitals = choices&1 != 0
			settings.Reading.BeepForCapitals = choices&2 != 0
			settings.Reading.SayCapForCapitals = choices&4 != 0
			voice := &capitalVoice{}
			var cues []presentation.Cue
			echo := &echoSpeaker{Speaker: voice, settings: &settings, punctuation: processor, punctuationLevel: "all", play: func(cue presentation.Cue) bool {
				cues = append(cues, cue)
				return true
			}}
			for _, char := range "EÉeé1?" {
				echo.say_character(char)
			}
			prefix := ""
			if settings.Reading.SayCapForCapitals {
				prefix = "cap "
			}
			want := prefix + "E|" + prefix + "É|e|é|1|question?"
			if got := strings.Join(voice.messages, "|"); got != want {
				t.Fatal(got, want)
			}
			wantPitch, wantBeep := 0, 0
			if settings.Reading.RaisePitchForCapitals {
				wantPitch = 2
			}
			if settings.Reading.BeepForCapitals {
				wantBeep = 2
			}
			if len(voice.pitches) != wantPitch || len(cues) != wantBeep {
				t.Fatal(voice.pitches, cues)
			}
			for _, cue := range cues {
				if cue != presentation.Capital {
					t.Fatal(cue)
				}
			}
			echo.say_character('E', " first character in cell Subject")
			if echo.last != "E first character in cell Subject" {
				t.Fatal("capital indication leaked into clipboard echo", echo.last)
			}
			beforePitch, beforeCues := len(voice.pitches), len(cues)
			echo.Say("ALL CAPS line")
			if len(voice.pitches) != beforePitch || len(cues) != beforeCues {
				t.Fatal("ordinary text triggered character cues")
			}
		})
	}
}

func TestCapitalPitchFollowsLiveNormalPitch(t *testing.T) {
	settings := config.Defaults()
	voice := &capitalVoice{}
	echo := &echoSpeaker{Speaker: voice, settings: &settings}
	for _, trial := range []struct{ normal, capital int }{{0, 60}, {30, 70}, {90, 100}, {-80, 60}} {
		settings.Presentation.Speech.Pitch = trial.normal
		echo.say_character('A')
		if got := voice.pitches[len(voice.pitches)-1]; got != trial.capital {
			t.Fatal(trial, got)
		}
	}
}
