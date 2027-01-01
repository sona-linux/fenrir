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

package preferences

import (
	"fmt"

	"git.stormux.org/storm/fenrir/internal/config"
	"git.stormux.org/storm/screenreader-common/internalui"
	"git.stormux.org/storm/screenreader-common/interruption"
)

// RecordInterruptionAction is the button action the host answers by
// capturing keys with interruption.Recorder.
const RecordInterruptionAction = "record-interruption-keys"

const (
	interruptionTab    = "keyboard"
	interruptionMode   = "interruption.mode"
	interruptionRecord = "interruption.record"
	interruptionKeys   = "interruption.keys"
)

func interruptionControls(settings interruption.Settings) []internalui.Control {
	mode := internalui.Control{ID: interruptionMode, Label: "Keys that interrupt speech", Group: "Speech interruption", Kind: internalui.ComboBox}
	for index, choice := range interruption.Modes() {
		mode.Choices = append(mode.Choices, internalui.Choice{ID: choice.ID, Label: choice.Label})
		if choice.ID == settings.Mode {
			mode.Selected = index
		}
	}
	custom := settings.Mode == interruption.Custom
	return []internalui.Control{
		mode,
		{ID: interruptionRecord, Label: "Record interruption keys", Group: "Speech interruption", Kind: internalui.Button, Action: RecordInterruptionAction, Hidden: !custom},
		{ID: interruptionKeys, Label: "Defined interruption keys", Group: "Speech interruption", Kind: internalui.List, Choices: keyChoices(settings.Keys), Hidden: !custom},
	}
}

func keyChoices(keys []string) []internalui.Choice {
	if len(keys) == 0 {
		return []internalui.Choice{{ID: "", Label: interruption.NoKeysLabel()}}
	}
	choices := make([]internalui.Choice, 0, len(keys))
	for _, key := range keys {
		choices = append(choices, internalui.Choice{ID: key, Label: interruption.KeyLabel(key)})
	}
	return choices
}

// RefreshInterruption shows the recording controls only for defined keys.
func RefreshInterruption(session *internalui.Session) {
	custom := selectedMode(session.Values()) == interruption.Custom
	session.SetHidden(interruptionTab, interruptionRecord, !custom)
	session.SetHidden(interruptionTab, interruptionKeys, !custom)
}

// SetInterruptionKeys replaces the draft list after a finished recording.
func SetInterruptionKeys(session *internalui.Session, keys []string) {
	selected := ""
	if len(keys) > 0 {
		selected = keys[0]
	}
	session.ReplaceChoices(interruptionTab, interruptionKeys, keyChoices(keys), selected)
}

func selectedMode(values map[string]internalui.Control) string {
	control, ok := values[interruptionTab+"."+interruptionMode]
	if !ok || control.Selected < 0 || control.Selected >= len(control.Choices) {
		return ""
	}
	return control.Choices[control.Selected].ID
}

func interruptionSettings(values map[string]internalui.Control, base *config.Settings) error {
	mode := selectedMode(values)
	list, ok := values[interruptionTab+"."+interruptionKeys]
	if mode == "" || !ok {
		return fmt.Errorf("missing speech interruption controls")
	}
	keys := []string{}
	for _, choice := range list.Choices {
		if choice.ID != "" {
			keys = append(keys, choice.ID)
		}
	}
	base.Keyboard.Interruption = interruption.Settings{Mode: mode, Keys: keys}
	return nil
}
