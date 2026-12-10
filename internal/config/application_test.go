// Copyright (c) 2026 Storm Dragon
// SPDX-License-Identifier: GPL-3.0-or-later

package config

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestApplicationDocumentSparseInheritanceAndExplicitValues(t *testing.T) {
	path := filepath.Join(t.TempDir(), "applications", "ninjam.toml")
	base := Defaults()
	doc, err := OpenApplicationDocument(path, base)
	if err != nil {
		t.Fatal(err)
	}
	saved := base
	saved.Presentation.Speech.Rate = 12
	saved.Keyboard.WordEcho = true
	if err := doc.Save(saved); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	if strings.Contains(string(data), "driver") || strings.Contains(string(data), "automatic") || strings.Contains(string(data), "version") {
		t.Fatal("inherited values copied", string(data))
	}
	info, _ := os.Stat(path)
	if info.Mode().Perm() != 0600 {
		t.Fatal(info.Mode())
	}
	// A new ordinary voice is inherited; explicitly saved rate/echo survive.
	base.Presentation.Speech.Voice = "New default"
	base.Presentation.Speech.Rate = 12
	doc, err = OpenApplicationDocument(path, base)
	if err != nil || doc.Settings.Presentation.Speech.Voice != "New default" || !doc.Settings.Keyboard.WordEcho {
		t.Fatal(doc, err)
	}
	if err := doc.Save(doc.Settings); err != nil {
		t.Fatal(err)
	}
	base.Presentation.Speech.Rate = 60
	doc, err = OpenApplicationDocument(path, base)
	if err != nil || doc.Settings.Presentation.Speech.Rate != 12 {
		t.Fatal("explicit value equal to previous base lost", doc, err)
	}
	session := base
	session.Presentation.Speech.Enabled = false
	session.Reading.Automatic = false
	effective := doc.ApplyApplication(session)
	if effective.Presentation.Speech.Enabled || effective.Reading.Automatic || effective.Presentation.Speech.Rate != 12 {
		t.Fatal("session state overwritten", effective)
	}
}

func TestApplicationDocumentRejectsInvalidProfilesAndExternalChanges(t *testing.T) {
	path := filepath.Join(t.TempDir(), "profile.toml")
	for _, data := range []string{
		"[presentation.speech]\nrate = 101\n",
		"[presentation.speech]\nrate = 'fast'\n",
		"[presentation.speech]\ndriver = 'dectalk'\n",
		"[keyboard]\nlayout = 'laptop'\n",
		"[screen]\nignored_vts = [1]\n",
		"[reading]\nunknown = true\n",
		"[reading]\nmode = 'invalid'\n",
		"[broken",
	} {
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := OpenApplicationDocument(path, Defaults()); err == nil {
			t.Fatal("invalid profile accepted", data)
		}
	}
	if err := os.WriteFile(path, []byte("[presentation.speech]\nrate = 10\n"), 0600); err != nil {
		t.Fatal(err)
	}
	doc, err := OpenApplicationDocument(path, Defaults())
	if err != nil {
		t.Fatal(err)
	}
	changed := []byte("[presentation.speech]\nrate = 20\n")
	if err := os.WriteFile(path, changed, 0600); err != nil {
		t.Fatal(err)
	}
	if err := doc.Save(doc.Settings); err == nil {
		t.Fatal("external edit overwritten")
	}
	data, _ := os.ReadFile(path)
	if string(data) != string(changed) {
		t.Fatal(string(data))
	}
}

func TestApplicationVoiceSelectionSavedTogether(t *testing.T) {
	path := filepath.Join(t.TempDir(), "profile.toml")
	base := Defaults()
	base.Presentation.Speech.Module = "original-module"
	base.Presentation.Speech.Language = "en"
	doc, err := OpenApplicationDocument(path, base)
	if err != nil {
		t.Fatal(err)
	}
	chosen := base
	chosen.Presentation.Speech.Voice = "Application voice"
	if err := doc.Save(chosen); err != nil {
		t.Fatal(err)
	}
	base.Presentation.Speech.Module = "different-module"
	base.Presentation.Speech.Language = "fr"
	doc, err = OpenApplicationDocument(path, base)
	if err != nil || doc.Settings.Presentation.Speech.Module != "original-module" || doc.Settings.Presentation.Speech.Language != "en" || doc.Settings.Presentation.Speech.Voice != "Application voice" {
		t.Fatal("coupled voice selection changed", doc, err)
	}
}

func TestValidApplicationName(t *testing.T) {
	for name, want := range map[string]string{" Mutt ": "mutt", "irssi-2": "irssi-2", "w3m.x": "w3m.x"} {
		if got, err := ValidApplicationName(name); err != nil || got != want {
			t.Fatal(name, got, err)
		}
	}
	for _, name := range []string{"", "default", "Ninjam", "../x", ".hidden", "a b", "a/b", strings.Repeat("a", 65)} {
		if _, err := ValidApplicationName(name); err == nil {
			t.Fatal("accepted", name)
		}
	}
}

func TestSaveApplicationProfileDifferencesAndMerge(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "mutt.toml")
	base := Defaults()
	current := base
	current.Presentation.Speech.Rate = base.Presentation.Speech.Rate + 10
	current.Presentation.Progress.OnlyWhenSpeechOff = true
	current.Keyboard.Devices = []string{"/dev/input/event9"} // Not an application setting.
	if err := SaveApplicationProfile(path, base, current, false, nil); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	if !strings.Contains(string(data), "rate") || strings.Contains(string(data), "devices") || strings.Contains(string(data), "pitch") {
		t.Fatal(string(data))
	}
	// Merge keeps the saved rate when the current rate is the main setting,
	// and adds the newly changed echo.
	current = base
	current.Keyboard.WordEcho = !base.Keyboard.WordEcho
	if err := SaveApplicationProfile(path, base, current, true, nil); err != nil {
		t.Fatal(err)
	}
	doc, err := OpenApplicationDocument(path, base)
	if err != nil || doc.Settings.Presentation.Speech.Rate != base.Presentation.Speech.Rate+10 || doc.Settings.Keyboard.WordEcho == base.Keyboard.WordEcho || !doc.Settings.Presentation.Progress.OnlyWhenSpeechOff {
		t.Fatal(doc.Settings.Presentation.Speech, err)
	}
	ids, err := ListCustomApplications(dir)
	if err != nil || len(ids) != 1 || ids[0] != "mutt" {
		t.Fatal(ids, err)
	}
	if ids, err := ListCustomApplications(filepath.Join(dir, "missing")); err != nil || len(ids) != 0 {
		t.Fatal(ids, err)
	}
}

func TestImportApplicationsConfinedValidatedAndSkipsExisting(t *testing.T) {
	source, destination, outside := t.TempDir(), t.TempDir(), t.TempDir()
	write := func(dir, name, data string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(source, "mutt.toml", "[presentation.speech]\nrate = 20\n")
	write(source, "ninjam.toml", "[keyboard]\nword_echo = true\n")
	write(source, "broken.toml", "root:x:0:0:secret\n")
	write(source, "notes.txt", "ignored")
	write(outside, "secret.toml", "[presentation.speech]\nrate = 33\n")
	if err := os.Symlink(filepath.Join(outside, "secret.toml"), filepath.Join(source, "escape.toml")); err != nil {
		t.Fatal(err)
	}
	write(destination, "ninjam.toml", "[keyboard]\nword_echo = false\n")
	result, err := ImportApplications(source, destination)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(result.Imported, ",") != "mutt" || strings.Join(result.Skipped, ",") != "ninjam" || len(result.Invalid) != 2 {
		t.Fatalf("%+v", result)
	}
	for _, invalid := range result.Invalid {
		if strings.Contains(invalid, "secret") && !strings.HasPrefix(invalid, "escape.toml") {
			t.Fatal("file contents reported", invalid)
		}
	}
	if _, err := os.Stat(filepath.Join(destination, "escape.toml")); err == nil {
		t.Fatal("symlink outside the source was imported")
	}
	data, _ := os.ReadFile(filepath.Join(destination, "ninjam.toml"))
	if !strings.Contains(string(data), "false") {
		t.Fatal("existing profile overwritten")
	}
	doc, err := OpenApplicationDocument(filepath.Join(destination, "mutt.toml"), Defaults())
	if err != nil || doc.Settings.Presentation.Speech.Rate != 20 {
		t.Fatal(err)
	}
}

func TestSaveApplicationProfileMergesSpeechSelectionTogether(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mutt.toml")
	base := Defaults()
	current := base
	current.Presentation.Speech.Module = "old-module"
	current.Presentation.Speech.Voice = "Old voice"
	if err := SaveApplicationProfile(path, base, current, false, nil); err != nil {
		t.Fatal(err)
	}
	current = base
	current.Presentation.Speech.Module = "new-module"
	if err := SaveApplicationProfile(path, base, current, true, nil); err != nil {
		t.Fatal(err)
	}
	doc, err := OpenApplicationDocument(path, base)
	if err != nil {
		t.Fatal(err)
	}
	if got := doc.Settings.Presentation.Speech; got.Module != "new-module" || got.Voice != "" {
		t.Fatal("old voice merged into a new module", got)
	}
}

func TestCreateApplicationProfileNeverOverwritesExisting(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mutt.toml")
	original := []byte("[presentation.speech]\nrate = 13\n")
	if err := os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}
	if err := SaveApplicationProfile(path, Defaults(), Defaults(), false, nil); !os.IsExist(err) {
		t.Fatal("creation did not report an existing profile", err)
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != string(original) {
		t.Fatal("existing profile overwritten", string(data), err)
	}
}

func TestConcurrentProfileImportsKeepOneCompleteProfile(t *testing.T) {
	destination := t.TempDir()
	sources := []string{t.TempDir(), t.TempDir()}
	for index, source := range sources {
		data := "[presentation.speech]\nrate = 13\n"
		if index == 1 {
			data = "[presentation.speech]\nrate = 27\n"
		}
		if err := os.WriteFile(filepath.Join(source, "mutt.toml"), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	var workers sync.WaitGroup
	results := make(chan ImportResult, len(sources))
	start := make(chan struct{})
	for _, source := range sources {
		workers.Go(func() {
			<-start
			result, err := ImportApplications(source, destination)
			if err != nil {
				t.Error(err)
			}
			results <- result
		})
	}
	close(start)
	workers.Wait()
	close(results)
	imported, skipped := 0, 0
	for result := range results {
		imported += len(result.Imported)
		skipped += len(result.Skipped)
	}
	if imported != 1 || skipped != 1 {
		t.Fatal("concurrent imports overwrote a profile", imported, skipped)
	}
	doc, err := OpenApplicationDocument(filepath.Join(destination, "mutt.toml"), Defaults())
	if err != nil {
		t.Fatal(err)
	}
	if rate := doc.Settings.Presentation.Speech.Rate; rate != 13 && rate != 27 {
		t.Fatal("import produced an incomplete profile", rate)
	}
}

func TestImportApplicationsPreservesSparseSpeechInheritance(t *testing.T) {
	source, destination := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(source, "mutt.toml"), []byte("[presentation.speech]\nlanguage = 'fr'\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := ImportApplications(source, destination); err != nil {
		t.Fatal(err)
	}
	base := Defaults()
	base.Presentation.Speech.Module = "ordinary-module"
	base.Presentation.Speech.Voice = "Ordinary voice"
	doc, err := OpenApplicationDocument(filepath.Join(destination, "mutt.toml"), base)
	if err != nil {
		t.Fatal(err)
	}
	got := doc.ApplyApplication(base).Presentation.Speech
	if got.Module != base.Presentation.Speech.Module || got.Voice != base.Presentation.Speech.Voice || got.Language != "fr" {
		t.Fatal("import filled omitted fields instead of inheriting them", got)
	}
}
