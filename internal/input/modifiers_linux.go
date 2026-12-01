// Copyright (c) 2026 Storm Dragon
// SPDX-License-Identifier: GPL-3.0-or-later

//go:build linux && cgo

package input

import (
	"fmt"
	"strings"
)

// ModifierCodes expands generic modifiers to their physical left/right keys.
func ModifierCodes(names []string) (map[uint16]bool, error) {
	keys := make(map[uint16]bool)
	for _, name := range names {
		code, ok := KeyCode(name)
		if !ok {
			return nil, fmt.Errorf("invalid modifier key %q", name)
		}
		keys[code] = true
		switch strings.ToUpper(name) {
		case "KEY_META":
			keys[KeyRightMeta] = true
		case "KEY_CTRL":
			keys[KeyRightCtrl] = true
		case "KEY_SHIFT":
			keys[KeyRightShift] = true
		case "KEY_ALT":
			keys[KeyRightAlt] = true
		}
	}
	return keys, nil
}

// FenrirCodes validates the supported configurable reader modifiers.
func FenrirCodes(names []string) (map[uint16]bool, error) {
	if len(names) == 0 {
		return nil, fmt.Errorf("select at least one Fenrir key")
	}
	keys, err := ModifierCodes(names)
	if err != nil {
		return nil, err
	}
	for code := range keys {
		switch code {
		case KeyInsert, KeyKP0, KeyCapsLock, KeyMeta, KeyRightMeta:
		default:
			return nil, fmt.Errorf("unsupported Fenrir key %q", KeyName(code))
		}
	}
	return keys, nil
}

func ValidateModifierKeys(fenrirKeys, scriptKeys []string) error {
	reader, err := FenrirCodes(fenrirKeys)
	if err != nil {
		return err
	}
	scripts, err := ModifierCodes(scriptKeys)
	if err != nil {
		return err
	}
	for code := range scripts {
		if reader[code] {
			return fmt.Errorf("%s cannot be both a Fenrir key and a script key", KeyName(code))
		}
	}
	return nil
}

func (r *Router) SetFenrirKeys(names []string) error {
	keys, err := FenrirCodes(names)
	if err != nil {
		return err
	}
	for key := range keys {
		if r.scriptKeys[key] {
			return fmt.Errorf("%s cannot be both a Fenrir key and a script key", KeyName(key))
		}
	}
	r.Reset()
	r.readerKeys = keys
	return nil
}

// FenrirKeys returns the effective selection for the settings form.
func (r *Router) FenrirKeys() []string {
	var keys []string
	for _, code := range []uint16{KeyKP0, KeyInsert, KeyCapsLock, KeyMeta, KeyRightMeta} {
		if !r.readerModifier(code, false) {
			continue
		}
		if code == KeyMeta && r.readerModifier(KeyRightMeta, false) {
			keys = append(keys, "KEY_META")
			continue
		}
		if code == KeyRightMeta && r.readerModifier(KeyMeta, false) {
			continue
		}
		keys = append(keys, KeyName(code))
	}
	return keys
}

func (r *Router) scriptModifier(key uint16, numLock bool) bool {
	return r.scriptKeys[key] && (key != KeyKP0 || !numLock)
}

// AvailableFenrirKeys keeps explicitly configured script keys out of reader
// defaults. Explicit reader selections are validated instead of being changed.
func AvailableFenrirKeys(readerNames, scriptNames []string) ([]string, error) {
	reader, err := FenrirCodes(readerNames)
	if err != nil {
		return nil, err
	}
	scripts, err := ModifierCodes(scriptNames)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, key := range []uint16{KeyKP0, KeyInsert, KeyCapsLock, KeyMeta, KeyRightMeta} {
		if reader[key] && !scripts[key] {
			names = append(names, KeyName(key))
		}
	}
	if len(names) == 0 {
		return nil, fmt.Errorf("select at least one Fenrir key that is not a script key")
	}
	return names, nil
}

func (r *Router) ConfigureModifiers(fenrirKeys, scriptKeys []string) error {
	if fenrirKeys == nil {
		var err error
		fenrirKeys, err = AvailableFenrirKeys(r.FenrirKeys(), scriptKeys)
		if err != nil {
			return err
		}
	}
	if err := ValidateModifierKeys(fenrirKeys, scriptKeys); err != nil {
		return err
	}
	candidate := *r
	candidate.scriptKeys = nil
	if err := candidate.SetFenrirKeys(fenrirKeys); err != nil {
		return err
	}
	if err := candidate.ConfigureScripts(scriptKeys, nil); err != nil {
		return err
	}
	candidate.scriptBindings = r.scriptBindings
	*r = candidate
	return nil
}
