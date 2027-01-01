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
	"log/slog"
	"strings"
	"time"

	"git.stormux.org/storm/fenrir/internal/command"
	"git.stormux.org/storm/fenrir/internal/config"
	"git.stormux.org/storm/fenrir/internal/diagnostic"
	"git.stormux.org/storm/fenrir/internal/i18n"
	"git.stormux.org/storm/fenrir/internal/input"
	"git.stormux.org/storm/fenrir/internal/presentation"
	"git.stormux.org/storm/fenrir/internal/scripts"
	"git.stormux.org/storm/fenrir/internal/version"
	"git.stormux.org/storm/screenreader-common/datetime"
)

func (a *application) handleInput(decision input.Decision) {
	started := time.Now()
	defer func() { diagnostic.Timing("input action", started, "command", decision.Command) }()
	if a.quitting {
		return
	}
	if decision.Lock != nil {
		a.announceLock(*decision.Lock)
		return
	}
	diagnostic.Record("input decision", "command", decision.Command, "forward", decision.Forward,
		"interrupt", decision.Interrupt, "keypress", decision.Keypress, "typing", decision.Typing, "deletion", decision.Deletion, "history", decision.History,
		"ui_active", a.ui.active)
	interruptSpeech := a.interruptsSpeech(decision)
	if !decision.Interrupt && interruptSpeech {
		a.voice.Interrupt()
	}
	if decision.Interrupt {
		if decision.Forward && !a.ui.active && a.overrideCurrent != nil {
			if observer, ok := a.overrideCurrent.adapter.(interface{ NoteKey(uint16) }); ok {
				observer.NoteKey(decision.Code)
			}
		}
		a.spellFeedback++
		a.engine.ResetProgress()
		if a.cues != nil {
			a.cues.ClearProgress()
		}
		a.clipboards.feedback++
		if interruptSpeech {
			a.voice.Interrupt()
		}
		a.engine.NoteInput(decision.Forward && !a.ui.active, decision.Typing, decision.WordBoundary)
		if decision.Forward && decision.History && !a.ui.active {
			a.engine.NoteHistory()
		}
		if decision.Forward && decision.Deletion && !a.ui.active {
			a.engine.NoteDeletion()
		}
	}
	if decision.Keypress && a.temporarySilence {
		a.temporarySilence = false
		a.present(i18n.T("speech enabled"), presentation.SpeechOn)
	}
	if a.ui.active {
		if a.ui.handleRecording(decision) {
			return
		}
		if a.ui.tutorial != nil {
			if decision.Learn != nil {
				if !decision.Interrupt {
					a.voice.Interrupt()
				}
				a.ui.handleTutorial(*decision.Learn)
			}
		} else if decision.UI != nil {
			a.ui.handle(*decision.UI)
		}
		return
	}
	a.handleCommand(decision.Command)
}

// announceLock speaks a confirmed lock transition. The keyboard adapters send
// one only after observing the state change, never for the key press alone.
func (a *application) announceLock(change input.LockChange) {
	var text string
	switch change.Key {
	case input.KeyCapsLock:
		text = i18n.T("Caps Lock off")
		if change.On {
			text = i18n.T("Caps Lock on")
		}
	case input.KeyNumLock:
		text = i18n.T("Num Lock off")
		if change.On {
			text = i18n.T("Num Lock on")
		}
	case input.KeyScrollLock:
		text = i18n.T("Scroll Lock off")
		if change.On {
			text = i18n.T("Scroll Lock on")
		}
	default:
		return
	}
	a.present(text, "")
}

func (a *application) handleCommand(id command.ID) {
	if (a.overrideTransition || a.profileBusy) && id != "" && id != command.Quit && id != command.Mute {
		a.voice.Say(i18n.T("Settings are busy"))
		return
	}
	if selected := a.overrideCurrent; selected != nil && selected.recognized {
		if result, handled := selected.adapter.Command(id); handled {
			a.present(result.Text, result.Cue)
			return
		}
	}
	switch id {
	case "":
	case command.Help:
		a.ui.openTutorial(a.options.Bindings, a.options.Scripts, a.settings.live.General.ScriptKeys)
	case command.LastNotification:
		a.lastNotification()
	case command.NotificationHistory:
		a.openNotifications()
	case command.Version:
		a.present(i18n.Format("Fenrir screen reader version {0}-{1}", version.Version, version.Channel), "")
	case command.Time:
		text, _ := datetime.FormatTime(a.settings.live.Presentation.DateTime.TimeFormat, time.Now())
		a.present(text, "")
	case command.Date:
		text, _ := datetime.FormatDate(a.settings.live.Presentation.DateTime.DateFormat, time.Now())
		a.present(text, "")
	case command.Quit:
		if a.saver.busy || a.profileBusy {
			a.quitAfterSave = true
		} else {
			a.quitting = true
		}
	case command.EmojiMenu:
		a.ui.openEmoji(a.clipboards)
	case command.SpellcheckMenu:
		a.spellMenu.open(a.engine.SpellcheckWord())
	case command.FenrirMenu:
		a.openSettings()
	case command.ApplicationsMenu:
		a.openApplications()
	case command.SaveSettings:
		a.saveSettings()
	case command.ProgressMonitor:
		// Cycle on, speech off only, then off.
		a.quick.markChanged("presentation.progress.enabled")
		progress := &a.settings.live.Presentation.Progress
		switch {
		case !progress.Enabled:
			progress.Enabled, progress.OnlyWhenSpeechOff = true, false
		case !progress.OnlyWhenSpeechOff:
			progress.OnlyWhenSpeechOff = true
		default:
			progress.Enabled, progress.OnlyWhenSpeechOff = false, false
		}
		a.settings.saveDraft.Presentation.Progress = *progress
		a.engine.ConfigureProgress(progress.Enabled)
		switch {
		case !progress.Enabled:
			a.voice.Say(i18n.T("Progress monitoring disabled"))
		case progress.OnlyWhenSpeechOff:
			a.voice.Say(i18n.T("Progress monitoring only when speech is off"))
		default:
			a.voice.Say(i18n.T("Progress monitoring enabled"))
		}
	case command.Mute:
		// This toggle lasts only for this session, including when settings
		// are saved. Speech enablement belongs to the settings menu/file.
		a.muted = a.voice.ToggleMute()
		a.presentSpeechState()
	case command.TempDisableSpeech:
		if !a.muted && !a.temporarySilence {
			a.present(i18n.T("speech temporary disabled"), presentation.SpeechOff)
			a.temporarySilence = true
		}
	case command.PassNext:
		a.keyboards.PassNext()
		a.voice.Say(i18n.T("Forward next keypress"))
	default:
		saved := config.PrimaryVoice(a.settings.resetBase)
		a.quick.savedVoice = &saved
		if a.quick.command(id, &a.settings.live, a.voice) {
			a.applyQuickSettings()
			return
		}
		if script, exists := a.options.Scripts[id]; exists {
			if a.options.ScriptRunner == nil || !a.options.ScriptRunner.Submit(scripts.Invocation{Script: script, Terminal: a.lastTerminal, Generation: a.scriptGeneration}) {
				slog.Warn("script invocation queue full", "at", time.Now())
				a.present(i18n.T("Script failed"), presentation.Error)
			}
			return
		}
		if a.clipboards.command(id) {
			return
		}
		a.reviewCommand(id)
	}
}

func (a *application) reviewCommand(id command.ID) {
	regionRevision := a.engine.RegionRevision()
	result := a.engine.Command(id)
	if regionRevision != a.engine.RegionRevision() {
		a.readingRegionsChanged()
	}
	if message := result.Attributes; message != nil {
		a.presentAttributes(*message)
	}
	if message := result.Indentation; message != nil {
		a.presentIndentation(*message)
	}
	switch id {
	case command.ToggleTracking:
		a.settings.saveDraft.Reading.Mode = a.engine.TrackingMode()
	}
	if spelling := result.Spelling; spelling != nil && !a.temporarySilence {
		a.voice.saySpelling(*spelling)
	} else if char := result.Character; char != nil && !a.temporarySilence {
		a.voice.sayCharacter(*char, strings.TrimPrefix(result.Text, presentation.Character(*char)))
	} else {
		a.present(result.Text, result.Cue)
	}
	if after := result.After.Text; after != "" {
		a.present(after, result.After.Cue)
	}
}
