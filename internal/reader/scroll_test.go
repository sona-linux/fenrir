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

package reader

import (
	"reflect"
	"testing"

	"git.stormux.org/storm/fenrir/internal/presentation"
)

func TestScrollInsideFixedStatusAndInputRows(t *testing.T) {
	for _, testCase := range []struct {
		name          string
		before, after []string
		want          []presentation.Message
	}{
		{"send message", []string{"channel", "old", "keep one", "keep two", "last", "status", "> message"}, []string{"channel", "keep one", "keep two", "last", "new message", "status", "> "}, []presentation.Message{{Text: "new message"}, {Text: ">"}}},
		{"incoming message", []string{"channel", "old", "keep one", "keep two", "last", "status", "> draft"}, []string{"channel", "keep one", "keep two", "last", "new message", "status", "> draft"}, []presentation.Message{{Text: "new message"}}},
		{"shared prefix", []string{"channel", "old", "keep one", "keep two", "chat: earlier", "status"}, []string{"channel", "keep one", "keep two", "chat: earlier", "chat: new", "status"}, []presentation.Message{{Text: "chat: new"}}},
		{"batched lines", []string{"header", "old one", "old two", "keep one", "keep two", "status"}, []string{"header", "keep one", "keep two", "new one", "new two", "new status"}, []presentation.Message{{Text: "new one"}, {Text: "new two"}, {Text: "new status"}}},
		{"unrelated redraw", []string{"header", "old one", "old two", "old three", "status"}, []string{"header", "new one", "new two", "new three", "status"}, []presentation.Message{{Text: "new one"}, {Text: "new two"}, {Text: "new three"}}},
		{"isolated coincident row", []string{"header", "old", "same", "last", "status"}, []string{"header", "same", "different", "fresh", "status"}, []presentation.Message{{Text: "same"}, {Text: "different"}, {Text: "fresh"}}},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			if got := changes(fixture(testCase.before...), fixture(testCase.after...), true); !reflect.DeepEqual(got, testCase.want) {
				t.Fatalf("got %v, want %v", got, testCase.want)
			}
		})
	}
}

// A repeated message lands on a row that already held the same text, so the
// row itself is unchanged even though the message is new.
func TestRepeatedMessagesInsideFixedRows(t *testing.T) {
	const repeated = "Jeremiah is typing"
	message := presentation.Message{Text: repeated}
	screens := [][]string{
		{"channel", "one", "two", "three", "four", "status", "> "},
		{"channel", "two", "three", "four", repeated, "status", "> "},
		{"channel", "three", "four", repeated, repeated, "status", "> "},
		{"channel", "four", repeated, repeated, repeated, "status", "> "},
		{"channel", repeated, repeated, repeated, repeated, "status", "> "},
	}
	for index := 1; index < len(screens); index++ {
		before, after := fixture(screens[index-1]...), fixture(screens[index]...)
		before.Y, after.Y = 6, 6
		if got := changes(before, after, true); !reflect.DeepEqual(got, []presentation.Message{message}) {
			t.Errorf("message %d: got %v, want one %q", index, got, repeated)
		}
	}
	for _, testCase := range []struct {
		name          string
		before, after []string
		cursor        int
		want          []presentation.Message
	}{
		{"batch", []string{"channel", "one", "two", "three", repeated, repeated, "status"}, []string{"channel", repeated, repeated, repeated, repeated, repeated, "status"}, 6, []presentation.Message{message, message, message}},
		{"batch ending in a repeat", []string{"channel", "one", "two", "three", repeated, "status"}, []string{"channel", "three", repeated, "hello", repeated, "status"}, 5, []presentation.Message{{Text: "hello"}, message}},
		{"status text is not repeated", []string{"channel", "one", "two", "three", "status"}, []string{"channel", "two", "three", "new", "status"}, 4, []presentation.Message{{Text: "new"}}},
		{"deleted editor line", []string{"one", "two", "three", "~", "~", "status"}, []string{"two", "three", "~", "~", "~", "status"}, 0, nil},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			before, after := fixture(testCase.before...), fixture(testCase.after...)
			before.Y, after.Y = testCase.cursor, testCase.cursor
			if got := changes(before, after, true); !reflect.DeepEqual(got, testCase.want) {
				t.Fatalf("got %v, want %v", got, testCase.want)
			}
		})
	}
}
