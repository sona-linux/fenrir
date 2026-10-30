// Fenrir console screen reader.
// Copyright (c) 2026 Storm Dragon
// SPDX-License-Identifier: GPL-3.0-or-later
//
// This program is free software: you can redistribute it and/or modify it
// under the terms of the GNU General Public License as published by the Free
// Software Foundation, either version 3 of the License, or (at your option)
// any later version.
//
// This program is distributed in the hope that it will be useful, but WITHOUT
// ANY WARRANTY; without even the implied warranty of MERCHANTABILITY or
// FITNESS FOR A PARTICULAR PURPOSE. See the GNU General Public License for
// more details.
//
// You should have received a copy of the GNU General Public License along with
// this program. If not, see <https://www.gnu.org/licenses/gpl-3.0.html>.

package review

import (
	"testing"

	"git.stormux.org/storm/fenrir/internal/command"
	"git.stormux.org/storm/fenrir/internal/screen"
)

func TestTableHeadersColumnsCharactersAndMarks(t *testing.T) {
	r := Review{}
	r.Update(fixture("Name | Subject", "José | Hello world", "Other |", "", "Name | Subject"))
	r.Set_table_mode(true)
	if got := r.Set_mark(); got.Text != "no review cursor" {
		t.Fatal("header command silently entered review", got)
	}
	check := func(id command.ID, want string) {
		t.Helper()
		if got := r.Execute(id).Text; got != want {
			t.Fatalf("%s: got %q, want %q", id, got, want)
		}
	}
	check(command.CurrentWord, "Name Column 1")
	if got := r.Set_mark(); got.Text != "header row set" {
		t.Fatal(got)
	}
	if _, ok := r.Marked_text(true); ok {
		t.Fatal("header command created a clipboard mark")
	}
	check(command.NextLine, "José | Hello world")
	check(command.CurrentWord, "José Name")
	check(command.NextWord, "Hello world Subject")
	check(command.CurrentChar, "H")
	check(command.NextChar, "e")
	check(command.FirstText, "H first character in cell Subject")
	check(command.PreviousChar, "H")
	check(command.LastText, "d last character in cell Subject")
	check(command.NextChar, "d")
	check(command.NextWord, "Hello world Subject")
	check(command.LineStart, "José Name")
	check(command.PreviousWord, "José Name")
	check(command.LineEnd, "Hello world Subject")
	check(command.NextLine, "Other |")
	check(command.CurrentWord, "blank Subject")
	check(command.NextLine, "blank")
	check(command.NextWord, "no table data")
	if got := r.Set_mark(); got.Text != "could not set header row" {
		t.Fatal(got)
	}
	// An empty row must not discard the selected column or stored headers.
	check(command.NextLine, "Name | Subject")
	check(command.CurrentWord, "Subject Subject")
	r.Set_table_mode(false)
	check(command.CurrentWord, "Subject")
	if got := r.Set_mark(); got.Text != "set mark" {
		t.Fatal("ordinary clipboard marks did not return", got)
	}
	r.Set_table_mode(true)
	check(command.CurrentWord, "Subject Column 2")
}

func TestTableRuneBoundsEmptyCellsAndShortRows(t *testing.T) {
	for _, text := range []string{"é,é,,界", "é|é||界", "é;é;;界", "é\té\t\t界", "  é  é    界  "} {
		r := Review{}
		r.Update(fixture(text, "short"))
		r.Set_table_mode(true)
		if got := r.Execute(command.NextWord).Text; got != "é Column 2" {
			t.Fatal(text, got)
		}
		if got := r.Execute(command.CurrentChar).Text; got != "é" {
			t.Fatal("byte offset or repeated-content search", text, got)
		}
		r.Execute(command.LineEnd)
		if got := r.Execute(command.CurrentChar).Text; got != "界" {
			t.Fatal(text, got)
		}
		r.Execute(command.NextLine)
		if got := r.Execute(command.NextWord).Text; got != "no table data" {
			t.Fatal("short row switched columns silently", text, got)
		}
		if got := r.Execute(command.LineStart).Text; got != "short Column 1" {
			t.Fatal(text, got)
		}
	}
}

func TestTableSessionChangesClearHeadersAndPosition(t *testing.T) {
	r := Review{}
	s := fixture("Name|Subject", "é|hello")
	r.Update(s)
	r.Set_table_mode(true)
	r.Execute(command.CurrentWord)
	r.Set_mark()
	r.Execute(command.NextWord)
	for _, next := range []screen.Snapshot{
		{Terminal: s.Terminal},
		s,
	} {
		r.Update(next)
	}
	if got := r.Execute(command.CurrentWord).Text; got != "Name Column 1" {
		t.Fatal("VT change reused headers/position", got)
	}
	s.Generation++
	r.Update(s)
	if got := r.Execute(command.CurrentWord).Text; got != "Name Column 1" {
		t.Fatal("alternate screen reused table", got)
	}
}

func TestTableResumingTrackingPreservesHeaders(t *testing.T) {
	var r Review
	s := fixture("Name|Subject", "Sender|Hello")
	r.Update(s)
	r.Set_table_mode(true)
	r.Execute(command.CurrentWord)
	r.Set_mark()
	if got := r.Execute(command.NextWord).Text; got != "Subject Subject" {
		t.Fatal(got)
	}
	s.X, s.Y = 1, 1
	r.Resume_tracking()
	r.Update(s)
	if r.Active() {
		t.Fatal("table review retained the old position after cursor movement")
	}
	if got := r.Execute(command.CurrentWord).Text; got != "Sender Name" {
		t.Fatal("cursor movement lost table headers or retained the old column", got)
	}
}
