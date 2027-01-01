// Copyright (c) 2026 Storm Dragon
// SPDX-License-Identifier: GPL-3.0-or-later

package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"git.stormux.org/storm/fenrir/internal/screen"
)

func TestApplicationRegionsSaveMergeImportAndClear(t *testing.T) {
	path := filepath.Join(t.TempDir(), "vim.toml")
	regions := &screen.ReadingRegions{
		Window: &screen.Region{Right: 79, Bottom: 22},
		Live: map[string]screen.Region{
			"1":  {Left: 3, Top: 23, Bottom: 23, ToLineEnd: true},
			"10": {Left: 1, Top: 2, Right: 4, Bottom: 3},
		},
	}
	base := Defaults()
	if err := SaveApplicationProfile(path, base, base, false, regions); err != nil {
		t.Fatal(err)
	}
	check := func(path string, want *screen.ReadingRegions) *Document {
		t.Helper()
		doc, err := OpenApplicationDocument(path, base)
		if err != nil || !reflect.DeepEqual(doc.ReadingRegions, want) {
			t.Fatalf("saved regions differ: %+v, %v", doc, err)
		}
		return doc
	}
	check(path, regions)
	current := base
	current.Presentation.Speech.Rate = 20
	if err := SaveApplicationProfile(path, base, current, true, nil); err != nil {
		t.Fatal(err)
	}
	doc := check(path, regions)
	if doc.Settings.Presentation.Speech.Rate != 20 {
		t.Fatal("settings were lost while preserving regions")
	}
	destination := t.TempDir()
	result, err := ImportApplications(filepath.Dir(path), destination)
	if err != nil || !reflect.DeepEqual(result.Imported, []string{"vim"}) {
		t.Fatal(result, err)
	}
	check(filepath.Join(destination, "vim.toml"), regions)
	doc.ReadingRegions = nil
	if err := doc.Save(doc.Settings); err != nil {
		t.Fatal(err)
	}
	check(path, nil)
	data, err := os.ReadFile(path)
	if err != nil || strings.Contains(string(data), "reading_regions") {
		t.Fatal("cleared coordinates remained on disk", string(data), err)
	}
}

func TestApplicationRegionsStrictValidation(t *testing.T) {
	for _, data := range []string{
		"reading_regions = false",
		"[reading_regions]\nunknown = true",
		"[reading_regions.window]\nleft = -1",
		"[reading_regions.window]\nleft = 3\nright = 2",
		"[reading_regions.window]\ntop = 3\nbottom = 2",
		"[reading_regions.window]\ntop = 'three'",
		"[reading_regions.window]\nunknown = 2",
		"[reading_regions.live.0]\nleft = 1",
		"[reading_regions.live.11]\nleft = 1",
		"[reading_regions.live.01]\nleft = 1",
		"[reading_regions.live.first]\nleft = 1",
		"[reading_regions.live.1]\nleft = -1",
		"[reading_regions.live.1]\nleft = 3\nright = 2",
		"[reading_regions.live.1]\nunknown = true",
	} {
		t.Run(data, func(t *testing.T) {
			source := t.TempDir()
			path := filepath.Join(source, "vim.toml")
			if err := os.WriteFile(path, []byte(data), 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := OpenApplicationDocument(path, Defaults()); err == nil {
				t.Fatal("invalid region metadata accepted")
			}
			result, err := ImportApplications(source, t.TempDir())
			if err != nil || len(result.Imported) != 0 || len(result.Invalid) != 1 {
				t.Fatal("invalid region metadata imported", result, err)
			}
		})
	}
}
