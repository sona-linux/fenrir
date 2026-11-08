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
	"fmt"
	"log/slog"
	"math"
	"strconv"
	"strings"
	"time"

	"git.stormux.org/storm/fenrir/internal/command"
	"git.stormux.org/storm/fenrir/internal/config"
	"git.stormux.org/storm/fenrir/internal/control"
	"git.stormux.org/storm/fenrir/internal/input"
)

// Python's section#setting=value wire syntax remains distinct from TOML disk
// settings. Apply an entire request to a copy and validate before changing the
// reader. Unsupported Python-only features are reported, never silently saved.
func remote_settings(base config.Settings, text string) (config.Settings, error) {
	verb, parameters, _ := strings.Cut(text, " ")
	if strings.ToUpper(verb) != "SET" {
		return base, fmt.Errorf("Unsupported remote settings operation: %s", verb)
	}
	updated := base
	cursorTracking, highlightTracking := base.Reading.Mode == "cursor", base.Reading.Mode == "highlight"
	focusChanged, modeChanged := false, false
	for _, assignment := range remote_assignments(parameters) {
		path, _, _ := strings.Cut(assignment, "=")
		switch strings.ToLower(strings.TrimSpace(path)) {
		case "speech#module":
			updated.Presentation.Speech.Language = ""
			updated.Presentation.Speech.Voice = ""
		case "speech#language":
			updated.Presentation.Speech.Voice = ""
		}
	}
	for _, assignment := range remote_assignments(parameters) {
		path, value, ok := strings.Cut(assignment, "=")
		if !ok {
			return base, fmt.Errorf("Invalid remote setting assignment")
		}
		path, value = strings.ToLower(strings.TrimSpace(path)), strings.TrimSpace(value)
		var target *bool
		switch path {
		case "reading#mode":
			updated.Reading.Mode = value
			modeChanged = true
			continue
		case "focus#cursor":
			target, focusChanged = &cursorTracking, true
		case "focus#highlight":
			target, focusChanged = &highlightTracking, true
		case "speech#module":
			updated.Presentation.Speech.Module = value
			continue
		case "speech#language":
			updated.Presentation.Speech.Language = value
			continue
		case "speech#voice":
			updated.Presentation.Speech.Voice = value
			continue
		case "speech#rate", "speech#pitch", "speech#volume", "sound#volume":
			// Python callers use normalized values, independently of Go's
			// on-disk SSIP scale. Reject unsupported ranges before conversion.
			level, err := strconv.ParseFloat(value, 64)
			if err != nil || math.IsNaN(level) || math.IsInf(level, 0) || level < 0 || level > 1 {
				return base, fmt.Errorf("Remote setting %s must be a finite number between 0 and 1", path)
			}
			switch path {
			case "speech#rate":
				updated.Presentation.Speech.Rate = int(-100 + level*200)
			case "speech#pitch":
				updated.Presentation.Speech.Pitch = int(-100 + level*200)
			case "speech#volume":
				updated.Presentation.Speech.Volume = int(-100 + level*200)
			case "sound#volume":
				updated.Presentation.Sound.Volume = level
			}
			continue
		case "general#punctuation_level":
			updated.Reading.PunctuationLevel = value
			continue
		case "screen#ignore_screen":
			updated.Screen.IgnoredVTs = []int{}
			if value != "" {
				for _, field := range strings.Split(value, ",") {
					number, err := strconv.Atoi(strings.TrimSpace(field))
					if err != nil {
						return base, fmt.Errorf("Invalid ignored VT number")
					}
					updated.Screen.IgnoredVTs = append(updated.Screen.IgnoredVTs, number)
				}
			}
			continue
		case "keyboard#char_echo_mode":
			mode, err := strconv.Atoi(value)
			if err != nil || mode < 0 || mode > 2 {
				return base, fmt.Errorf("Invalid character echo mode")
			}
			updated.Keyboard.CharacterEcho, updated.Keyboard.EchoOnCapsLock = mode == 1, mode == 2
			continue
		case "speech#enabled":
			target = &updated.Presentation.Speech.Enabled
		case "sound#progress_monitoring":
			target = &updated.Presentation.Progress.Enabled
		case "sound#enabled":
			target = &updated.Presentation.Sound.Enabled
		case "speech#auto_read_incoming", "reading#automatic":
			target = &updated.Reading.Automatic
		case "reading#cursor_echo":
			target = &updated.Reading.CursorEcho
		case "keyboard#word_echo":
			target = &updated.Keyboard.WordEcho
		case "keyboard#echo_on_capslock":
			target = &updated.Keyboard.EchoOnCapsLock
		default:
			return base, fmt.Errorf("Unsupported remote setting: %s", path)
		}
		parsed, err := strconv.ParseBool(value)
		if err != nil {
			return base, fmt.Errorf("Invalid boolean remote setting: %s", path)
		}
		*target = parsed
	}
	if focusChanged {
		if modeChanged {
			return base, fmt.Errorf("Use reading#mode or focus#cursor/focus#highlight in one request, not both")
		}
		if cursorTracking && highlightTracking {
			return base, fmt.Errorf("Cursor and highlight tracking cannot both be enabled")
		}
		updated.Reading.Mode = "table"
		if cursorTracking {
			updated.Reading.Mode = "cursor"
		} else if highlightTracking {
			updated.Reading.Mode = "highlight"
		}
	}
	if err := updated.Validate(); err != nil {
		return base, err
	}
	return updated, nil
}

// Python lists use commas inside a value. Preserve those while retaining the
// existing comma-separated assignments when a new path=value begins.
func remote_assignments(parameters string) []string {
	var assignments []string
	for _, group := range strings.Split(parameters, ";") {
		parts := strings.Split(group, ",")
		assignment := parts[0]
		for _, part := range parts[1:] {
			if strings.Contains(part, "=") {
				assignments = append(assignments, assignment)
				assignment = part
			} else {
				assignment += "," + part
			}
		}
		assignments = append(assignments, assignment)
	}
	return assignments
}

func (a *application) remote_request(request control.Request) {
	response := ""
	deferred := false
	if !remote_authorized(request.UID, a.lastTerminal, a.options.TerminalMode) {
		response = "Remote control is not permitted for this session"
	} else {
		section, text, _ := strings.Cut(request.Text, " ")
		switch strings.ToUpper(section) {
		case "APPLICATION":
			if !a.settings.live.Remote.EnableCommandRemote {
				response = "Command remote control is disabled"
			} else {
				response = a.codex_event(text)
			}
		case "COMMAND":
			if !a.settings.live.Remote.EnableCommandRemote {
				response = "Command remote control is disabled"
				break
			}
			if reply, handled := a.remote_window(text); handled {
				response = reply
				break
			}
			verb, parameter, _ := strings.Cut(text, " ")
			switch strings.ToUpper(verb) {
			case "INTERRUPT", "TEMPDISABLESPEECH", "QUITAPPLICATION", "EXPORTCLIPBOARD":
				if strings.TrimSpace(parameter) != "" {
					response = strings.ToUpper(verb) + " does not accept parameters"
				}
			}
			if response != "" {
				break
			}
			switch strings.ToUpper(verb) {
			case "SAY":
				a.present(parameter, "")
			case "NOTIFY":
				if strings.TrimSpace(parameter) == "" {
					response = "NOTIFY requires a message"
				} else {
					a.notify(parameter, time.Now())
				}
			case "INTERRUPT":
				a.voice.Interrupt()
			case "TEMPDISABLESPEECH":
				a.handle_input(input.Decision{Command: command.TempDisableSpeech, Interrupt: true})
			case "QUITAPPLICATION":
				a.handle_command(command.Quit)
			case "CLIPBOARD":
				a.clipboards.add(parameter, true)
			case "EXPORTCLIPBOARD":
				a.clipboards.command(command.ExportClipboard)
			case "APPLICATION":
				a.remote_application(parameter, request)
				deferred = true
			default:
				response = "Unsupported remote command: " + verb
			}
		case "SETTING":
			if !a.settings.live.Remote.EnableSettingsRemote {
				response = "Settings remote control is disabled"
				break
			}
			if reply, handled := a.remote_window(text); handled {
				response = reply
				break
			}
			response, deferred = a.remote_settings_request(text, request)
		default:
			response = "Unknown command format. Use 'COMMAND ...' or 'SETTING ...'"
		}
	}
	if deferred {
		return // The save result owns the original reply channel.
	}
	remote_reply(request.Reply, response)
}

func remote_reply(reply chan string, response string) {
	if response != "" {
		// An opt-in bridge may be attached while its override is unselected,
		// loading, or on another VT. Its normal retry must not fill the log.
		switch response {
		case "Codex override is not selected", "Codex override is loading", "Codex event belongs to another terminal":
			slog.Debug("application event deferred", "reason", response, "at", time.Now())
		default:
			slog.Warn("remote request rejected", "error", response, "at", time.Now())
		}
	}
	select {
	case reply <- response:
	default:
	}
}

// Resolve paired focus flags at admission. A physical tracking command during
// asynchronous voice preparation must not make a validated request invalid
// after its speaking transport has already been committed.
func resolved_remote_selection(text string, admitted config.Settings) string {
	_, parameters, _ := strings.Cut(text, " ")
	var kept []string
	focus := false
	for _, assignment := range remote_assignments(parameters) {
		path, _, _ := strings.Cut(assignment, "=")
		switch strings.ToLower(strings.TrimSpace(path)) {
		case "focus#cursor", "focus#highlight":
			focus = true
		default:
			kept = append(kept, assignment)
		}
	}
	if !focus {
		return text
	}
	kept = append(kept, "reading#mode="+admitted.Reading.Mode)
	return "SET " + strings.Join(kept, ";")
}
