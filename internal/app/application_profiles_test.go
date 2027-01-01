// Copyright (c) 2026 Storm Dragon
// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"git.stormux.org/storm/fenrir/internal/command"
	"git.stormux.org/storm/fenrir/internal/config"
	"git.stormux.org/storm/screenreader-common/internalui"
)

func finishProfileOperation(t *testing.T, a *application) {
	t.Helper()
	if !a.profileBusy {
		t.Fatal("no profile operation started")
	}
	select {
	case done := <-a.overrideLoads:
		done()
	case <-time.After(time.Second):
		t.Fatal("profile operation stalled")
	}
}

func pressKeys(a *application, name string, count int) {
	for range count {
		a.ui.handle(internalui.Key{Name: name})
	}
}

func typeText(a *application, text string) {
	for _, character := range text {
		a.ui.handle(internalui.Key{Text: string(character)})
	}
}

func spoken(voice *fakeVoice, text string) bool {
	return slices.Contains(voice.messages, text)
}

func TestApplicationsMenuCreatesSelectsAndDeletesCustomProfile(t *testing.T) {
	a, voice := persistenceApplication(t, true)
	overrideRead(t, a, overrideScreen(1, "mutt"))
	mainRate := a.settings.resetBase.Presentation.Speech.Rate
	a.settings.live.Presentation.Speech.Rate = mainRate + 20
	a.openApplications()
	pressKeys(a, "tab", 1) // New profile
	a.ui.handle(internalui.Key{Name: "enter"})
	if got := voice.messages[len(voice.messages)-1]; !strings.Contains(got, "Profile name") {
		t.Fatal("name field not focused", got)
	}
	typeText(a, "Mutt")
	a.ui.handle(internalui.Key{Name: "enter"})
	finishProfileOperation(t, a)
	if !spoken(voice, "Application profile mutt created") {
		t.Fatal(voice.messages)
	}
	path := filepath.Join(filepath.Dir(a.options.ConfigPath), "applications", "mutt.toml")
	doc, err := config.OpenApplicationDocument(path, a.settings.resetBase)
	if err != nil || doc.Settings.Presentation.Speech.Rate != mainRate+20 {
		t.Fatal("profile not saved", err)
	}
	if !a.ui.active || a.ui.session.Values()["applications.application"].Selected != 1+len(config.BuiltinApplications) {
		t.Fatal("menu did not return with the new profile selected")
	}
	// Creating the same name again is refused without overwriting.
	pressKeys(a, "tab", 1)
	a.ui.handle(internalui.Key{Name: "enter"})
	typeText(a, "mutt")
	a.ui.handle(internalui.Key{Name: "enter"})
	if a.profileBusy || !strings.Contains(voice.messages[len(voice.messages)-1], "already exists") {
		t.Fatal(voice.messages[len(voice.messages)-1])
	}
	a.ui.handle(internalui.Key{Name: "escape"})
	if !a.ui.active || a.ui.session == nil {
		t.Fatal("Escape did not return to Applications")
	}

	// Select it, as the list would, and confirm the application uses it.
	a.settings.live.Presentation.Speech.Rate = mainRate
	a.ui.handle(internalui.Key{Name: "enter"})
	if a.overrides[1] == nil || a.overrides[1].id != "mutt" || !spoken(voice, "mutt application override selected") {
		t.Fatal("custom profile not selected")
	}
	overrideRead(t, a, overrideScreen(1, "mutt"))
	if a.overrideCurrent == nil || a.settings.live.Presentation.Speech.Rate != mainRate+20 {
		t.Fatal("custom profile not applied")
	}

	// Deleting the active profile restores Default first.
	a.openApplications()
	if a.ui.session.Values()["applications.application"].Selected != 1+len(config.BuiltinApplications) {
		t.Fatal("active custom profile not selected")
	}
	pressKeys(a, "tab", 3) // Delete profile
	a.ui.handle(internalui.Key{Name: "enter"})
	a.ui.handle(internalui.Key{Name: "enter"}) // No is focused first.
	if a.profileBusy || a.overrides[1] == nil {
		t.Fatal("No deleted the profile")
	}
	pressKeys(a, "tab", 3)
	a.ui.handle(internalui.Key{Name: "enter"})
	pressKeys(a, "tab", 1) // Yes
	a.ui.handle(internalui.Key{Name: "enter"})
	finishProfileOperation(t, a)
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("profile file remains", err)
	}
	if a.overrideCurrent != nil || a.overrides[1] != nil || a.settings.live.Presentation.Speech.Rate != mainRate || !spoken(voice, "Application profile mutt deleted") {
		t.Fatal("Default not restored after delete", voice.messages)
	}
}

func TestApplicationsMenuUpdateMergesAndProtectsBuiltins(t *testing.T) {
	a, voice := persistenceApplication(t, true)
	overrideRead(t, a, overrideScreen(1, "irssi"))
	mainRate := a.settings.resetBase.Presentation.Speech.Rate
	path := filepath.Join(filepath.Dir(a.options.ConfigPath), "applications", "irssi.toml")
	current := a.settings.resetBase
	current.Presentation.Speech.Rate = mainRate + 5
	if err := config.SaveApplicationProfile(path, a.settings.resetBase, current, false, nil); err != nil {
		t.Fatal(err)
	}
	a.openApplications()
	pressKeys(a, "tab", 2) // Update profile, with Default selected
	a.ui.handle(internalui.Key{Name: "enter"})
	if a.profileBusy || voice.messages[len(voice.messages)-1] != "Default has no application profile" {
		t.Fatal(voice.messages[len(voice.messages)-1])
	}
	pressKeys(a, "tab", 1) // Delete profile, with Default selected
	a.ui.handle(internalui.Key{Name: "enter"})
	if voice.messages[len(voice.messages)-1] != "Built-in applications cannot be deleted" {
		t.Fatal(voice.messages[len(voice.messages)-1])
	}
	a.ui.close()

	a.settings.live.Keyboard.WordEcho = !a.settings.resetBase.Keyboard.WordEcho
	a.settings.saveDraft.Keyboard.WordEcho = a.settings.live.Keyboard.WordEcho
	a.openApplications()
	a.ui.handle(internalui.Key{Name: "end"})
	pressKeys(a, "tab", 2)
	a.ui.handle(internalui.Key{Name: "enter"})
	finishProfileOperation(t, a)
	if !spoken(voice, "Application profile irssi updated") {
		t.Fatal(voice.messages)
	}
	doc, err := config.OpenApplicationDocument(path, a.settings.resetBase)
	if err != nil || doc.Settings.Presentation.Speech.Rate != mainRate+5 || doc.Settings.Keyboard.WordEcho == a.settings.resetBase.Keyboard.WordEcho {
		t.Fatal("update did not merge", err)
	}
}

func TestRemoteAndAliasSelectCustomProfile(t *testing.T) {
	a, _ := persistenceApplication(t, true)
	overrideRead(t, a, overrideScreen(1, "mutt"))
	if got := runtimeRequest(a, "COMMAND APPLICATION mutt"); !strings.Contains(got, "default") {
		t.Fatal("missing profile accepted", got)
	}
	path := filepath.Join(filepath.Dir(a.options.ConfigPath), "applications", "mutt.toml")
	if err := config.SaveApplicationProfile(path, a.settings.resetBase, a.settings.resetBase, false, nil); err != nil {
		t.Fatal(err)
	}
	if got := runtimeRequest(a, "COMMAND APPLICATION unknown"); !strings.Contains(got, "mutt") {
		t.Fatal("custom profile not listed", got)
	}
	if got := runtimeRequest(a, "COMMAND APPLICATION Mutt"); got != "" || a.overrides[1] == nil || a.overrides[1].id != "mutt" {
		t.Fatal("custom profile not selected", got)
	}
	if alias := applicationAlias("mutt", ""); !strings.HasPrefix(alias, "alias mutt=") || !strings.Contains(alias, "command application mutt") {
		t.Fatal(alias)
	}
}

func TestUpdateActiveProfileCanRestoreOrdinaryValue(t *testing.T) {
	a, _ := persistenceApplication(t, true)
	overrideRead(t, a, overrideScreen(1, "mutt"))
	base := a.settings.resetBase
	current := base
	current.Presentation.Speech.Rate += 10
	path := a.applicationProfilePath("mutt")
	if err := config.SaveApplicationProfile(path, base, current, false, nil); err != nil {
		t.Fatal(err)
	}
	a.selectOverride("mutt")
	overrideRead(t, a, overrideScreen(1, "mutt"))
	a.settings.live.Presentation.Speech.Rate = base.Presentation.Speech.Rate
	a.openApplications()
	a.updateProfile("mutt")
	finishProfileOperation(t, a)
	doc, err := config.OpenApplicationDocument(path, base)
	if err != nil {
		t.Fatal(err)
	}
	if doc.Settings.Presentation.Speech.Rate != base.Presentation.Speech.Rate {
		t.Fatal("update retained the old application rate", doc.Settings.Presentation.Speech.Rate)
	}
	if a.settings.resetBase.Presentation.Speech.Rate != base.Presentation.Speech.Rate {
		t.Fatal("RESET still uses the old application rate")
	}
}

func TestPendingProfileOperationBlocksOtherWritesAndSelection(t *testing.T) {
	a, _ := persistenceApplication(t, true)
	overrideRead(t, a, overrideScreen(1, "mutt"))
	a.profileBusy = true // Model a slow filesystem operation after Escape.
	if got := runtimeRequest(a, "COMMAND APPLICATION ninjam"); !strings.Contains(got, "busy") {
		t.Fatal("application selection allowed during a profile write", got)
	}
	persistenceReply(t, persistenceRequest(a, "SAVE"), true)
	a.saveSettings()
	if a.saver.busy {
		t.Fatal("settings write allowed during a profile operation")
	}
	if got := runtimeRequest(a, "SETTING SET speech#rate=10"); !strings.Contains(got, "busy") {
		t.Fatal("settings changed during a profile operation", got)
	}
	a.openSettings()
	if a.ui.active {
		t.Fatal("settings menu opened during a profile operation")
	}
	a.profileBusy = false
	a.selectOverride("ninjam")
	a.profileBusy = true
	if _, ready := a.observeOverride(overrideScreen(1, "ninjam")); ready || a.overrideCurrent != nil || a.overrideTransition {
		t.Fatal("profile activation raced a profile operation")
	}
	a.handleCommand(command.Quit)
	if a.quitting || !a.quitAfterSave {
		t.Fatal("quit abandoned a pending profile write")
	}
}

func TestProfileOperationCompletesAfterEscapeBeforeQuitting(t *testing.T) {
	a, _ := persistenceApplication(t, true)
	a.openApplications()
	completed := false
	a.beginProfileOperation(func() error { return nil }, func(err error, menuOpen bool) {
		if err != nil || menuOpen {
			t.Fatal("completion reopened the closed menu", err, menuOpen)
		}
		completed = true
	})
	a.ui.handle(internalui.Key{Name: "escape"})
	a.handleCommand(command.Quit)
	if a.quitting {
		t.Fatal("quit before the write completed")
	}
	a.overrideDirty = false
	finishProfileOperation(t, a)
	if !completed || !a.quitting || !a.overrideDirty || a.ui.active {
		t.Fatal("completion did not finish the operation and quit")
	}
}
