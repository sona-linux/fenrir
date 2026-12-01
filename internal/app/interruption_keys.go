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
	"git.stormux.org/storm/fenrir/internal/i18n"
	"git.stormux.org/storm/fenrir/internal/input"
	"git.stormux.org/storm/fenrir/internal/preferences"
	"git.stormux.org/storm/screenreader-common/internalui"
	"git.stormux.org/storm/screenreader-common/interruption"
)

// interruptionRecording owns every captured key until Control+Enter or
// Control+Escape, so Tab, Enter, Space and Escape can be recorded.
type interruptionRecording struct {
	recorder *interruption.Recorder
	session  *internalui.Session
}

// interruptsSpeech applies the speech interruption setting to keys passed to
// the console. Reader commands and the Fenrir menu keep interrupting.
func (a *application) interruptsSpeech(decision input.Decision) bool {
	if a.ui.active || !decision.Forward || decision.Code == 0 {
		return decision.Interrupt
	}
	return a.settings.live.Keyboard.Interruption.ShouldInterrupt(input.KeysymName(decision.Code))
}

func (ui *internalUI) startInterruptionRecording(session *internalui.Session) {
	ui.recording = &interruptionRecording{recorder: interruption.NewRecorder(), session: session}
	ui.say(i18n.T(interruption.Instructions()))
}

// handleRecording reports whether recording consumed the decision.
func (ui *internalUI) handleRecording(decision input.Decision) bool {
	recording := ui.recording
	if recording == nil {
		return false
	}
	if ui.session != recording.session {
		ui.recording = nil
		return false
	}
	var result interruption.Result
	switch {
	case decision.Learn != nil:
		name := input.KeysymName(decision.Learn.Code)
		if name == "" {
			ui.say(i18n.T("This key cannot be recorded"))
			return true
		}
		result = recording.recorder.Press(name, controlOnly(decision.Learn.Held))
	case decision.Released != 0:
		result = recording.recorder.Release(input.KeysymName(decision.Released))
	default:
		return true // Repeats and other key events stay with the recorder.
	}
	switch result.Step {
	case interruption.Recorded:
		ui.say(i18n.T(interruption.KeyLabel(result.Key)))
	case interruption.NeedKey:
		ui.say(i18n.T(interruption.NeedKeyMessage()))
	case interruption.Cancelled:
		ui.recording = nil
		ui.say(i18n.T("Recording cancelled") + ". " + recording.session.Describe())
	case interruption.Finished:
		ui.recording = nil
		keys := recording.recorder.Keys()
		preferences.SetInterruptionKeys(recording.session, keys)
		if ui.changed != nil {
			ui.changed(recording.session)
		}
		ui.say(i18n.T("Recording finished") + ". " + recording.session.Describe())
	}
	return true
}

func controlOnly(held []uint16) bool {
	if len(held) == 0 {
		return false
	}
	for _, key := range held {
		if key != input.KeyCtrl && key != input.KeyRightCtrl {
			return false
		}
	}
	return true
}
