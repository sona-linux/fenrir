// Copyright (c) 2026 Storm Dragon
// SPDX-License-Identifier: GPL-3.0-or-later

package input

import "testing"

func TestHistoryMetadataOnlyForForwardedBareArrows(t *testing.T) {
	for _, key := range []uint16{KeyUp, KeyDown} {
		router := desktopRouter(t)
		for _, value := range []int32{1, 2} {
			got := router.Key(0, key, value, false, false)
			if !got.Forward || !got.History || !got.Interrupt || got.Typing || got.Deletion {
				t.Fatal("history press/repeat metadata", key, value, got)
			}
		}
		if got := router.Key(0, key, 2, false, true); got.History || got.Interrupt {
			t.Fatal("state sync became history", got)
		}
		if got := router.Key(0, key, 0, false, false); !got.Forward || got.History {
			t.Fatal("history release changed", got)
		}
		for _, modifier := range []uint16{KeyCtrl, KeyRightCtrl, KeyAlt, KeyRightAlt, KeyShift, KeyRightShift, KeyMeta, KeyRightMeta, KeyInsert} {
			router := desktopRouter(t)
			router.Key(1, modifier, 1, false, false)
			for _, value := range []int32{1, 2} {
				if got := router.Key(0, key, value, false, false); got.History {
					t.Fatal("modified arrow became history", key, modifier, value, got)
				}
			}
		}
	}
	for _, key := range []uint16{KeyLeft, KeyRight, KeyEnter, KeyKP8, KeyKP2} {
		for _, numLock := range []bool{false, true} {
			router := desktopRouter(t)
			if got := router.Key(0, key, 1, numLock, false); got.History {
				t.Fatal("other input became history", key, numLock, got)
			}
		}
	}
}
