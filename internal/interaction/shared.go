// Copyright (c) 2026 Storm Dragon
// SPDX-License-Identifier: GPL-3.0-or-later

// Package interaction connects the shared UI toolkit to Fenrir's catalog.
package interaction

import (
	"git.stormux.org/storm/fenrir/internal/i18n"
	shared "git.stormux.org/storm/screenreader-common/internalui"
)

type Kind = shared.Kind
type Control = shared.Control
type Choice = shared.Choice
type Tab = shared.Tab
type FormType = shared.FormType
type Form = shared.Form
type Key = shared.Key
type Result = shared.Result
type Session = shared.Session

const (
	CheckBox = shared.CheckBox
	Number   = shared.Number
	Entry    = shared.Entry
	List     = shared.List
	Button   = shared.Button
	ComboBox = shared.ComboBox
	Grid     = shared.Grid
	TabForm  = shared.TabForm
	FlatForm = shared.FlatForm
)

func New_session(form Form) (*Session, error) {
	return shared.NewSession(form, shared.Messages{Translate: i18n.T})
}
