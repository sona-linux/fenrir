// Copyright (c) 2026 Storm Dragon
// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"sync"
	"syscall"
	"time"

	"git.stormux.org/storm/fenrir/internal/diagnostic"
	"git.stormux.org/storm/fenrir/internal/i18n"
	"git.stormux.org/storm/fenrir/internal/interaction"
	"git.stormux.org/storm/fenrir/internal/notifications"
	"git.stormux.org/storm/fenrir/internal/presentation"
	"git.stormux.org/storm/screenreader-common/datetime"
)

const notificationLimit = notifications.Limit
const notificationSoundInterval = notifications.SoundInterval

// The speech worker and muted notifications on the event loop share this gate.
// Check at playback admission so queued messages cannot accumulate sound waits.
type notificationSoundGate struct {
	mu       sync.Mutex
	lastPlay time.Time
}

func (g *notificationSoundGate) allow(now time.Time) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if !g.lastPlay.IsZero() && now.Sub(g.lastPlay) < notificationSoundInterval {
		return false
	}
	g.lastPlay = now
	return true
}

type notification struct {
	text     string
	received time.Time
}

// Share only the active console account's history with its terminal readers.
// On graphical VTs keep the previous account until a text console is active.
func (a *application) shareNotificationHistory(terminal int, active bool) {
	if !a.options.SharedNotifications {
		return
	}
	uid := os.Geteuid()
	if uid == 0 && !a.options.TerminalMode {
		if !active && a.notificationHistory != nil {
			return
		}
		info, err := os.Stat(fmt.Sprintf("/dev/tty%d", terminal))
		if err != nil {
			a.clearNotificationUser()
			return
		}
		stat, ok := info.Sys().(*syscall.Stat_t)
		if !ok {
			a.clearNotificationUser()
			return
		}
		uid = int(stat.Uid)
	}
	a.selectNotificationUser(uid)
}

func (a *application) selectNotificationUser(uid int) {
	if previous := a.notificationHistory; previous != nil && previous.UID == uid {
		return
	}
	a.clearNotificationUser()
	a.notificationHistory = notifications.New(a.ctx, uid, a.options.NotificationNamespace)
}

func (a *application) clearNotificationUser() {
	if previous := a.notificationHistory; previous != nil {
		a.voice.Interrupt()
		a.ui.close()
		a.notificationClosers.Go(previous.Close)
	}
	a.notifications = nil
	a.notificationHistory = nil
}

// Snapshot updates are deliberately silent: never call notify, present, or the
// sound service while incorporating another reader's history.
func (a *application) refreshNotificationHistory() {
	if a.notificationHistory == nil {
		return
	}
	state := a.notificationHistory.Snapshot()
	a.notifications = make([]notification, 0, len(state.Entries))
	for _, entry := range state.Entries {
		a.notifications = append(a.notifications, notification{text: entry.Text, received: entry.Received.In(time.Local)})
	}
}

// Only a targeted notification calls this method. Shared snapshots update
// history separately, without automatic speech or sound.
func (a *application) notify(text string, received time.Time) {
	text = strings.TrimSpace(text)
	if text == "" {
		return
	}
	a.shareNotificationHistory(a.lastTerminal, a.lastActive)
	if a.notificationHistory != nil {
		a.notificationHistory.Publish(text, received)
		a.refreshNotificationHistory()
	} else {
		if len(a.notifications) == notificationLimit {
			copy(a.notifications, a.notifications[1:])
			a.notifications = a.notifications[:notificationLimit-1]
		}
		a.notifications = append(a.notifications, notification{text: text, received: received})
	}
	diagnostic.Record("notification received", "length", len(text), "retained", len(a.notifications))
	if a.settings.live.Presentation.Sound.Enabled && a.settings.live.Presentation.Sound.Volume > 0 && a.cues != nil {
		cues := a.cues
		history := a.notificationHistory
		if a.temporarySilence || a.muted {
			if history != nil {
				history.Sound(func(ctx context.Context) { playNotification(ctx, cues) })
			} else if a.notificationSound.allow(time.Now()) {
				a.play(presentation.Notification)
			}
			return
		}
		gate := &a.notificationSound
		a.voice.SayAfter(text, func(ctx context.Context) {
			if ctx.Err() != nil {
				return
			}
			if history != nil {
				if !history.ClaimSound(ctx) {
					return
				}
			} else if !gate.allow(time.Now()) {
				return
			}
			playNotification(ctx, cues)
		})
		return
	}
	a.present(text, "")
}

func playNotification(ctx context.Context, cues SoundPlayer) {
	if err := cues.PlayWait(ctx, presentation.Notification); err != nil && ctx.Err() == nil {
		slog.Warn("notification sound incomplete", "error", err, "at", time.Now())
	}
}

func (a *application) lastNotification() {
	a.shareNotificationHistory(a.lastTerminal, a.lastActive)
	a.refreshNotificationHistory()
	if len(a.notifications) == 0 {
		a.present(i18n.T("No notifications"), "")
		return
	}
	a.present(a.notifications[len(a.notifications)-1].text, "")
}

func (a *application) openNotifications() {
	a.shareNotificationHistory(a.lastTerminal, a.lastActive)
	a.refreshNotificationHistory()
	if len(a.notifications) == 0 {
		a.present(i18n.T("No notifications"), "")
		return
	}
	// A snapshot keeps the selected item stable while new notifications arrive.
	items := make([]string, 0, len(a.notifications))
	for index := len(a.notifications) - 1; index >= 0; index-- {
		entry := a.notifications[index]
		timestamp, _ := datetime.FormatTime(a.settings.live.Presentation.DateTime.TimeFormat, entry.received)
		items = append(items, entry.text+" "+timestamp)
	}
	session, err := interaction.NewSession(interaction.Form{Type: interaction.TabForm, Title: "Notifications", Tabs: []interaction.Tab{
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
