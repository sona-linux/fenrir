// Copyright (c) 2026 Storm Dragon
// SPDX-License-Identifier: GPL-3.0-or-later

package config

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"syscall"

	"git.stormux.org/storm/fenrir/internal/screen"
	"github.com/pelletier/go-toml/v2"
)

// BuiltinApplications are the overrides with dedicated adapters. Their profile
// files live beside user-created profiles but cannot be created or deleted.
var BuiltinApplications = []string{"networkmanager", "ninjam", "rogue", "codex"}

// maxApplicationProfileSize bounds imported profiles, which hold only a few
// dozen scalar settings.
const maxApplicationProfileSize = 64 << 10

var applicationNamePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._+-]{0,63}$`)

// ApplicationsDir returns the profile directory beside a settings file.
func ApplicationsDir(settingsPath string) string {
	return filepath.Join(filepath.Dir(settingsPath), "applications")
}

// BuiltinApplication reports whether id names an override with an adapter.
func BuiltinApplication(id string) bool {
	return slices.Contains(BuiltinApplications, id)
}

// ValidApplicationName normalizes a user-entered profile name to its ID. The
// ID is also the profile file name and the program name in its shell alias.
func ValidApplicationName(name string) (string, error) {
	id := strings.ToLower(strings.TrimSpace(name))
	if id == "" {
		return "", errors.New("profile name is empty")
	}
	if !applicationNamePattern.MatchString(id) {
		return "", errors.New("use letters, numbers, dot, plus, underscore or hyphen, starting with a letter or number")
	}
	if id == "default" || BuiltinApplication(id) {
		return "", fmt.Errorf("%s is a built-in application", id)
	}
	return id, nil
}

// ListCustomApplications returns the user-created profile IDs in dir, sorted.
// A missing directory has no profiles.
func ListCustomApplications(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, entry := range entries {
		id, ok := strings.CutSuffix(entry.Name(), ".toml")
		if !ok || !entry.Type().IsRegular() {
			continue
		}
		if valid, err := ValidApplicationName(id); err == nil && valid == id {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return ids, nil
}

// SaveApplicationProfile writes the application settings where current
// differs from base. With merge, settings already in the profile are kept
// unless current also differs from base for that setting. Without merge, it
// creates a new profile and refuses to overwrite any existing file.
// Regions replace the saved coordinates when provided. A merged update without
// regions preserves the selected profile's existing coordinates.
func SaveApplicationProfile(path string, base, current Settings, merge bool, regions *screen.ReadingRegions) error {
	doc := &Document{Settings: base, path: path, applicationBase: &base, applicationFields: make(map[string]bool)}
	if merge {
		var err error
		if doc, err = OpenApplicationDocument(path, base); err != nil {
			return err
		}
		// Module, language and voice are one selection. Preserving individual
		// fields could attach the previous profile's voice to a new module.
		currentSpeech, baseSpeech := current.Presentation.Speech, base.Presentation.Speech
		selectionChanged := currentSpeech.Module != baseSpeech.Module || currentSpeech.Language != baseSpeech.Language || currentSpeech.Voice != baseSpeech.Voice
		for field := range doc.applicationFields {
			if selectionChanged && (field == "presentation.speech.module" || field == "presentation.speech.language" || field == "presentation.speech.voice") {
				continue
			}
			currentValue := settingValue(reflect.ValueOf(&current).Elem(), field)
			if reflect.DeepEqual(currentValue.Interface(), settingValue(reflect.ValueOf(base), field).Interface()) {
				currentValue.Set(settingValue(reflect.ValueOf(doc.Settings), field))
			}
		}
	}
	if !merge || regions != nil {
		doc.ReadingRegions = regions
	}
	if err := current.Validate(); err != nil {
		return err
	}
	if merge {
		return doc.Save(current)
	}
	data, err := doc.applicationData(current)
	if err != nil {
		return err
	}
	return saveNewData(path, data)
}

// ImportResult lists profile IDs by outcome. Invalid entries name the file and
// a parse reason, never its contents.
type ImportResult struct {
	Imported, Skipped, Invalid []string
}

// ImportApplications copies profiles from source to destination. The source
// may belong to another, untrusted account: reads are confined to source by
// os.Root, limited to small regular files, strictly validated and re-encoded
// rather than copied. Existing destination profiles are skipped.
func ImportApplications(source, destination string) (ImportResult, error) {
	var result ImportResult
	root, err := os.OpenRoot(source)
	if err != nil {
		return result, err
	}
	defer root.Close()
	directory, err := root.Open(".")
	if err != nil {
		return result, err
	}
	entries, err := directory.ReadDir(-1)
	_ = directory.Close() // Read-only handle; entries are already read.
	if err != nil {
		return result, err
	}
	slices.SortFunc(entries, func(a, b os.DirEntry) int { return strings.Compare(a.Name(), b.Name()) })
	for _, entry := range entries {
		id, ok := strings.CutSuffix(entry.Name(), ".toml")
		if !ok || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		if valid, err := ValidApplicationName(id); !BuiltinApplication(id) && (err != nil || valid != id) {
			result.Invalid = append(result.Invalid, entry.Name()+" (invalid profile name)")
			continue
		}
		data, err := readConfinedProfile(root, entry.Name())
		if err != nil {
			result.Invalid = append(result.Invalid, fmt.Sprintf("%s (%v)", entry.Name(), err))
			continue
		}
		target := filepath.Join(destination, entry.Name())
		_, err = parseApplicationDocument(target, data, Defaults())
		if err != nil {
			result.Invalid = append(result.Invalid, entry.Name()+" (not a valid application profile)")
			continue
		}
		if _, err := os.Lstat(target); err == nil {
			result.Skipped = append(result.Skipped, id)
			continue
		} else if !errors.Is(err, os.ErrNotExist) {
			return result, err
		}
		// Import preserves exactly the validated source fields. Saving an
		// effective settings snapshot would fill missing speech-selection
		// fields with defaults, breaking inheritance at the destination.
		var fields map[string]any
		if err := toml.Unmarshal(data, &fields); err != nil {
			return result, err
		}
		data, err = toml.Marshal(fields)
		if err != nil {
			return result, err
		}
		if err := saveNewData(target, data); errors.Is(err, os.ErrExist) {
			result.Skipped = append(result.Skipped, id)
			continue
		} else if err != nil {
			return result, err
		}
		result.Imported = append(result.Imported, id)
	}
	return result, nil
}

func readConfinedProfile(root *os.Root, name string) ([]byte, error) {
	info, err := root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("not a regular file")
	}
	file, err := root.OpenFile(name, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	if info, err = file.Stat(); err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("not a regular file")
	}
	data, err := io.ReadAll(io.LimitReader(file, maxApplicationProfileSize+1))
	if err == nil && len(data) > maxApplicationProfileSize {
		err = errors.New("file exceeds 64 KiB")
	}
	return data, err
}
