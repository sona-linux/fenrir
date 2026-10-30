// Copyright (c) 2026 Storm Dragon
// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"context"
	"errors"
	"git.stormux.org/storm/fenrir/internal/config"
	"git.stormux.org/storm/fenrir/internal/interaction"
	"git.stormux.org/storm/fenrir/internal/spellcheck"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type SpellDictionary struct{}

func (*SpellDictionary) Check(word string) (bool, error) { return word == "hello", nil }
func (*SpellDictionary) Suggest(string) ([]string, error) {
	return []string{"hello", "help", "held"}, nil
}
func (*SpellDictionary) Close() {}

func receive_spelling(t *testing.T, menu *spellcheckMenu) spellcheck.Result {
	t.Helper()
	select {
	case result := <-menu.service.Results():
		menu.result(result)
		return result
	case <-time.After(time.Second):
		t.Fatal("spellcheck worker did not finish")
		return spellcheck.Result{}
	}
}

func TestSpellcheckMenuSuggestionsFilterCopyCancelAndEditableSource(t *testing.T) {
	service := spellcheck.New_service(context.Background(), spellcheck.Options{Language: "en_US", ExceptionsPath: filepath.Join(t.TempDir(), "exceptions.json"), OpenDictionary: func(string) (spellcheck.Dictionary, error) { return &SpellDictionary{}, nil }})
	defer service.Close()
	clipboard, _, _, _ := clipboard_fixture()
	clipboard.add("original", false)
	ui := new_internal_ui(context.Background(), &fakeKeys{}, &fakeVoice{})
	menu := &spellcheckMenu{ui: ui, service: service, clipboards: clipboard}
	menu.open("helo")
	receive_spelling(t, menu)
	ui.handle(interaction.Key{Name: "tab"})
	ui.handle(interaction.Key{Name: "tab"})
	ui.handle(interaction.Key{Text: "zz"})
	ui.handle(interaction.Key{Name: "enter"})
	if !ui.active {
		t.Fatal("empty suggestions closed menu")
	}
	ui.handle(interaction.Key{Name: "escape"})
	if text, _ := clipboard.history.Current(); text != "original" {
		t.Fatal(text)
	}
	menu.open("helo")
	receive_spelling(t, menu)
	ui.handle(interaction.Key{Name: "tab"})
	ui.handle(interaction.Key{Name: "tab"})
	ui.handle(interaction.Key{Text: "hel"})
	ui.handle(interaction.Key{Name: "right"})
	ui.handle(interaction.Key{Name: "enter"})
	if text, _ := clipboard.history.Current(); text != "help" || ui.active {
		t.Fatal(text, ui.active)
	}
	menu.open("helo")
	receive_spelling(t, menu)
	ui.handle(interaction.Key{Name: "tab"})
	ui.handle(interaction.Key{Text: "a", Ctrl: true})
	ui.handle(interaction.Key{Text: "hello"})
	ui.handle(interaction.Key{Name: "enter"})
	if result := receive_spelling(t, menu); result.Word != "hello" || !result.Correct {
		t.Fatal(result)
	}
	if control, _ := ui.session.Focused_control(); control.ID != "word" || control.Text != "hello" {
		t.Fatal(control)
	}
	ui.close()
	menu.open("other")
	menu.result(spellcheck.Result{Request: spellcheck.Request{Generation: menu.generation - 1}, Suggestions: []string{"wrong"}})
	if len(ui.session.Values()["suggestions.suggestions"].Choices) != 0 {
		t.Fatal("stale response applied")
	}
	ui.close()
}

func TestSpellcheckExceptionAddDeleteUndoAndCopy(t *testing.T) {
	service := spellcheck.New_service(context.Background(), spellcheck.Options{Language: "en_US", ExceptionsPath: filepath.Join(t.TempDir(), "exceptions.json"), OpenDictionary: func(string) (spellcheck.Dictionary, error) { return &SpellDictionary{}, nil }})
	defer service.Close()
	clipboard, _, _, _ := clipboard_fixture()
	ui := new_internal_ui(context.Background(), &fakeKeys{}, &fakeVoice{})
	menu := &spellcheckMenu{ui: ui, service: service, clipboards: clipboard}
	menu.open("Fenrir")
	receive_spelling(t, menu)
	ui.handle(interaction.Key{Name: "right"})
	ui.handle(interaction.Key{Name: "tab"})
	ui.handle(interaction.Key{Name: "enter"})
	if result := receive_spelling(t, menu); result.Err != nil {
		t.Fatal(result)
	}
	ui.handle(interaction.Key{Name: "tab"})
	ui.handle(interaction.Key{Name: "tab"})
	ui.handle(interaction.Key{Text: "fen"})
	ui.handle(interaction.Key{Name: "delete", Repeat: true})
	if menu.busy {
		t.Fatal("held Delete removed exception")
	}
	ui.handle(interaction.Key{Name: "delete"})
	receive_spelling(t, menu)
	if !ui.active || len(ui.session.Values()["exceptions.exceptions"].Choices) != 0 {
		t.Fatal("remove did not retain empty grid")
	}
	ui.handle(interaction.Key{Name: "tab"})
	ui.handle(interaction.Key{Name: "enter"})
	receive_spelling(t, menu)
	ui.handle(interaction.Key{Name: "tab", Shift: true})
	control, _ := ui.session.Focused_control()
	if control.Text != "fen" || len(control.Choices) != 1 {
		t.Fatal(control)
	}
	ui.handle(interaction.Key{Name: "enter"})
	if text, _ := clipboard.history.Current(); text != "Fenrir" || ui.active {
		t.Fatal(text, ui.active)
	}
}

func TestSpellcheckMenuMissingDictionaryAndCaptureFailure(t *testing.T) {
	service := spellcheck.New_service(context.Background(), spellcheck.Options{ExceptionsPath: filepath.Join(t.TempDir(), "exceptions.json"), OpenDictionary: func(string) (spellcheck.Dictionary, error) { return nil, errors.New("missing dictionary") }})
	defer service.Close()
	voice := &fakeVoice{}
	clipboard, _, _, _ := clipboard_fixture()
	ui := new_internal_ui(context.Background(), &fakeKeys{}, voice)
	menu := &spellcheckMenu{ui: ui, service: service, clipboards: clipboard}
	menu.open("helo")
	receive_spelling(t, menu)
	if !ui.active || !strings.Contains(strings.Join(voice.messages, "|"), "missing dictionary") {
		t.Fatal(voice.messages)
	}
	ui.close()
	ui.keys = &fakeKeys{captureErr: errors.New("capture refused")}
	menu.open("helo")
	if ui.active {
		t.Fatal("capture failure opened menu")
	}
}

func TestSpellcheckReadingPreviewCancelAndSave(t *testing.T) {
	for _, save := range []bool{false, true} {
		settings := config.Defaults()
		path := filepath.Join(t.TempDir(), "settings.toml")
		if err := config.Save(path, settings); err != nil {
			t.Fatal(err)
		}
		voice := &fakeVoice{}
		a := settings_ui_application(t, &fakeKeys{}, voice, path)
		ui := a.ui
		live := &a.settings.live.Reading
		ui.open_settings(settings, path)
		receive_ui(t, ui)
		for range 8 {
			if strings.Contains(ui.session.Describe(), "Reading tab") {
				break
			}
			ui.handle(interaction.Key{Name: "right"})
		}
		for range 32 {
			ui.handle(interaction.Key{Name: "tab"})
			if control, ok := ui.session.Focused_control(); ok && control.ID == "spellcheck" {
				break
			}
		}
		ui.handle(interaction.Key{Name: "space"})
		if live.Spellcheck {
			t.Fatal("checkbox preview did not take effect")
		}
		if save {
			for range 32 {
				ui.handle(interaction.Key{Name: "tab"})
				if ui.session.Describe() == "OK button" {
					break
				}
			}
			ui.handle(interaction.Key{Name: "enter"})
			finish_persistence(t, a, false)
		} else {
			ui.handle(interaction.Key{Name: "escape"})
		}
		saved, _, err := config.Load(path, nil)
		if err != nil || live.Spellcheck != !save || saved.Reading.Spellcheck != !save {
			t.Fatal(save, live, saved.Reading, err)
		}
	}
}
