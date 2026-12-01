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

package app

import (
	"context"
	"slices"
	"testing"

	"git.stormux.org/storm/fenrir/internal/config"
	"git.stormux.org/storm/fenrir/internal/input"
)

func TestConfirmedLockChangesAreAnnounced(t *testing.T) {
	settings := config.Defaults()
	settings.Presentation.Sound.Enabled = false
	voice := &fakeVoice{}
	a, err := newApplication(context.Background(), &fakeSource{}, &fakeKeys{}, voice, RunOptions{Settings: settings})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.ui.close)
	for _, change := range []input.LockChange{
		{Key: input.KeyCapsLock, On: true}, {Key: input.KeyCapsLock},
		{Key: input.KeyNumLock, On: true}, {Key: input.KeyNumLock},
		{Key: input.KeyScrollLock, On: true}, {Key: input.KeyScrollLock},
		{Key: input.KeyShift, On: true},
	} {
		a.handleInput(input.Decision{Lock: &change})
	}
	want := []string{"Caps Lock on", "Caps Lock off", "Num Lock on", "Num Lock off", "Scroll Lock on", "Scroll Lock off"}
	if !slices.Equal(voice.messages, want) {
		t.Fatalf("announcements = %q, want %q", voice.messages, want)
	}
}
