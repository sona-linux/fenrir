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
	"log/slog"
	"maps"
	"reflect"
	"sort"
	"strings"
	"time"

	"git.stormux.org/storm/fenrir/internal/command"
	"git.stormux.org/storm/fenrir/internal/config"
	"git.stormux.org/storm/fenrir/internal/i18n"
	"git.stormux.org/storm/fenrir/internal/preferences"
	"git.stormux.org/storm/fenrir/internal/speech"
	"git.stormux.org/storm/screenreader-common/quicksettings"
	"git.stormux.org/storm/screenreader-common/voiceprofiles"
)

// quickSavedVoice is the voice-profile choice for the saved speech settings.
// Profile names are visible text, so this identifier cannot collide.
const quickSavedVoice = "\x00saved"

type quickSettings struct {
	selectionChanged bool
	menu             *quicksettings.Menu
	categories       []quicksettings.Category
	definitions      map[string]config.Definition
	changed          bool
	discovery        preferences.Discovery
	selectSpeech     func(config.Speech, func(error, bool))
	savedVoice       *voiceprofiles.Profile // Saved speech settings; nil when unknown.
	revision         uint64
	fields           map[string]uint64
}

func new_quick_settings(driverID string) *quickSettings {
	driver, _ := speech.Find_driver(driverID) // Startup settings are validated.
	var sections []config.Section
	var visit func([]config.Section)
	visit = func(groups []config.Section) {
		for _, group := range groups {
			sections = append(sections, group)
			visit(group.Sections)
		}
	}
	visit(config.Sections())
	menu := &quickSettings{definitions: make(map[string]config.Definition)}
	var categories []quicksettings.Category
	for _, section := range config.Ordered_sections(sections, []string{"presentation.speech", "reading", "keyboard"}) {
		category := quicksettings.Category{ID: section.ID, Label: section.Label}
		for _, definition := range section.Settings {
			if definition.ChoiceSource == "speech-module" && driver.Modules == nil {
				continue
			}
			if (definition.ChoiceSource == "speech-language" || definition.ChoiceSource == "speech-voice") && driver.Voices == nil {
				continue
			}
			if definition.QuickLabel == "" {
				continue
			}
			entry := quicksettings.Entry{ID: definition.Path, Label: definition.QuickLabel}
			switch {
			case definition.Kind == reflect.Bool:
				entry.Kind = quicksettings.Toggle
			case definition.ChoiceSource != "":
				entry.Kind, entry.EmptyIsDefault = quicksettings.Choice, speech_choice(definition.ChoiceSource)
			default:
				// Python's 0.05 normalized step on the 200-point SSIP scale.
				entry.Kind, entry.Min, entry.Max, entry.Step = quicksettings.Range, int(definition.Min), int(definition.Max), 10
			}
			menu.definitions[entry.ID] = definition
			category.Entries = append(category.Entries, entry)
		}
		if section.ID == "presentation.speech" {
			ranks := map[string]int{"module": 0, "language": 1, "voice": 2, "rate": 3, "pitch": 4, "volume": 5}
			sort.SliceStable(category.Entries, func(i, j int) bool {
				return ranks[strings.TrimPrefix(category.Entries[i].ID, "presentation.speech.")] < ranks[strings.TrimPrefix(category.Entries[j].ID, "presentation.speech.")]
			})
		}
		categories = append(categories, category)
	}
	menu.categories = categories
	menu.menu = quicksettings.New(categories, quicksettings.Messages{Translate: i18n.T})
	return menu
}

// clone keeps override snapshots independent of later navigation.
func (q quickSettings) clone() quickSettings {
	q.fields = maps.Clone(q.fields)
	q.menu = q.menu.Clone()
	return q
}

// quickHost reads Fenrir's typed settings for the shared menu.
type quickHost struct {
	quick    *quickSettings
	settings *config.Settings
}

func (h quickHost) Value(entry quicksettings.Entry) quicksettings.Value {
	if entry.ID == "voice-profile" {
		return quicksettings.Value{Choice: h.quick.voice_profile_choice(*h.settings)}
	}
	switch value := h.quick.definitions[entry.ID].Value(*h.settings).(type) {
	case bool:
		return quicksettings.Value{Checked: value}
	case string:
		return quicksettings.Value{Choice: value}
	case int:
		return quicksettings.Value{Number: value}
	}
	panic("unsupported quick setting: " + entry.ID)
}

func (h quickHost) Options(entry quicksettings.Entry) []quicksettings.Option {
	if entry.ID == "voice-profile" {
		options := []quicksettings.Option{}
		if h.quick.voice_profile_choice(*h.settings) == "" {
			options = append(options, quicksettings.Option{ID: "", Label: "Custom"})
		}
		if h.quick.savedVoice != nil {
			options = append(options, quicksettings.Option{ID: quickSavedVoice, Label: "Default"})
		}
		for _, p := range h.settings.VoiceProfiles.Profiles {
			options = append(options, quicksettings.Option{ID: p.Name, Label: p.Name, Literal: true})
		}
		return options
	}
	definition := h.quick.definitions[entry.ID]
	choices := definition.Choices(*h.settings)
	if speech_choice(definition.ChoiceSource) {
		choices = h.quick.discovery.Choices(*h.settings)[entry.ID]
	}
	options := make([]quicksettings.Option, 0, len(choices))
	for _, choice := range choices {
		options = append(options, quicksettings.Option{ID: choice.ID, Label: choice.Label})
	}
	return options
}

func (h quickHost) set(entry quicksettings.Entry, value quicksettings.Value, settings *config.Settings) {
	definition := h.quick.definitions[entry.ID]
	var typed any
	switch entry.Kind {
	case quicksettings.Toggle:
		typed = value.Checked
	case quicksettings.Choice:
		typed = value.Choice
	default:
		typed = value.Number
	}
	if err := definition.Set(settings, typed); err != nil {
		panic(err)
	}
}

// Overlay only the curated quick settings, preserving file-only and session
// choices such as automatic reading, mute and the attribute feedback override.
func copy_quick_settings(target *config.Settings, source config.Settings) {
	for _, definition := range config.Definitions() {
		if definition.QuickLabel != "" && !speech_choice(definition.ChoiceSource) {
			if err := definition.Set(target, definition.Value(source)); err != nil {
				panic(err)
			}
		}
	}
}

func speech_parameters(settings config.Settings) speech.Parameters {
	voice := settings.Presentation.Speech
	return speech.Parameters{Rate: voice.Rate, Pitch: voice.Pitch, Volume: voice.Volume}
}

var quickCommands = map[command.ID]quicksettings.Command{
	command.CurrentQuickEntry:     quicksettings.CurrentEntry,
	command.CurrentQuickValue:     quicksettings.CurrentValue,
	command.NextQuickEntry:        quicksettings.NextEntry,
	command.PreviousQuickEntry:    quicksettings.PreviousEntry,
	command.NextQuickValue:        quicksettings.NextValue,
	command.PreviousQuickValue:    quicksettings.PreviousValue,
	command.NextQuickCategory:     quicksettings.NextCategory,
	command.PreviousQuickCategory: quicksettings.PreviousCategory,
}

func (q *quickSettings) command(id command.ID, settings *config.Settings, voice Speaker) bool {
	quickCommand, ok := quickCommands[id]
	if !ok {
		return false
	}
	fresh := new_quick_settings(settings.Presentation.Speech.Driver)
	if len(settings.VoiceProfiles.Profiles) > 0 {
		for index := range fresh.categories {
			if fresh.categories[index].ID == "presentation.speech" {
				fresh.categories[index].Entries = append(fresh.categories[index].Entries, quicksettings.Entry{ID: "voice-profile", Label: "Voice profile", Kind: quicksettings.Choice})
			}
		}
	}
	q.definitions = fresh.definitions
	if !q.menu.Replace(fresh.categories) && quicksettings.IsValueChange(quickCommand) {
		voice.Say(i18n.T("The selected setting is no longer available"))
		return true
	}
	host := quickHost{quick: q, settings: settings}
	result := q.menu.Handle(quickCommand, host)
	if !result.Changed {
		voice.Say(result.Text)
		return true
	}
	if result.Entry.ID == "voice-profile" {
		p, ok := settings.VoiceProfiles.Find(result.Value.Choice)
		if result.Value.Choice == quickSavedVoice && q.savedVoice != nil {
			p, ok = *q.savedVoice, true
		}
		if !ok {
			voice.Say(i18n.T("Choose a saved voice profile"))
			return true
		}
		candidate, err := config.Apply_primary_voice(*settings, p)
		if err != nil {
			voice.Say(err.Error())
			return true
		}
		if q.selectSpeech == nil {
			voice.Say(i18n.T("Voice profile was not changed"))
			return true
		}
		selectionRevision := q.revision
		q.selectSpeech(candidate.Presentation.Speech, func(err error, present bool) {
			if err != nil {
				if present {
					voice.Say(i18n.T("Voice profile was not changed"))
				}
				return
			}
			// A later numeric adjustment belongs to the new primary too.
			if q.fields["presentation.speech.rate"] > selectionRevision {
				candidate.Presentation.Speech.Rate = settings.Presentation.Speech.Rate
			}
			if q.fields["presentation.speech.pitch"] > selectionRevision {
				candidate.Presentation.Speech.Pitch = settings.Presentation.Speech.Pitch
			}
			if q.fields["presentation.speech.volume"] > selectionRevision {
				candidate.Presentation.Speech.Volume = settings.Presentation.Speech.Volume
			}
			enabled := settings.Presentation.Speech.Enabled
			settings.Presentation.Speech = candidate.Presentation.Speech
			settings.Presentation.Speech.Enabled = enabled
			voice.Configure(speech_parameters(*settings))
			q.changed = true
			q.selectionChanged = true
			for _, path := range []string{"presentation.speech.driver", "presentation.speech.hardware_device", "presentation.speech.hardware_baud_rate", "presentation.speech.module", "presentation.speech.language", "presentation.speech.voice", "presentation.speech.rate", "presentation.speech.pitch", "presentation.speech.volume"} {
				q.mark_changed(path)
			}
			if present {
				voice.Say(result.Text)
			}
		})
		return true
	}
	definition := q.definitions[result.Entry.ID]
	if speech_choice(definition.ChoiceSource) && q.selectSpeech != nil {
		candidate := *settings
		host.set(result.Entry, result.Value, &candidate)
		if definition.ChoiceSource == "speech-module" {
			candidate.Presentation.Speech.Language = ""
			candidate.Presentation.Speech.Voice = ""
		}
		if definition.ChoiceSource == "speech-language" {
			candidate.Presentation.Speech.Voice = ""
		}
		q.selectSpeech(candidate.Presentation.Speech, func(err error, present bool) {
			if err != nil {
				slog.Warn("speech selection failed", "error", err, "at", time.Now())
				if present {
					voice.Say(i18n.T("Voice test failed"))
				}
				return
			}
			copy_speech_selection(&settings.Presentation.Speech, candidate.Presentation.Speech)
			q.changed = true
			q.selectionChanged = true
			for _, path := range []string{"presentation.speech.module", "presentation.speech.language", "presentation.speech.voice"} {
				q.mark_changed(path)
			}
			if present {
				voice.Say(result.Text)
			}
		})
		return true
	}
	host.set(result.Entry, result.Value, settings)
	if result.Entry.Kind == quicksettings.Range {
		voice.Configure(speech_parameters(*settings))
	}
	q.changed = true
	q.mark_changed(result.Entry.ID)
	voice.Say(result.Text)
	return true
}

func (q *quickSettings) mark_changed(path string) {
	if q.fields == nil {
		q.fields = make(map[string]uint64)
	}
	q.revision++
	q.fields[path] = q.revision
}

// Direct saves keep disk I/O off the input loop. Only one save is admitted at
// a time; the captured settings remain an immutable snapshot for that write.
type settingsSaver struct {
	busy     bool
	results  chan error
	snapshot config.Settings
	revision uint64
	reply    chan string
	menuDone func(error)
}

func (s *settingsSaver) save(ctx context.Context, path string, settings config.Settings) bool {
	return s.start(ctx, settings, func() error {
		doc, err := config.Open_document(path, settings)
		if err != nil {
			return err
		}
		return doc.Save(settings)
	})
}

func (s *settingsSaver) start(ctx context.Context, settings config.Settings, write func() error) bool {
	if s.busy {
		return false
	}
	s.busy = true
	s.snapshot = settings
	s.reply = nil
	go func() {
		err := write()
		select {
		case s.results <- err:
		case <-ctx.Done():
		}
	}()
	return true
}

func (s *settingsSaver) result(err error, voice Speaker) {
	s.busy = false
	if err != nil {
		slog.Warn("save settings failed", "error", err, "at", time.Now())
		voice.Say(i18n.T("Failed to save settings."))
		return
	}
	voice.Say(i18n.T("Settings saved."))
}

// voice_profile_choice names the matching profile, then the saved voice, and
// otherwise reports a custom session voice.
func (q *quickSettings) voice_profile_choice(settings config.Settings) string {
	primary := config.Primary_voice(settings)
	if name := settings.VoiceProfiles.Matching(primary); name != "" {
		return name
	}
	if q.savedVoice != nil && voiceprofiles.Same_voice(*q.savedVoice, primary) {
		return quickSavedVoice
	}
	return ""
}
