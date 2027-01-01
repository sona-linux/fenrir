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

//go:build linux && cgo

package console

import (
	"errors"
	"slices"
	"testing"

	"git.stormux.org/storm/fenrir/internal/input"
)

func fakeLocks(t *testing.T, states ...uint8) {
	t.Helper()
	previous := readLocks
	t.Cleanup(func() { readLocks = previous })
	readLocks = func() (uint8, error) {
		if len(states) == 0 {
			return 0, errors.New("unexpected lock query")
		}
		state := states[0]
		states = states[1:]
		return state, nil
	}
}

func TestNumLockPressRefreshesPassStateForQueuedKeys(t *testing.T) {
	for _, test := range []struct {
		name          string
		before, after uint8
		want          bool
	}{
		{"on", 0, input.LockNum, true},
		{"off", input.LockNum, 0, false},
	} {
		fakeLocks(t, test.before, test.after)
		device := &Device{}
		numLock := !test.want // the stale value sampled before the pass
		device.armLock(input.KeyNumLock, &numLock)
		locks := device.resolveLocks(&numLock)
		if numLock != test.want {
			t.Errorf("%s: pass Num Lock = %v, want %v", test.name, numLock, test.want)
		}
		if !slices.Equal(locks, []input.LockChange{{Key: input.KeyNumLock, On: test.want}}) {
			t.Errorf("%s: announcements = %+v", test.name, locks)
		}
	}
}

func TestStaleNumLockIsCorrectedEvenWhenKeyDoesNotToggle(t *testing.T) {
	// Application keypad mode consumes Num Lock; the real state still wins.
	fakeLocks(t, input.LockNum, input.LockNum)
	device := &Device{}
	numLock := false
	device.armLock(input.KeyNumLock, &numLock)
	if lock := device.resolveLocks(&numLock); lock != nil {
		t.Fatal("announced an unchanged lock", lock)
	}
	if !numLock {
		t.Fatal("stale Num Lock kept")
	}
}

func TestLockQueryFailureKeepsStateAndStaysSilent(t *testing.T) {
	fakeLocks(t) // every query fails
	device := &Device{}
	numLock := true
	device.armLock(input.KeyNumLock, &numLock)
	if lock := device.resolveLocks(&numLock); lock != nil || !numLock || len(device.lockKeys) != 0 {
		t.Fatal("failed query changed state or announced", lock, numLock, device.lockKeys)
	}
}

func TestAllLockChangesInPacketAreReported(t *testing.T) {
	fakeLocks(t, input.LockCaps, input.LockNum)
	device := &Device{}
	numLock := false
	device.armLock(input.KeyCapsLock, &numLock)
	device.armLock(input.KeyNumLock, &numLock)
	want := []input.LockChange{{Key: input.KeyCapsLock}, {Key: input.KeyNumLock, On: true}}
	if got := device.resolveLocks(&numLock); !slices.Equal(got, want) {
		t.Fatalf("announcements = %+v, want %+v", got, want)
	}
	if !numLock || len(device.lockKeys) != 0 {
		t.Fatal("packet state not refreshed", numLock, device.lockKeys)
	}
}

func TestLockResultQueryFailureDiscardsPacket(t *testing.T) {
	fakeLocks(t, input.LockNum) // baseline succeeds, result query fails
	device := &Device{}
	numLock := true
	device.armLock(input.KeyNumLock, &numLock)
	if locks := device.resolveLocks(&numLock); len(locks) != 0 || !numLock || len(device.lockKeys) != 0 {
		t.Fatal("failed result query changed state or retained packet", locks, numLock, device.lockKeys)
	}
}
