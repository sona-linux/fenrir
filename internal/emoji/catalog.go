// Fenrir console screen reader.
// Copyright (c) 2026 Storm Dragon
// SPDX-License-Identifier: GPL-3.0-or-later

// Package emoji adapts the shared catalog to Fenrir's internal UI form.
package emoji

import (
	"git.stormux.org/storm/fenrir/internal/i18n"
	commonemoji "git.stormux.org/storm/screenreader-common/emoji"
	"git.stormux.org/storm/screenreader-common/internalui"
)

const MenuTitle = "Emoji Menu"

// NewSession builds an independent draft. Search is local to each category;
// the first All tab searches the complete catalog.
func NewSession() (*internalui.Session, error) {
	form := internalui.Form{Type: internalui.TabForm, Title: MenuTitle}
	for _, tab := range commonemoji.PickerTabs() {
		choices := make([]internalui.Choice, len(tab.Entries))
		for index, entry := range tab.Entries {
			choices[index] = internalui.Choice{ID: entry.ID, Label: entry.Label}
		}
		form.Tabs = append(form.Tabs, internalui.Tab{ID: tab.ID, Label: tab.Label, Controls: []internalui.Control{{
			ID: "emoji", Label: "Emoji", Kind: internalui.Grid, Choices: choices, Columns: commonemoji.PickerColumns, Action: "copy_emoji",
		}}})
	}
	return internalui.NewSession(form, internalui.Messages{Translate: i18n.T})
}

// Selection returns the selected Unicode sequence and readable name. It never
// returns a selection from another tab or from an empty search.
func Selection(session *internalui.Session) (string, string, bool) {
	control, ok := session.FocusedControl()
	if !ok || control.Kind != internalui.Grid || control.Selected < 0 || control.Selected >= len(control.Choices) {
		return "", "", false
	}
	choice := control.Choices[control.Selected]
	return choice.ID, choice.Label, true
}
