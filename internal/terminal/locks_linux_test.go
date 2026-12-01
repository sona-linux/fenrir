// Fenrir console screen reader.
// Copyright (c) 2026 Storm Dragon
// SPDX-License-Identifier: GPL-3.0-or-later

//go:build linux && cgo

package terminal

import (
	"testing"

	"git.stormux.org/storm/fenrir/internal/input"
)

func TestOrderedLockNotifications(t *testing.T) {
	s := &Session{lockPending: map[int]lockPress{
		66: {key: input.KeyCapsLock, before: input.LockCaps},
		77: {key: input.KeyNumLock, before: input.LockCaps},
	}}
	// An unchanged press waits for its release. A second lock must not
	// overwrite it while both keys are down.
	if got := s.observeLockEvent(66, input.LockCaps); got != nil {
		t.Fatal("unchanged lock announced", got)
	}
	if got := s.observeLockEvent(77, input.LockCaps|input.LockNum); got == nil || *got != (input.LockChange{Key: input.KeyNumLock, On: true}) {
		t.Fatal("Num Lock transition lost", got)
	}
	if got := s.observeLockEvent(66, input.LockNum); got == nil || *got != (input.LockChange{Key: input.KeyCapsLock}) {
		t.Fatal("Caps Lock release transition lost", got)
	}
	if len(s.lockPending) != 0 {
		t.Fatal("resolved locks retained", s.lockPending)
	}
	if got := s.observeLockEvent(66, input.LockCaps); got != nil {
		t.Fatal("lock announced without a forwarded press", got)
	}
}
