// Copyright (c) 2026 Storm Dragon
// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"fmt"
	"os"
	"strings"

	"git.stormux.org/storm/fenrir/internal/config"
	"git.stormux.org/storm/fenrir/internal/control"
	"git.stormux.org/storm/fenrir/internal/i18n"
)

// These operations run only after the shared credential and settings gates.
// A save keeps its reply pending until the worker reports the actual disk result.
func (a *application) remoteSettingsRequest(text string, request control.Request) (string, bool) {
	verb, parameter, _ := strings.Cut(text, " ")
	verb, parameter = strings.ToUpper(verb), strings.TrimSpace(parameter)
	if a.savesUnavailable() && (verb == "SAVE" || verb == "SAVEAS") {
		return "Save unavailable.", false
	}
	if a.overrideTransition || a.profileBusy {
		return "Settings are busy; try again after the current operation", false
	}
	if a.speechPending {
		return "Settings are busy; try again after the current operation", false
	}
	if verb == "SET" {
		if err := a.checkApplicationRemote(text); err != nil {
			return err.Error(), false
		}
		updated, err := remoteSettings(a.effectiveSettings(), text)
		if err != nil {
			return err.Error(), false
		}
		if !sameSpeechSelection(updated.Presentation.Speech, a.settings.live.Presentation.Speech) {
			if a.saver.busy || a.ui.active {
				return "Settings are busy; try again after the current operation", false
			}
			a.changeSpeech(updated.Presentation.Speech, func(err error) {
				response := ""
				if err != nil {
					response = err.Error()
				} else {
					response = a.applyRemoteSettings(resolvedRemoteSelection(text, updated))
				}
				remoteReply(request.Reply, response)
			})
			return "", true
		}
	}
	switch verb {
	case "SAVE", "SAVEAS", "RESET":
		if a.saver.busy || a.ui.active {
			return "Settings are busy; try again after the current operation", false
		}
	default:
		return a.applyRemoteSettings(text), false
	}
	if verb != "SAVEAS" && parameter != "" {
		return verb + " does not accept parameters", false
	}
	if verb == "RESET" {
		updated, _, err := a.remoteResetState()
		if err != nil {
			return err.Error(), false
		}
		if !sameSpeechSelection(updated.Presentation.Speech, a.settings.live.Presentation.Speech) {
			a.changeSpeech(updated.Presentation.Speech, func(err error) {
				response := ""
				if err != nil {
					response = err.Error()
				} else {
					response = a.resetRemoteSettings()
				}
				remoteReply(request.Reply, response)
			})
			return "", true
		}
		return a.resetRemoteSettings(), false
	}
	path := a.settingsPath()
	if verb == "SAVEAS" {
		if a.overrideCurrent != nil {
			return "SAVEAS is unavailable in application settings", false
		}
		// A root TTY reader also admits its active console user for ordinary
		// commands. That must not grant arbitrary root-owned file writes.
		if request.UID != 0 && request.UID != os.Geteuid() {
			return "SAVEAS requires the reader owner or root", false
		}
		path = parameter
	}
	if path == "" || strings.ContainsAny(path, "\x00\r\n") {
		return "A valid settings destination is required", false
	}
	if !a.startSettingsSave(path, a.settingsToSave()) {
		return "Settings are busy; try again after the current operation", false
	}
	a.saver.revision = a.settings.remoteRevision
	a.saver.reply = request.Reply
	return "", true
}

func (a *application) settingsSaveResult(err error) {
	if !a.saver.busy {
		return
	}
	if settingsCommitted(err) {
		a.settings.resetBase = a.saver.snapshot
		for path, revision := range a.settings.remoteFields {
			if revision <= a.saver.revision {
				delete(a.settings.remoteFields, path)
			}
		}
	}
	if done := a.saver.menuDone; done != nil {
		a.saver.busy, a.saver.menuDone = false, nil
		done(err)
	} else if reply := a.saver.reply; reply != nil {
		a.saver.busy, a.saver.reply = false, nil
		response := ""
		if err != nil {
			response = "Could not save settings: " + err.Error()
		}
		remoteReply(reply, response)
	} else if a.overrideCurrent != nil && err == nil {
		a.saver.busy = false
		a.voice.Say(i18n.Format("{0} application settings saved.", overrideName(a.overrideCurrent.adapter)))
	} else {
		a.saver.result(err, a.voice)
	}
}

// RESET clears temporary quick/remote overrides, as in Python's
// reset_setting_arg_dict. It never reloads a file or installs factory defaults.
func (a *application) remoteResetState() (config.Settings, config.Settings, error) {
	updated, persisted := a.effectiveSettings(), a.settings.saveDraft
	for _, target := range []*config.Settings{&updated, &persisted} {
		copyQuickSettings(target, a.settings.resetBase)
		if a.quick.selectionChanged {
			copySpeechSelection(&target.Presentation.Speech, a.settings.resetBase.Presentation.Speech)
		}
		copyRemoteSettings(target, a.settings.resetBase, a.settings.remoteFields)
		if err := target.Validate(); err != nil {
			return updated, persisted, err
		}
	}
	if updated.Presentation.Speech.Enabled && !a.settings.speechAvailable {
		return updated, persisted, fmt.Errorf("Speech was disabled at startup; enable it in settings and relaunch")
	}
	return updated, persisted, nil
}

func (a *application) resetRemoteSettings() string {
	updated, persisted, err := a.remoteResetState()
	if err != nil {
		return err.Error()
	}
	a.settings.saveDraft = persisted
	_, speechOverridden := a.settings.remoteFields["speech#enabled"]
	a.applyRemoteState(updated, speechOverridden)
	clear(a.settings.remoteFields)
	a.quick.changed = false
	a.quick.selectionChanged = false
	return ""
}

// Copy only remotely overridden fields; unrelated session mute/AutoRead,
// next-launch menu choices, reading regions and keyboard routing survive.
func copyRemoteSettings(target *config.Settings, source config.Settings, fields map[string]uint64) {
	for path := range fields {
		switch path {
		case "reading#mode", "focus#cursor", "focus#highlight":
			target.Reading.Mode = source.Reading.Mode
		case "speech#enabled":
			target.Presentation.Speech.Enabled = source.Presentation.Speech.Enabled
		case "speech#module", "speech#language", "speech#voice":
			copySpeechSelection(&target.Presentation.Speech, source.Presentation.Speech)
		case "speech#rate":
			target.Presentation.Speech.Rate = source.Presentation.Speech.Rate
		case "speech#pitch":
			target.Presentation.Speech.Pitch = source.Presentation.Speech.Pitch
		case "speech#volume":
			target.Presentation.Speech.Volume = source.Presentation.Speech.Volume
		case "sound#enabled":
			target.Presentation.Sound.Enabled = source.Presentation.Sound.Enabled
		case "sound#volume":
			target.Presentation.Sound.Volume = source.Presentation.Sound.Volume
		case "sound#progress_monitoring":
			target.Presentation.Progress.Enabled = source.Presentation.Progress.Enabled
		case "general#punctuation_level":
			target.Reading.PunctuationLevel = source.Reading.PunctuationLevel
		case "speech#auto_read_incoming", "reading#automatic":
			target.Reading.Automatic = source.Reading.Automatic
		case "reading#cursor_echo":
			target.Reading.CursorEcho = source.Reading.CursorEcho
		case "keyboard#char_echo_mode":
			target.Keyboard.CharacterEcho = source.Keyboard.CharacterEcho
			target.Keyboard.EchoOnCapsLock = source.Keyboard.EchoOnCapsLock
		case "keyboard#word_echo":
			target.Keyboard.WordEcho = source.Keyboard.WordEcho
		case "keyboard#echo_on_capslock":
			target.Keyboard.EchoOnCapsLock = source.Keyboard.EchoOnCapsLock
		case "screen#ignore_screen":
			target.Screen.IgnoredVTs = append([]int{}, source.Screen.IgnoredVTs...)
		}
	}
}

// Screen routing is global and has no application-profile counterpart.
func (a *application) checkApplicationRemote(text string) error {
	if a.overrideCurrent == nil {
		return nil
	}
	_, parameters, _ := strings.Cut(text, " ")
	for _, assignment := range remoteAssignments(parameters) {
		path, _, _ := strings.Cut(assignment, "=")
		if strings.EqualFold(strings.TrimSpace(path), "screen#ignore_screen") {
			return fmt.Errorf("screen#ignore_screen is unavailable in application settings")
		}
	}
	return nil
}
