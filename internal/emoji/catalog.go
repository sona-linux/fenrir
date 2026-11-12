// Fenrir console screen reader.
// Copyright (c) 2026 Storm Dragon
// SPDX-License-Identifier: GPL-3.0-or-later

// Package emoji adapts the shared catalog to Fenrir's internal UI form.
package emoji

import (
	"sort"

	"git.stormux.org/storm/fenrir/internal/interaction"
	commonemoji "git.stormux.org/storm/screenreader-common/emoji"
)

const MenuTitle = "Emoji Menu"

// New_session builds an independent draft. Search is local to each category;
// the first All tab searches the complete catalog.
func New_session() (*interaction.Session, error) {
	form := interaction.Form{Type: interaction.TabForm, Title: MenuTitle}
	var all []interaction.Choice
	sharedCategories := commonemoji.Categories()
	addTab := func(id, label string, choices []interaction.Choice) {
		form.Tabs = append(form.Tabs, interaction.Tab{ID: id, Label: label, Controls: []interaction.Control{{
			ID: "emoji", Label: "Emoji", Kind: interaction.Grid, Choices: choices, Columns: 6, Action: "copy_emoji",
		}}})
	}
	for _, category := range sharedCategories {
		choices := make([]interaction.Choice, len(category.Entries))
		for index, entry := range category.Entries {
			choices[index] = interaction.Choice{ID: entry.ID, Label: entry.Label}
		}
		all = append(all, choices...)
		addTab(category.ID, category.Label, choices)
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].Label < all[j].Label })
	form.Tabs = append([]interaction.Tab{{ID: "all", Label: "All", Controls: []interaction.Control{{
		ID: "emoji", Label: "Emoji", Kind: interaction.Grid, Choices: all, Columns: 6, Action: "copy_emoji",
	}}}}, form.Tabs...)
	return interaction.New_session(form)
}

// Selection returns the selected Unicode sequence and readable name. It never
// returns a selection from another tab or from an empty search.
func Selection(session *interaction.Session) (string, string, bool) {
	control, ok := session.Focused_control()
	if !ok || control.Kind != interaction.Grid || control.Selected < 0 || control.Selected >= len(control.Choices) {
		return "", "", false
	}
	choice := control.Choices[control.Selected]
	return choice.ID, choice.Label, true
}
