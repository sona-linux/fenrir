// Copyright (c) 2026 Storm Dragon
// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"git.stormux.org/storm/fenrir/internal/command"
	"git.stormux.org/storm/fenrir/internal/config"
	"git.stormux.org/storm/fenrir/internal/control"
	"git.stormux.org/storm/fenrir/internal/input"
	"git.stormux.org/storm/fenrir/internal/punctuation"
	"git.stormux.org/storm/fenrir/internal/screen"
	"git.stormux.org/storm/fenrir/internal/speech"
)

func TestRemoteNormalizedParametersAndAtomicValidation(t *testing.T) {
	base := config.Defaults()
	for _, testCase := range []struct {
		value string
		want  int
	}{
		{"0", -100}, {"0.25", -50}, {"0.499", 0}, {"0.5", 0}, {"0.75", 50}, {"1", 100},
	} {
		updated, err := remote_settings(base, "SET speech#rate="+testCase.value+";speech#pitch="+testCase.value+",speech#volume="+testCase.value)
		if err != nil || speech_parameters(updated) != (speech.Parameters{Rate: testCase.want, Pitch: testCase.want, Volume: testCase.want}) {
			t.Fatal(testCase, updated.Presentation.Speech, err)
		}
	}
	for _, path := range []string{"speech#rate", "speech#pitch", "speech#volume", "sound#volume"} {
		for _, value := range []string{"", "-0.01", "1.01", "80", "NaN", "Inf", "-Inf", "1e999", "invalid"} {
			updated, err := remote_settings(base, "SET speech#enabled=False;screen#ignore_screen=7,8;"+path+"="+value)
			if err == nil || !reflect.DeepEqual(updated, base) {
				t.Fatal("invalid request was not rolled back", path, value, updated, err)
			}
		}
	}
	for _, level := range punctuation.Levels() {
		updated, err := remote_settings(base, "SET general#punctuation_level="+level)
		if err != nil || updated.Reading.PunctuationLevel != level {
			t.Fatal(level, updated.Reading, err)
		}
	}
	for _, level := range []string{"", "ALL", "invalid"} {
		updated, err := remote_settings(base, "SET speech#rate=0.2;general#punctuation_level="+level)
		if err == nil || !reflect.DeepEqual(updated, base) {
			t.Fatal("invalid punctuation partially applied", level, err)
		}
	}
}

func TestRemoteParametersApplyAndSaveWithoutChangingSessionOverrides(t *testing.T) {
	for _, terminalMode := range []bool{false, true} {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		base := config.Defaults()
		path := filepath.Join(t.TempDir(), "settings.toml")
		processor, _, err := punctuation.Load([]string{"../../config/punctuation/default.toml"})
		if err != nil {
			t.Fatal(err)
		}
		voice, sounds := &fakeVoice{}, &fakeSounds{}
		source := &fakeSource{snapshot: screen.Snapshot{Terminal: 1, Active: true, Rows: 1, Cols: 5, Cells: []rune("alpha")}}
		keys := &fakeKeys{poll: func(bool, func(input.Decision)) error { return nil }}
		a, err := new_application(ctx, source, keys, voice, RunOptions{Settings: base, ConfigPath: path, TerminalMode: terminalMode, Sounds: sounds, Punctuation: processor})
		if err != nil {
			t.Fatal(err)
		}
		defer a.ui.close()
		a.handle_input(input.Decision{Command: command.AutoRead})
		a.handle_input(input.Decision{Command: command.Mute})
		// Preserve next-launch menu choices across remote updates and quick save.
		a.settings.saveDraft.Keyboard.Layout = "laptop"
		a.settings.saveDraft.Presentation.Speech.Module = "saved-module"
		request := func(uid int, text string) string {
			replies := make(chan string, 1)
			a.remote_request(control.Request{UID: uid, Text: text, Reply: replies})
			return <-replies
		}
		assignment := "SETTING SET speech#rate=0.75;speech#pitch=0.25;speech#volume=0.8;sound#volume=0.3;general#punctuation_level=all"
		liveBefore, draftBefore := a.settings.live, a.settings.saveDraft
		for _, text := range []string{assignment + ";unknown#setting=True", assignment + ";speech#rate=NaN", assignment + ";general#punctuation_level=bad"} {
			if reply := request(os.Geteuid(), text); reply == "" || !reflect.DeepEqual(liveBefore, a.settings.live) || !reflect.DeepEqual(draftBefore, a.settings.saveDraft) || len(voice.parameters) != 0 || sounds.volume != 0 {
				t.Fatal("rejected request changed runtime state", text, reply)
			}
		}
		if reply := request(os.Geteuid()+1, assignment); reply == "" || len(voice.parameters) != 0 {
			t.Fatal("unauthorized request applied", reply)
		}
		a.settings.live.Remote.EnableSettingsRemote = false
		if reply := request(os.Geteuid(), assignment); reply == "" || len(voice.parameters) != 0 {
			t.Fatal("disabled settings remote applied", reply)
		}
		a.settings.live.Remote.EnableSettingsRemote = true
		if reply := request(os.Geteuid(), assignment); reply != "" {
			t.Fatal(reply)
		}
		if len(voice.parameters) != 1 || voice.parameters[0] != (speech.Parameters{Rate: 50, Pitch: -50, Volume: 60}) || sounds.volume != 0.3 || a.voice.punctuationLevel != "all" {
			t.Fatal("remote values did not reach shared services", voice.parameters, sounds.volume, a.voice.punctuationLevel)
		}
		if !a.muted || a.engine.Automatic_reading() || !a.settings.saveDraft.Presentation.Speech.Enabled || !a.settings.saveDraft.Reading.Automatic {
			t.Fatal("unrelated session overrides changed or became saved defaults")
		}
		// Repeating an identical request does not reconfigure speech/audio.
		if reply := request(os.Geteuid(), assignment); reply != "" || len(voice.parameters) != 1 {
			t.Fatal("identical request reconfigured speech", reply, voice.parameters)
		}
		a.handle_input(input.Decision{Command: command.Mute})
		if reply := request(os.Geteuid(), "COMMAND SAY x#y"); reply != "" || voice.messages[len(voice.messages)-1] != "x hash y" {
			t.Fatal("remote punctuation did not affect subsequent speech", reply, voice.messages)
		}
		a.handle_input(input.Decision{Command: command.SaveSettings})
		a.handle_input(input.Decision{Command: command.Quit})
		if err := a.loop(nil); err != nil || ctx.Err() != nil {
			t.Fatal(err, ctx.Err())
		}
		saved, _, err := config.Load(path, nil)
		if err != nil || speech_parameters(saved) != speech_parameters(a.settings.live) || saved.Presentation.Sound.Volume != 0.3 || saved.Reading.PunctuationLevel != "all" || saved.Keyboard.Layout != "laptop" || saved.Presentation.Speech.Module != "saved-module" || !saved.Reading.Automatic {
			t.Fatal("remote values or next-launch choices lost on save", saved, err)
		}
	}
}
