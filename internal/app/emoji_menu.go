// Fenrir console screen reader.
// Copyright (c) 2026 Storm Dragon
// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"git.stormux.org/storm/fenrir/internal/emoji"
	"git.stormux.org/storm/fenrir/internal/i18n"
	"git.stormux.org/storm/fenrir/internal/presentation"
	"git.stormux.org/storm/screenreader-common/internalui"
)

func (ui *internalUI) openEmoji(clipboards *clipboardHost) {
	session, err := emoji.NewSession()
	if err != nil {
		ui.failed("Could not open Emoji Menu: {0}", err)
		return
	}
	if _, err := ui.begin(emoji.MenuTitle); err != nil {
		ui.failed("Could not open Emoji Menu: {0}", err)
		return
	}
	ui.configureSession(session)
	ui.session = session
	ui.action = func(action string, session *internalui.Session) {
		if action != "copy_emoji" {
			return
		}
		value, label, ok := emoji.Selection(session)
		if !ok || !clipboards.add(value, true) {
			return
		}
		ui.close()
		clipboards.present(i18n.Format("Added {0} to clipboard", i18n.T(label)), presentation.CopyToClipboard)
	}
	ui.voice.Say(session.Open())
}
