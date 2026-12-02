// Copyright (c) 2026 Storm Dragon
// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"bytes"
	"os"
	"reflect"
	"testing"

	"git.stormux.org/storm/fenrir/internal/command"
	"git.stormux.org/storm/fenrir/internal/config"
	"git.stormux.org/storm/fenrir/internal/screen"
	"git.stormux.org/storm/screenreader-common/internalui"
)

func TestNewApplicationProfileCapturesRegionsAndFreshReaderLoadsThem(t *testing.T) {
	a, _ := persistenceApplication(t, true)
	snapshot := overrideScreen(1, "vim status")
	overrideRead(t, a, snapshot)
	a.handleCommand(command.CurrentLine)
	a.handleCommand(command.SetMark)
	a.handleCommand(command.SetLiveRegion)
	if err := a.engine.SetWindow(0, 0, 99, 22); err != nil {
		t.Fatal(err)
	}
	want := a.engine.CaptureReadingRegions(1)
	a.openApplications()
	pressKeys(a, "tab", 1)
	a.ui.handle(internalui.Key{Name: "enter"})
	typeText(a, "vim")
	a.ui.handle(internalui.Key{Name: "enter"})
	finishProfileOperation(t, a)
	a.ui.close()

	// A fresh application instance models a restart: profile regions must
	// come from disk, without leaking into Default before selection.
	fresh, err := newApplication(a.ctx, &fakeSource{snapshot: snapshot}, &fakeKeys{}, &fakeVoice{}, a.options)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(fresh.ui.close)
	overrideRead(t, fresh, snapshot)
	if fresh.engine.CaptureReadingRegions(1) != nil || fresh.overrideCurrent != nil {
		t.Fatal("profile activated at startup")
	}
	fresh.selectOverride("vim")
	overrideRead(t, fresh, snapshot)
	if got := fresh.engine.CaptureReadingRegions(1); !reflect.DeepEqual(got, want) {
		t.Fatal("fresh reader lost saved regions", got, want)
	}
	fresh.selectOverride("default")
	if fresh.engine.CaptureReadingRegions(1) != nil {
		t.Fatal("Default retained profile regions")
	}
}

func TestApplicationRegionSavePathsAndClearing(t *testing.T) {
	for _, method := range []string{"update", "quick", "remote", "menu"} {
		t.Run(method, func(t *testing.T) {
			a, _ := persistenceApplication(t, true)
			snapshot := overrideScreen(1, "vim status")
			overrideRead(t, a, snapshot)
			a.writeProfile("vim", false, func() {})
			finishProfileOperation(t, a)
			a.selectOverride("vim")
			overrideRead(t, a, snapshot)
			mainBefore, err := os.ReadFile(a.options.ConfigPath)
			if err != nil {
				t.Fatal(err)
			}
			regions := &screen.ReadingRegions{
				Window: &screen.Region{Right: 99, Bottom: 22},
				Live:   map[string]screen.Region{"3": {Top: 23, Bottom: 23, ToLineEnd: true}},
			}
			if err := a.engine.RestoreReadingRegions(1, regions); err != nil {
				t.Fatal(err)
			}
			save := func() {
				t.Helper()
				switch method {
				case "update":
					a.updateProfile("vim")
					finishProfileOperation(t, a)
				case "quick":
					a.saveSettings()
					finishPersistence(t, a, false)
				case "remote":
					reply := persistenceRequest(a, "SAVE")
					finishPersistence(t, a, false)
					persistenceReply(t, reply, false)
				case "menu":
					a.openSettings()
					receiveUi(t, a.ui)
					a.ui.action("save", a.ui.session)
					finishPersistence(t, a, false)
					a.ui.close()
				}
			}
			for _, clear := range []bool{false, true} {
				if clear {
					a.handleCommand(command.ClearReadingRegions)
					regions = nil
				}
				save()
				doc, err := config.OpenApplicationDocument(a.applicationProfilePath("vim"), a.settings.resetBase)
				if err != nil || !reflect.DeepEqual(doc.ReadingRegions, regions) {
					t.Fatal("saved regions differ", doc, regions, err)
				}
				a.selectOverride("default")
				a.selectOverride("vim")
				overrideRead(t, a, snapshot)
				if got := a.engine.CaptureReadingRegions(1); !reflect.DeepEqual(got, regions) {
					t.Fatal("reselected profile lost saved coordinates", got, regions)
				}
			}
			mainAfter, err := os.ReadFile(a.options.ConfigPath)
			if err != nil || !bytes.Equal(mainBefore, mainAfter) {
				t.Fatal("profile regions changed the main settings file", err)
			}
		})
	}
}
