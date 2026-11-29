// Fenrir console screen reader.
// Copyright (c) 2026 Storm Dragon
// SPDX-License-Identifier: GPL-3.0-or-later
//
// This program is free software: you can redistribute it and/or modify it
// under the terms of the GNU General Public License as published by the Free
// Software Foundation, either version 3 of the License, or (at your option)
// any later version.
//
// This program is distributed in the hope that it will be useful, but WITHOUT
// ANY WARRANTY; without even the implied warranty of MERCHANTABILITY or
// FITNESS FOR A PARTICULAR PURPOSE. See the GNU General Public License for
// more details.
//
// You should have received a copy of the GNU General Public License along with
// this program. If not, see <https://www.gnu.org/licenses/gpl-3.0.html>.

package app

import (
	"errors"
	"fmt"
	"time"

	"git.stormux.org/storm/fenrir/internal/diagnostic"
	"git.stormux.org/storm/fenrir/internal/i18n"
	"git.stormux.org/storm/fenrir/internal/presentation"
	"git.stormux.org/storm/fenrir/internal/screen"
	"git.stormux.org/storm/fenrir/internal/spellcheck"
)

func (a *application) readScreen() error {
	started := time.Now()
	snapshot, err := a.source.Read()
	diagnostic.Timing("screen capture", started)
	if errors.Is(err, screen.ErrChanged) {
		return nil
	}
	if err != nil {
		return err
	}
	a.shareNotificationHistory(snapshot.Terminal, snapshot.Active)
	if a.lastTerminal == 0 {
		if snapshot.Active {
			a.present(i18n.T("Start Fenrir"), presentation.Ready)
		} else {
			a.play(presentation.Ready)
		}
	}
	sessionChanged := a.lastTerminal != 0 && (snapshot.Terminal != a.lastTerminal || snapshot.Active != a.lastActive)
	if a.lastTerminal != 0 && (sessionChanged || snapshot.Generation != a.lastGeneration || snapshot.Rows != a.lastRows || snapshot.Cols != a.lastCols) {
		a.spellSession++
	}
	if a.cues != nil && (sessionChanged || a.lastTerminal != 0 &&
		(snapshot.Generation != a.lastGeneration || snapshot.Rows != a.lastRows || snapshot.Cols != a.lastCols)) {
		a.cues.ClearProgress()
	}
	if sessionChanged {
		a.voice.Interrupt()
		a.ui.close()
		a.clipboards.sessionChanged(snapshot.Terminal)
		if a.options.ScriptRunner != nil {
			a.scriptGeneration = a.options.ScriptRunner.Cancel()
		}
	}
	a.clipboards.terminal = snapshot.Terminal
	a.lastSnapshot = snapshot
	frame, ready := a.observeOverride(snapshot)
	if !ready {
		a.lastTerminal, a.lastActive = snapshot.Terminal, snapshot.Active
		a.lastGeneration, a.lastRows, a.lastCols = snapshot.Generation, snapshot.Rows, snapshot.Cols
		a.lastNumLock = snapshot.NumLock
		return nil
	}
	updated := time.Now()
	output := a.engine.UpdateApplication(snapshot, frame)
	if a.options.Spellcheck != nil && a.settings.live.Reading.Spellcheck && !a.ui.active && !a.muted && !a.temporarySilence {
		for _, word := range a.engine.CompletedWords() {
			a.options.Spellcheck.Submit(spellcheck.Request{Operation: spellcheck.Automatic, Word: word, Generation: a.spellSession, Revision: a.spellFeedback})
		}
	}
	restoreLine := a.prompts.Observe(a.engine.AutomaticSnapshot())
	restored := a.temporarySilence && !a.muted && !a.ui.active && restoreLine != ""
	if restored {
		a.temporarySilence = false
		a.present(i18n.T("Speech restored"), presentation.SpeechOn)
		if a.engine.AutomaticReading() {
			a.present(restoreLine, "")
		}
	}
	diagnostic.Timing("screen processing", updated)
	soundAvailable := a.cues != nil
	if player, ok := a.cues.(interface{ Available() bool }); ok {
		soundAvailable = player.Available()
	}
	diagnostic.Record("reader presentation", "terminal", snapshot.Terminal, "generation", snapshot.Generation,
		"messages", len(output), "ui_active", a.ui.active, "temporary_silence", a.temporarySilence,
		"muted", a.muted, "speech_available", a.settings.live.Presentation.Speech.Enabled,
		"progress_enabled", a.settings.live.Presentation.Progress.Enabled, "sound_enabled", a.settings.live.Presentation.Sound.Enabled, "sound_available", soundAvailable)
	// VT sounds remain available while automatic reading is disabled.
	if sessionChanged && snapshot.Active && len(output) == 0 {
		a.play(presentation.TTYChanged)
	}
	if !a.ui.active && !restored {
		for _, message := range output {
			if message.Attributes != nil {
				a.presentAttributes(message)
			} else if message.Indentation != nil {
				a.presentIndentation(message)
			} else if message.Character != nil && !a.temporarySilence {
				a.voice.sayCharacter(*message.Character)
			} else {
				a.present(message.Text, message.Cue)
			}
		}
	}
	a.lastTerminal, a.lastActive = snapshot.Terminal, snapshot.Active
	a.lastGeneration, a.lastRows, a.lastCols = snapshot.Generation, snapshot.Rows, snapshot.Cols
	a.lastNumLock = snapshot.NumLock
	a.playProgress()
	return nil
}

func (a *application) pollInput(inputReady bool) error {
	tty, active, numLock, err := a.source.State()
	if err != nil {
		return err
	}
	changed := tty != a.lastTerminal || active != a.lastActive
	if changed {
		if err := a.readScreen(); err != nil {
			return err
		}
		active, numLock = a.lastActive, a.lastNumLock
	}
	if inputReady || changed {
		if err := a.keyboards.Poll(active, numLock, a.handleInput); err != nil {
			return err
		}
	}
	a.applyPendingModifiers()
	return nil
}

func (a *application) screenEvent(err error) error {
	if err != nil {
		return fmt.Errorf("screen watcher failed: %w", err)
	}
	// Interrupt for any pending key before presenting the resulting
	// screen echo. This prevents that same key from canceling its echo
	// just because the kernel reported screen readiness first.
	select {
	case err := <-a.keyboards.Events():
		if err != nil {
			return fmt.Errorf("keyboard watcher failed: %w", err)
		}
		if err := a.pollInput(true); err != nil {
			return err
		}
	default:
	}
	if a.quitting {
		return nil
	}
	previousTTY, previousText := a.lastTerminal, a.lastActive
	if err := a.readScreen(); err != nil {
		return err
	}
	if previousTTY != a.lastTerminal || previousText != a.lastActive {
		if err := a.keyboards.Poll(a.lastActive, a.lastNumLock, a.handleInput); err != nil {
			return err
		}
	}
	return nil
}
