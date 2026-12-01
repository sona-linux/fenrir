// Copyright (c) 2026 Storm Dragon
// SPDX-License-Identifier: GPL-3.0-or-later
package app

import (
	"context"
	"git.stormux.org/storm/screenreader-common/internalui"
	"testing"
)

func TestInternalUIClipboardCutFailurePasteAndSecretClose(t *testing.T) {
	ui := newInternalUi(context.Background(), &fakeKeys{}, &fakeVoice{})
	s, err := newInternalUISession(internalui.Form{Type: internalui.TabForm, Title: "Edit", Tabs: []internalui.Tab{{ID: "p", Label: "Page", Controls: []internalui.Control{{ID: "e", Label: "Text", Kind: internalui.Entry, Text: "one two"}, {ID: "password", Label: "Password", Kind: internalui.Entry, Secret: true, Text: "private"}}}}})
	if err != nil {
		t.Fatal(err)
	}
	ui.active, ui.session = true, s
	ui.handle(internalui.Key{Name: "tab"})
	ui.handle(internalui.Key{Name: "left", Ctrl: true, Shift: true})
	copies := 0
	ui.writeClipboard = func(text string) bool {
		copies++
		if text != "two" {
			t.Fatal(text)
		}
		return false
	}
	ui.handle(internalui.Key{Ctrl: true, Text: "x"})
	if s.Values()["p.e"].Text != "one two" {
		t.Fatal("failed cut deleted text")
	}
	ui.writeClipboard = func(text string) bool { copies++; return text == "two" }
	ui.handle(internalui.Key{Ctrl: true, Text: "x"})
	if s.Values()["p.e"].Text != "one " {
		t.Fatal("successful cut failed")
	}
	ui.readClipboard = func() (string, bool) { return "猫", true }
	ui.handle(internalui.Key{Ctrl: true, Text: "v"})
	if s.Values()["p.e"].Text != "one 猫" {
		t.Fatal("paste failed")
	}
	ui.handle(internalui.Key{Name: "tab"})
	ui.handle(internalui.Key{Ctrl: true, Text: "a"})
	ui.handle(internalui.Key{Ctrl: true, Text: "c"})
	if copies != 2 {
		t.Fatal("secret copied")
	}
	ui.close()
	if s.Values() != nil {
		t.Fatal("close retained editor")
	}
}
