// Copyright (c) 2026 Storm Dragon
// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"time"

	"git.stormux.org/storm/fenrir/internal/applicationoverrides"
	"git.stormux.org/storm/fenrir/internal/applicationoverrides/custom"
	"git.stormux.org/storm/fenrir/internal/config"
	"git.stormux.org/storm/fenrir/internal/i18n"
	"git.stormux.org/storm/fenrir/internal/presentation"
	"git.stormux.org/storm/screenreader-common/internalui"
)

// builtinApplicationLabel keeps literal messages for catalog extraction.
func builtinApplicationLabel(id string) string {
	switch id {
	case "networkmanager":
		return i18n.T("NetworkManager")
	case "ninjam":
		return i18n.T("Ninjam")
	case "rogue":
		return i18n.T("Rogue")
	case "codex":
		return i18n.T("Codex")
	}
	return id
}

// overrideName translates built-in adapter names; user profile IDs are not
// messages and are presented as typed.
func overrideName(adapter applicationoverrides.Adapter) string {
	if _, ok := adapter.(*custom.Adapter); ok {
		return adapter.Name()
	}
	return i18n.T(adapter.Name())
}

func (a *application) applicationsDir() string {
	if a.options.ConfigPath == "" {
		return ""
	}
	return config.ApplicationsDir(a.options.ConfigPath)
}

func (a *application) applicationProfilePath(id string) string {
	if dir := a.applicationsDir(); dir != "" {
		return filepath.Join(dir, id+".toml")
	}
	return ""
}

func (a *application) customApplications() []string {
	dir := a.applicationsDir()
	if dir == "" {
		return nil
	}
	ids, err := config.ListCustomApplications(dir)
	if err != nil {
		slog.Warn("list application profiles failed", "error", err, "at", time.Now())
	}
	return ids
}

func (a *application) customApplicationExists(id string) bool {
	if valid, err := config.ValidApplicationName(id); err != nil || valid != id {
		return false
	}
	path := a.applicationProfilePath(id)
	if path == "" {
		return false
	}
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

// applicationIDs lists Default, the built-in overrides, then user profiles.
func (a *application) applicationIDs() (ids, items []string) {
	ids, items = []string{"default"}, []string{i18n.T("Default")}
	for _, id := range config.BuiltinApplications {
		ids, items = append(ids, id), append(items, builtinApplicationLabel(id))
	}
	for _, id := range a.customApplications() {
		ids, items = append(ids, id), append(items, id)
	}
	return ids, items
}

// profileSettings returns the saved main settings and the current settings a
// new or updated profile records the differences between.
func (a *application) profileSettings() (base, current config.Settings) {
	current = a.settingsToSave()
	current.Reading.Automatic = a.engine.AutomaticReading()
	current.Reading.Mode = a.engine.TrackingMode()
	base = a.settings.resetBase
	if a.overrideCurrent != nil {
		base = a.overrideCurrent.underlying.settings.resetBase
	}
	return base, current
}

func (a *application) profilesUnavailable() bool {
	return a.applicationsDir() == "" || a.saver.busy || a.speechPending || a.overrideTransition || a.overrideRestoreFailed || a.overrideFailed != nil || a.profileBusy
}

// showApplications installs the Applications list in the open menu.
func (a *application) showApplications(selectID string) {
	ids, items := a.applicationIDs()
	position := max(slices.Index(ids, selectID), 0)
	session, err := newInternalUISession(internalui.Form{Type: internalui.TabForm, Title: "Applications", Tabs: []internalui.Tab{{ID: "applications", Label: "Applications", Controls: []internalui.Control{
		{ID: "application", Label: "Application", Kind: internalui.List, Items: items, Selected: position, Action: "activate"},
		{ID: "new_profile", Label: "New profile", Kind: internalui.Button, Action: "new_profile"},
		{ID: "update_profile", Label: "Update profile", Kind: internalui.Button, Action: "update_profile"},
		{ID: "delete_profile", Label: "Delete profile", Kind: internalui.Button, Action: "delete_profile"},
		{ID: "copy_alias", Label: "Copy alias to clipboard", Kind: internalui.Button, Action: "copy_alias"},
		{ID: "cancel", Label: "Cancel", Kind: internalui.Button, Action: "cancel"},
	}}}})
	if err != nil {
		a.ui.close()
		a.ui.failed("Could not open Applications: {0}", err)
		return
	}
	session.Handle(internalui.Key{Name: "tab"}) // Start on the list, not its tab strip.
	if a.ui.session != nil {
		a.ui.session.Close()
	}
	a.ui.session, a.ui.returnToParent, a.ui.changed = session, nil, nil
	a.ui.action = func(action string, session *internalui.Session) {
		id := ids[session.Values()["applications.application"].Selected]
		switch action {
		case "cancel":
			a.ui.close()
		case "activate":
			a.ui.close()
			a.selectOverride(id)
		case "copy_alias":
			text := applicationAlias(id, a.settings.live.Remote.SocketFile)
			if text == "" {
				a.voice.Say(i18n.T("Default has no application alias"))
				return
			}
			if a.clipboards.add(text, true) {
				a.present(i18n.T("Application alias copied to clipboard"), presentation.CopyToClipboard)
			}
		case "new_profile":
			a.showNewProfile(id)
		case "update_profile":
			a.updateProfile(id)
		case "delete_profile":
			a.confirmDeleteProfile(id)
		}
	}
	a.voice.Say(session.Open())
}

func (a *application) showNewProfile(returnID string) {
	if a.profilesUnavailable() {
		a.voice.Say(i18n.T("Settings are busy"))
		return
	}
	session, err := newInternalUISession(internalui.Form{Type: internalui.TabForm, Title: "New application profile", Tabs: []internalui.Tab{{ID: "profile", Label: "Profile", Controls: []internalui.Control{
		{ID: "name", Label: "Profile name", Kind: internalui.Entry, Action: "create"},
		{ID: "create", Label: "Create", Kind: internalui.Button, Action: "create"},
		{ID: "cancel", Label: "Cancel", Kind: internalui.Button, Action: "cancel"},
	}}}})
	if err != nil {
		a.ui.failed("Could not open Applications: {0}", err)
		return
	}
	session.Handle(internalui.Key{Name: "tab"}) // Start in the name field.
	a.ui.session.Close()
	a.ui.session = session
	a.ui.returnToParent = func() { a.showApplications(returnID) }
	a.ui.action = func(action string, session *internalui.Session) {
		if action != "create" {
			return
		}
		id, err := config.ValidApplicationName(session.Values()["profile.name"].Text)
		if err != nil {
			a.voice.Say(i18n.Format("Invalid profile name: {0}", err.Error()))
			return
		}
		if a.customApplicationExists(id) {
			a.voice.Say(i18n.Format("Application profile {0} already exists; use Update profile", id))
			return
		}
		a.writeProfile(id, false, func() {
			a.voice.Say(i18n.Format("Application profile {0} created", id))
		})
	}
	a.voice.Say(session.Open())
}

func (a *application) updateProfile(id string) {
	if id == "default" {
		a.voice.Say(i18n.T("Default has no application profile"))
		return
	}
	a.writeProfile(id, true, func() {
		a.voice.Say(i18n.Format("Application profile {0} updated", id))
	})
}

// writeProfile saves off the event loop. The menu holds no session while the
// write is pending, so keys cannot start a second profile operation.
func (a *application) writeProfile(id string, merge bool, done func()) {
	if a.profilesUnavailable() {
		a.voice.Say(i18n.T("Settings are busy"))
		return
	}
	path := a.applicationProfilePath(id)
	base, current := a.profileSettings()
	regions := a.engine.CaptureReadingRegions(a.lastTerminal)
	active := a.overrideCurrent
	if active != nil && active.id != id {
		active = nil
	}
	a.beginProfileOperation(func() error {
		if merge && active != nil {
			// The active profile's current values are authoritative, including
			// fields changed back to the ordinary setting. Keep explicit fields
			// when saving, instead of merging their old values back in.
			doc, err := config.OpenApplicationDocument(path, base)
			if err != nil {
				return err
			}
			doc.ReadingRegions = regions
			return doc.Save(current)
		}
		return config.SaveApplicationProfile(path, base, current, merge, regions)
	}, func(err error, menuOpen bool) {
		if err != nil {
			a.voice.Say(i18n.Format("Could not save application profile: {0}", err.Error()))
		} else {
			if merge && active != nil {
				a.settings.resetBase = current
			}
			a.refreshLoadedProfile(id)
			done()
		}
		if menuOpen {
			a.showApplications(id)
		}
	})
}

// refreshLoadedProfile drops a selected but not yet activated override so its
// next activation reads the saved file. An active override keeps its session.
func (a *application) refreshLoadedProfile(id string) {
	for _, selected := range a.overrides {
		if selected.id == id && selected != a.overrideCurrent && !selected.initialized {
			selected.profile = nil
		}
	}
}

func (a *application) confirmDeleteProfile(id string) {
	if id == "default" || config.BuiltinApplication(id) {
		a.voice.Say(i18n.T("Built-in applications cannot be deleted"))
		return
	}
	if a.profilesUnavailable() {
		a.voice.Say(i18n.T("Settings are busy"))
		return
	}
	session, err := newInternalUISession(internalui.Form{Type: internalui.TabForm, Title: i18n.Format("Delete application profile {0}?", id), Tabs: []internalui.Tab{{ID: "confirm", Label: "Confirm", Controls: []internalui.Control{
		{ID: "no", Label: "No", Kind: internalui.Button, Action: "cancel"},
		{ID: "yes", Label: "Yes", Kind: internalui.Button, Action: "delete"},
	}}}})
	if err != nil {
		a.ui.failed("Could not open Applications: {0}", err)
		return
	}
	session.Handle(internalui.Key{Name: "tab"})
	a.ui.session.Close()
	a.ui.session = session
	a.ui.returnToParent = func() { a.showApplications(id) }
	a.ui.action = func(action string, _ *internalui.Session) {
		if action == "delete" {
			a.deleteProfile(id)
		}
	}
	a.voice.Say(session.Open())
}

func (a *application) deleteProfile(id string) {
	if a.profilesUnavailable() {
		a.voice.Say(i18n.T("Settings are busy"))
		return
	}
	remove := func() {
		for terminal, selected := range a.overrides {
			if selected.id == id && selected != a.overrideCurrent {
				selected.adapter.Close()
				delete(a.overrides, terminal)
			}
		}
		path := a.applicationProfilePath(id)
		a.beginProfileOperation(func() error {
			err := os.Remove(path)
			if errors.Is(err, os.ErrNotExist) {
				return nil
			}
			return err
		}, func(err error, menuOpen bool) {
			selectID := "default"
			if err != nil {
				a.voice.Say(i18n.Format("Could not delete application profile: {0}", err.Error()))
				selectID = id
			} else {
				a.voice.Say(i18n.Format("Application profile {0} deleted", id))
			}
			if menuOpen {
				a.showApplications(selectID)
			}
		})
	}
	if selected := a.overrides[a.lastTerminal]; selected != nil && selected.id == id && a.lastActive {
		// Restoring Default closes the menu; the deletion continues after it.
		a.selectOverrideResult("default", func(response string) {
			if response != "" {
				a.voice.Say(response)
				return
			}
			remove()
		})
		return
	}
	remove()
}

// beginProfileOperation runs work off the event loop and completes on it,
// inside the Applications menu when that menu is still open.
func (a *application) beginProfileOperation(work func() error, done func(err error, menuOpen bool)) {
	a.profileBusy = true
	generation := a.ui.generation
	if a.ui.active {
		if a.ui.session != nil {
			a.ui.session.Close()
		}
		a.ui.session, a.ui.action, a.ui.returnToParent = nil, nil, nil
	}
	go func() {
		err := work()
		select {
		case a.overrideLoads <- func() {
			a.profileBusy = false
			done(err, a.ui.active && a.ui.generation == generation)
			a.overrideDirty = true // Resume any screen/context change held during the write.
			a.quitting = a.quitAfterSave && !a.saver.busy
		}:
		case <-a.ctx.Done():
		}
	}()
}
