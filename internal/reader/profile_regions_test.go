// Copyright (c) 2026 Storm Dragon
// SPDX-License-Identifier: GPL-3.0-or-later

package reader

import (
	"reflect"
	"testing"

	"git.stormux.org/storm/fenrir/internal/command"
	"git.stormux.org/storm/fenrir/internal/screen"
)

func TestProfileRegionSnapshotsAreIndependentAndSurviveResize(t *testing.T) {
	r := New()
	r.Update(fixture("first", "second", "status"))
	regions := &screen.ReadingRegions{
		Window: &screen.Region{Right: 19, Bottom: 1},
		Live: map[string]screen.Region{
			"1":  {Left: 1, Top: 2, Bottom: 2, ToLineEnd: true},
			"10": {Right: 2},
		},
	}
	if err := r.RestoreReadingRegions(2, regions); err != nil {
		t.Fatal(err)
	}
	if got := r.CaptureReadingRegions(2); !reflect.DeepEqual(got, regions) {
		t.Fatal("slots or window lost", got)
	}
	regions.Window.Bottom = 0
	delete(regions.Live, "1")
	copy := r.CaptureReadingRegions(2)
	if copy.Window.Bottom != 1 || len(copy.Live) != 2 {
		t.Fatal("restoration retained caller-owned coordinates", copy)
	}
	copy.Window.Bottom = 0
	delete(copy.Live, "10")
	if got := r.CaptureReadingRegions(2); got.Window.Bottom != 1 || len(got.Live) != 2 {
		t.Fatal("capture exposed mutable reader state", got)
	}
	r.Update(fixture("small"))
	regionCommand(t, r, command.ReadLiveRegion1, "Live region 1 outside screen")
	r.Update(fixture("first", "second", "status widened"))
	regionCommand(t, r, command.ReadLiveRegion1, "tatus widened")
	other := fixture("other")
	other.Terminal = 3
	r.Update(other)
	regionCommand(t, r, command.ReadLiveRegion1, "Live region 1 not set")
	if err := r.RestoreReadingRegions(3, &screen.ReadingRegions{Live: map[string]screen.Region{"11": {}}}); err == nil {
		t.Fatal("invalid slot accepted")
	}
	if r.CaptureReadingRegions(3) != nil {
		t.Fatal("invalid restore changed another terminal")
	}
}
