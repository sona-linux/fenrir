// Copyright (c) 2026 Storm Dragon
// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"git.stormux.org/storm/fenrir/internal/datetime"
	"git.stormux.org/storm/fenrir/internal/diagnostic"
	"git.stormux.org/storm/fenrir/internal/i18n"
	"git.stormux.org/storm/fenrir/internal/interaction"
	"git.stormux.org/storm/fenrir/internal/presentation"
)

const notificationLimit = 100

type notification struct {
	text     string
	received time.Time
}

// Notifications belong to this reader session, independently of self-voicing
// and the last speech echo. Keep them even when speech is silenced or muted.
func (a *application) notify(text string, received time.Time) {
	text = strings.TrimSpace(text)
	if text == "" {
		return
	}
	if len(a.notifications) == notificationLimit {
		copy(a.notifications, a.notifications[1:])
		a.notifications = a.notifications[:notificationLimit-1]
	}
	a.notifications = append(a.notifications, notification{text: text, received: received})
	diagnostic.Record("notification received", "length", len(text), "retained", len(a.notifications))
	if a.settings.live.Presentation.Sound.Enabled && a.settings.live.Presentation.Sound.Volume > 0 && a.cues != nil {
		if a.temporarySilence || a.muted {
			a.play(presentation.Notification)
			return
		}
		cues := a.cues
		a.voice.Say_after(text, func(ctx context.Context) {
			if err := cues.Play_wait(ctx, presentation.Notification); err != nil && ctx.Err() == nil {
				slog.Warn("notification sound incomplete", "error", err, "at", time.Now())
			}
		})
		return
	}
	a.present(text, "")
}

func (a *application) last_notification() {
	if len(a.notifications) == 0 {
		a.present(i18n.T("No notifications"), "")
		return
	}
	a.present(a.notifications[len(a.notifications)-1].text, "")
}

func (a *application) open_notifications() {
	if len(a.notifications) == 0 {
		a.present(i18n.T("No notifications"), "")
		return
	}
	// A snapshot keeps the selected item stable while new notifications arrive.
	items := make([]string, 0, len(a.notifications))
	for index := len(a.notifications) - 1; index >= 0; index-- {
		entry := a.notifications[index]
		timestamp, _ := datetime.Format_time(a.settings.live.Presentation.DateTime.TimeFormat, entry.received)
		items = append(items, entry.text+" "+timestamp)
	}
	session, err := interaction.New_session(interaction.Form{Type: interaction.TabForm, Title: "Notifications", Tabs: []interaction.Tab{
		{ID: "notifications", Label: "Notifications", Controls: []interaction.Control{
			{ID: "history", Label: "Notifications", Kind: interaction.List, Items: items, Action: "repeat_notification"},
			{ID: "close", Label: "Close", Kind: interaction.Button, Action: "cancel"},
		}},
	}})
	if err != nil {
		a.ui.failed("Could not open Notifications: {0}", err)
		return
	}
	if _, err := a.ui.begin("Notifications"); err != nil {
		a.ui.failed("Could not open Notifications: {0}", err)
		return
	}
	session.Handle(interaction.Key{Name: "tab"})
	a.ui.session = session
	a.ui.action = func(action string, session *interaction.Session) {
		if action == "repeat_notification" {
			control := session.Values()["notifications.history"]
			a.present(control.Items[control.Selected], "")
		}
	}
	a.ui.voice.Say(session.Open())
}
