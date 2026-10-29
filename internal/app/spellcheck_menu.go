// Copyright (c) 2026 Storm Dragon
// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"git.stormux.org/storm/fenrir/internal/i18n"
	"git.stormux.org/storm/fenrir/internal/interaction"
	"git.stormux.org/storm/fenrir/internal/presentation"
	"git.stormux.org/storm/fenrir/internal/spellcheck"
	"strings"
	"time"
)

const spellcheckTitle = "Spellcheck Menu"

type spellcheckMenu struct {
	ui                   *internalUI
	service              *spellcheck.Service
	clipboards           *clipboardHost
	generation, revision uint64
	source, deleted      string
	due                  time.Time
	busy                 bool
}

func word_choices(words []string) []interaction.Choice {
	choices := make([]interaction.Choice, 0, len(words))
	for _, word := range words {
		choices = append(choices, interaction.Choice{ID: word, Label: word, Literal: true})
	}
	return choices
}

func (h *spellcheckMenu) open(word string) {
	ui := h.ui
	generation, err := ui.begin(spellcheckTitle)
	if err != nil {
		ui.failed("Could not open Spellcheck Menu: {0}", err)
		return
	}
	h.generation, h.source, h.deleted, h.busy = generation, spellcheck.Word(word), "", false
	h.revision++
	session, err := interaction.New_session(interaction.Form{Type: interaction.TabForm, Title: spellcheckTitle, Tabs: []interaction.Tab{
		{ID: "suggestions", Label: "Suggestions", Controls: []interaction.Control{
			{ID: "word", Label: "Word", Kind: interaction.Entry, Text: h.source, Action: "check_word"},
			{ID: "suggestions", Label: "Suggestions", Kind: interaction.Grid, Columns: 6, Action: "copy_word"},
		}},
		{ID: "exceptions", Label: "Exceptions", Controls: []interaction.Control{
			{ID: "word", Label: "Word", Kind: interaction.Entry, Text: h.source, Action: "add_word"},
			{ID: "add", Label: "Add", Kind: interaction.Button, Action: "add_word"},
			{ID: "exceptions", Label: "Exceptions", Kind: interaction.Grid, Columns: 6, Action: "copy_word", DeleteAction: "remove_word"},
			{ID: "undo", Label: "Undo", Kind: interaction.Button, Action: "undo_remove"},
		}},
	}})
	if err != nil {
		ui.close()
		ui.failed("Could not open Spellcheck Menu: {0}", err)
		return
	}
	ui.configure_session(session)
	ui.session, ui.action = session, h.action
	ui.changed = func(session *interaction.Session) {
		source := session.Values()["suggestions.word"].Text
		if source != h.source {
			h.source = source
			h.revision++
			h.due = time.Now().Add(150 * time.Millisecond)
			session.Set_choices("suggestions", "suggestions", nil)
		}
	}
	ui.voice.Say(session.Open())
	h.due = time.Now()
	h.poll()
}

func (h *spellcheckMenu) poll() {
	if h.due.IsZero() || time.Now().Before(h.due) || !h.ui.active || h.ui.generation != h.generation || h.busy {
		return
	}
	if h.service == nil {
		h.ui.voice.Say(i18n.T("Spell checking is unavailable"))
		h.due = time.Time{}
		return
	}
	if h.service.Submit(spellcheck.Request{Operation: spellcheck.Inspect, Word: h.source, Generation: h.generation, Revision: h.revision}) {
		h.due = time.Time{}
	}
}

func (h *spellcheckMenu) action(action string, session *interaction.Session) {
	if action == "check_word" {
		h.revision++
		h.due = time.Now()
		h.poll()
		return
	}
	if action == "copy_word" {
		control, ok := session.Focused_control()
		if !ok || control.Selected < 0 || control.Selected >= len(control.Choices) {
			return
		}
		word := control.Choices[control.Selected].ID
		if !h.clipboards.add(word, true) {
			return
		}
		h.ui.close()
		h.clipboards.present(i18n.Format("Added {0} to clipboard", word), presentation.CopyToClipboard)
		return
	}
	if h.busy || h.service == nil {
		return
	}
	operation, word := spellcheck.Add, ""
	switch action {
	case "add_word":
		word = session.Values()["exceptions.word"].Text
	case "remove_word":
		control, ok := session.Focused_control()
		if !ok || control.Selected < 0 || control.Selected >= len(control.Choices) {
			return
		}
		word, operation = control.Choices[control.Selected].ID, spellcheck.Remove
	case "undo_remove":
		if h.deleted == "" {
			return
		}
		word = h.deleted
	default:
		return
	}
	if action == "add_word" {
		for _, choice := range session.Values()["exceptions.exceptions"].Choices {
			if strings.EqualFold(choice.ID, strings.TrimSpace(word)) {
				h.ui.voice.Say(i18n.Format("{0} is already in dictionary", choice.ID))
				return
			}
		}
	}
	if h.service.Submit(spellcheck.Request{Operation: operation, Word: word, Generation: h.generation, Revision: h.revision}) {
		h.busy = true
	}
}

func (h *spellcheckMenu) result(result spellcheck.Result) {
	ui := h.ui
	if !ui.active || ui.session == nil || ui.generation != h.generation || result.Generation != h.generation {
		return
	}
	if result.Operation == spellcheck.Inspect && result.Revision != h.revision {
		return
	}
	if result.Operation == spellcheck.Add || result.Operation == spellcheck.Remove {
		h.busy = false
		if result.Err != nil {
			ui.failed("Could not save exceptions: {0}", result.Err)
			return
		}
		message := "{0} added to dictionary"
		if result.Operation == spellcheck.Remove {
			message = "{0} removed"
			h.deleted = result.Word
		} else if strings.EqualFold(h.deleted, result.Word) {
			h.deleted = ""
		}
		ui.session.Set_choices("exceptions", "exceptions", word_choices(result.Exceptions))
		// An exception change may alter the source word's status immediately.
		h.revision++
		h.due = time.Now().Add(150 * time.Millisecond)
		ui.voice.Say(i18n.Format(message, result.Word))
		return
	}
	ui.session.Set_choices("exceptions", "exceptions", word_choices(result.Exceptions))
	ui.session.Set_choices("suggestions", "suggestions", word_choices(result.Suggestions))
	if result.Err != nil {
		ui.failed("Could not check spelling: {0}", result.Err)
		return
	}
	if !result.Available {
		if result.DictionaryError != nil {
			ui.failed("Spell checking is unavailable: {0}", result.DictionaryError)
		}
		return
	}
	status := "correct"
	if !result.Correct {
		status = "misspelled"
	}
	if result.Word == "" {
		status = "No word"
	}
	ui.voice.Say(i18n.Format("Dictionary {0}. {1}. {2}", result.Language, result.Word, i18n.T(status)))
}
