// Copyright (c) 2026 Storm Dragon
// SPDX-License-Identifier: GPL-3.0-or-later

package speech

import (
	"context"
	"fmt"
	"time"

	sd "git.stormux.org/storm/screenreader-common/speechdispatcher"
)

type Voice = sd.Voice

// Catalog is the shared discovery result: modules, voices keyed "" for the
// server default, and per-module errors.
type Catalog = sd.Discovery

func ValidateSelection(module, language, voice string) error {
	return sd.ValidSelection(module, language, voice)
}

// Discover never speaks or changes the active client. Each query has a short
// deadline and the entire catalog has a four-second budget. Partial failures
// retain successful modules and mark unavailable voice lists explicitly.
func Discover(options Options) (Catalog, error) {
	result := Catalog{Voices: map[string][]Voice{}, Errors: map[string]error{}}
	w, err := connectOptions(options)
	if err != nil {
		return result, err
	}
	defer w.Close()
	ctx, cancel := context.WithTimeout(optionContext(options), 4*time.Second)
	defer cancel()
	return sd.DiscoverQuery(ctx, w)
}

var NormalizeLanguage = sd.NormalizeLanguage
var LanguageVoices = sd.LanguageVoices

// Prepare checks membership because SSIP SET may accept unknown synthesis
// names without verifying them. The resulting client has not spoken anything.
func Prepare(driver string, options Options) (Transport, error) {
	return PrepareContext(context.Background(), driver, options)
}

// PrepareContext bounds discovery and connection setup together.
func PrepareContext(ctx context.Context, driver string, options Options) (Transport, error) {
	options.context = ctx
	if err := ValidateSelection(options.Module, options.Language, options.Voice); err != nil {
		return nil, err
	}
	d, err := FindDriver(driver)
	if err != nil {
		return nil, err
	}
	if d.Voices == nil {
		if options.Module == "" && options.Language == "" && options.Voice == "" {
			return OpenDriverContext(ctx, driver, options)
		}
		return nil, fmt.Errorf("speech driver does not support voice discovery")
	}
	if err = d.Availability(); err != nil {
		return nil, err
	}
	options.autospawn = driver == "speech-dispatcher"
	if options.Module != "" {
		modules, err := d.Modules(options)
		if err != nil {
			return nil, err
		}
		found := false
		for _, module := range modules {
			found = found || module == options.Module
		}
		if !found {
			return nil, fmt.Errorf("speech module %q is unavailable", options.Module)
		}
	}
	voices, err := d.Voices(options)
	if err != nil {
		return nil, err
	}
	languageFound, voiceFound := options.Language == "", options.Voice == ""
	for _, voice := range voices {
		languageMatches := options.Language == "" || NormalizeLanguage(voice.Language) == NormalizeLanguage(options.Language)
		languageFound = languageFound || languageMatches
		voiceFound = voiceFound || voice.Name == options.Voice && languageMatches
	}
	if !languageFound || !voiceFound {
		return nil, fmt.Errorf("speech language or voice is unavailable for module %q", options.Module)
	}
	return OpenDriverContext(ctx, driver, options)
}

// A live change queries only its target, so a slow unrelated module cannot
// consume its discovery budget or prevent selecting a working synthesizer.
func discoverVoices(options Options) ([]Voice, error) {
	if err := ValidateSelection(options.Module, options.Language, options.Voice); err != nil {
		return nil, err
	}
	w, err := connectOptions(options)
	if err != nil {
		return nil, err
	}
	defer w.Close()
	if options.Module != "" {
		if _, err = w.Command(optionContext(options), "SET SELF OUTPUT_MODULE "+options.Module); err != nil {
			return nil, err
		}
	}
	rows, err := w.Command(optionContext(options), "LIST SYNTHESIS_VOICES")
	if err != nil {
		return nil, err
	}
	return sd.ParseVoices(rows)
}
