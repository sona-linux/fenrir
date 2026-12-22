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
	"context"
	"log/slog"
	"strings"
	"sync"
	"time"
	"unicode"

	"git.stormux.org/storm/fenrir/internal/config"
	"git.stormux.org/storm/fenrir/internal/i18n"
	"git.stormux.org/storm/fenrir/internal/preferences"
	"git.stormux.org/storm/screenreader-common/internalui"
)

// internalUI is the host boundary for every form type and feature. All state
// changes run on the app loop; workers return generation-tagged presentation.
// Admitted settings writes complete through the application save coordinator.
type internalUI struct {
	profileSequence  uint64
	readClipboard    func() (string, bool)
	writeClipboard   func(string) bool
	catalog          func(preferences.Discovery)
	ctx              context.Context
	keys             Keyboards
	voice            Speaker
	active           bool
	tutorial         *tutorialMode
	recording        *interruptionRecording
	name             string
	generation       uint64
	session          *internalui.Session
	action           func(string, *internalui.Session)
	updates          chan uiUpdate
	saveSettings     func(*config.Document, config.Settings, func(error)) bool
	discoverChoices  func(config.Settings) preferences.Discovery
	changed          func(*internalui.Session)
	returnToParent   func()
	onClosed         func()
	gridSettings     func() config.InternalUI
	keyboardSettings func() config.Keyboard // Typing echo for entries.
	previewSpelling  func(config.Reading)
	previewSpeech    func(config.Speech)
	restoreSpeech    func()
	deferSpeech      func(string) bool
	speechOverride   *config.Speech
	testSpeech       func(context.Context, config.Speech, config.Speech) error
	cancelTest       context.CancelFunc
	testDone         <-chan struct{}
	testWorkers      sync.WaitGroup
}

type uiUpdate struct {
	apply      func() // Event-loop-only completion; guarded by menu generation.
	discovery  *preferences.Discovery
	generation uint64
	session    *internalui.Session
	action     func(string, *internalui.Session)
	speech     string
	changed    func(*internalui.Session)
	close      bool
}

// newInternalUISession opens a shared toolkit session with Fenrir's catalog.
func newInternalUISession(form internalui.Form) (*internalui.Session, error) {
	return internalui.NewSession(form, internalui.Messages{Translate: i18n.T})
}

func newInternalUi(ctx context.Context, keys Keyboards, voice Speaker) *internalUI {
	ui := &internalUI{ctx: ctx, keys: keys, voice: voice, updates: make(chan uiUpdate, 8)}
	ui.testSpeech = ui.testSynthesizer
	return ui
}

func (ui *internalUI) stopTest() {
	if ui.cancelTest != nil {
		ui.cancelTest()
		ui.cancelTest = nil
	}
}

func (ui *internalUI) begin(name string) (uint64, error) {
	if err := ui.keys.Capture(true); err != nil {
		return 0, err
	}
	ui.stopTest()
	ui.generation++
	if ui.session != nil {
		ui.session.Close()
	}
	ui.active, ui.session, ui.action = true, nil, nil
	ui.returnToParent = nil
	ui.changed, ui.onClosed = nil, nil
	ui.name = name
	return ui.generation, nil
}

func (ui *internalUI) close() {
	if !ui.active {
		return
	}
	ui.stopTest()
	if ui.tutorial != nil {
		if err := ui.keys.Capture(false); err != nil {
			slog.Error("release tutorial capture", "error", err, "at", time.Now())
			ui.voice.Say(i18n.T(tutorialReleaseFailed))
			return
		}
		ui.generation++
		ui.active, ui.tutorial = false, nil
		ui.voice.Say(i18n.T(tutorialExit))
		return
	}
	ui.generation++
	name := ui.name
	ui.name = ""
	if ui.session != nil {
		ui.session.Close()
	}
	ui.returnToParent = nil
	ui.recording = nil
	ui.active, ui.session, ui.action = false, nil, nil
	if ui.onClosed != nil {
		ui.onClosed()
	}
	ui.changed, ui.onClosed = nil, nil
	if err := ui.keys.Capture(false); err != nil {
		slog.Error("release internal UI capture", "error", err, "at", time.Now())
	}
	ui.say(i18n.Format("{0} closed", i18n.T(name)))
}

// say holds an announcement while a voice preview is switching connections;
// closing the old connection would otherwise cut it off.
func (ui *internalUI) say(text string) {
	if ui.deferSpeech != nil && ui.deferSpeech(text) {
		return
	}
	ui.voice.Say(text)
}

func (ui *internalUI) post(update uiUpdate) {
	select {
	case ui.updates <- update:
	case <-ui.ctx.Done():
	}
}

func (ui *internalUI) update(update uiUpdate) {
	if !ui.active || ui.generation != update.generation {
		return
	}
	if update.apply != nil {
		update.apply()
		return
	}
	if update.discovery != nil && ui.catalog != nil {
		ui.catalog(*update.discovery)
	}
	if update.close {
		ui.close()
	} else {
		if ui.session != nil && ui.session != update.session {
			ui.session.Close()
		}
		ui.session, ui.action = update.session, update.action
		if update.changed != nil {
			ui.changed = update.changed
		}
	}
	if update.speech != "" {
		ui.voice.Say(update.speech)
	}
}

func (ui *internalUI) configureSession(session *internalui.Session) {
	if ui.gridSettings != nil {
		settings := ui.gridSettings()
		session.ConfigureGrid(settings.AnnounceGridCoordinates, settings.AnnounceItemPosition)
	}
	if ui.keyboardSettings != nil {
		session.SetEcho(typingEcho(ui.keyboardSettings()))
	}
}

func (ui *internalUI) handle(key internalui.Key) {
	if key.Name == "escape" && (ui.session == nil || !ui.session.FileBrowserOpen()) {
		if ui.returnToParent != nil {
			ui.returnToParent()
			return
		}
		ui.close()
		return
	}
	if ui.session == nil {
		return
	} // Loading or saving still owns every key.
	ui.configureSession(ui.session)
	result := ui.session.Handle(key)
	if result.Paste {
		text, ok := "", false
		if ui.readClipboard != nil {
			text, ok = ui.readClipboard()
		}
		if ok {
			result = ui.session.Insert(text)
		} else {
			result.Speech = i18n.T("Clipboard text unavailable")
		}
	}
	if result.Copy != nil {
		copied := ui.writeClipboard != nil && ui.writeClipboard(*result.Copy)
		if !copied {
			result.Speech = i18n.T("Copy failed")
		} else {
			result.Speech = i18n.T("Copied")
			if strings.EqualFold(key.Text, "x") {
				result = ui.session.Handle(internalui.Key{Name: "delete"})
				result.Speech = i18n.T("Cut")
			}
		}
	}
	if ui.changed != nil {
		ui.changed(ui.session)
	}
	if result.Cancelled || result.Action == "cancel" {
		if ui.returnToParent != nil {
			ui.returnToParent()
			return
		}
		ui.close()
		return
	}
	if result.Speech != "" {
		ui.say(result.Speech)
	}
	if result.Action != "" && ui.action != nil {
		ui.action(result.Action, ui.session)
	}
}

func (ui *internalUI) failed(message string, err error) {
	ui.voice.Say(i18n.Format(message, err.Error()))
}

// typingEcho applies Fenrir's character, word and Caps Lock echo to reader
// form entries. The input layer reports Caps Lock on each form key.
func typingEcho(keyboard config.Keyboard) internalui.Echo {
	echo := internalui.Echo{Word: keyboard.WordEcho, WordEchoOnSpace: true, CapsLock: keyboard.EchoOnCapsLock}
	if keyboard.CharacterEcho {
		echo.Character = func(r rune) bool { return !unicode.IsSpace(r) } // Like terminal character echo.
	}
	return echo
}
