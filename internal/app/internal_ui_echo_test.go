// Copyright (c) 2026 Storm Dragon
// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"context"
	"testing"

	"git.stormux.org/storm/fenrir/internal/config"
	"git.stormux.org/storm/screenreader-common/internalui"
)

func TestTypingEchoFollowsKeyboardSettings(t *testing.T) {
	if echo := typingEcho(config.Keyboard{}); echo.Character != nil || echo.Word {
		t.Fatalf("echo off still echoes in reader forms: %+v", echo)
	}
	echo := typingEcho(config.Keyboard{CharacterEcho: true, WordEcho: true, EchoOnCapsLock: true})
	if echo.Character == nil || !echo.Character('a') || echo.Character(' ') || !echo.Word || !echo.WordEchoOnSpace || !echo.CapsLock {
		t.Fatalf("character and word echo not honored: %+v", echo)
	}
}

func TestEscapeClosesOnlyTheFileBrowser(t *testing.T) {
	keys, voice := &fakeKeys{}, &fakeVoice{}
	ui := newInternalUi(context.Background(), keys, voice)
	session, err := internalui.NewSession(internalui.Form{Type: internalui.FlatForm, Title: "Attach", Tabs: []internalui.Tab{{ID: "page", Label: "Attach", Controls: []internalui.Control{
		{ID: "file", Label: "Attachment", Kind: internalui.File, Text: t.TempDir()},
		{ID: "ok", Label: "OK", Kind: internalui.Button, Action: "ok"},
	}}}}, internalui.Messages{})
	if err != nil {
		t.Fatal(err)
	}
	ui.session, ui.active = session, true
	ui.handle(internalui.Key{Name: "enter"})
	if !session.FileBrowserOpen() {
		t.Fatal("file browser did not open")
	}
	ui.handle(internalui.Key{Name: "escape"})
	if session.FileBrowserOpen() || !ui.active || ui.session != session {
		t.Fatal("Escape did not return to the form")
	}
	ui.handle(internalui.Key{Name: "escape"})
	if ui.active {
		t.Fatal("second Escape did not close the form")
	}
}
