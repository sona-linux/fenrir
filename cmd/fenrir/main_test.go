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

package main

import (
	"bytes"
	"flag"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"git.stormux.org/storm/fenrir/internal/config"
	"git.stormux.org/storm/fenrir/internal/version"
)

func TestStartupUsesAccountSaveDestination(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	flags := flag.NewFlagSet("fenrir", flag.ContinueOnError)
	_, path, err := loadSettings(flags, "", config.Defaults().Presentation.Speech.Rate, "", nil, "", "speech-dispatcher", "")
	if expected := config.Paths(home, os.Geteuid())[0]; err != nil || path != expected {
		t.Fatalf("save destination=%q, want %q: %v", path, expected, err)
	}
}

func TestCLIWithoutOpeningDevices(t *testing.T) {
	for _, testCase := range []struct {
		args   []string
		status int
		text   string
	}{
		{[]string{"--help"}, 0, "keypad 7/8/9"},
		{[]string{"--help"}, 0, "Speech Dispatcher rate (-100 to 100)"},
		{[]string{"-f", "--help"}, 0, "stay in the foreground"},
		{[]string{"-f", "--version"}, 0, "fenrir " + version.Label()},
		{[]string{"--version"}, 0, "fenrir " + version.Label()},
		{[]string{"--unknown"}, 2, "flag provided but not defined"},
		{[]string{"--speech-socket=/tmp/unused.sock"}, 2, "flag provided but not defined"},
		{[]string{"unexpected"}, 2, "unexpected positional arguments"},
		{[]string{"--speech-rate=101"}, 2, "presentation.speech.rate must be"},
		{[]string{"-f", "--keyboard-layout", "../../config/keyboard/desktop.toml", "--punctuation-profile", "../../config/punctuation/default.toml", "--check-config"}, 0, "Settings valid"},
		{[]string{"-x", "--keyboard-layout", "../../config/keyboard/desktop.toml", "--punctuation-profile", "../../config/punctuation/default.toml", "--check-config"}, 0, "Settings valid"},
		{[]string{"-x", "--input-device=/dev/input/event1"}, 2, "-x does not use"},
	} {
		var stdout, stderr bytes.Buffer
		if got := run(testCase.args, &stdout, &stderr); got != testCase.status {
			t.Fatalf("%v: exit %d, output %s%s", testCase.args, got, &stdout, &stderr)
		}
		if !strings.Contains(stdout.String()+stderr.String(), testCase.text) {
			t.Fatalf("%v: missing %q", testCase.args, testCase.text)
		}
	}
}

func TestSettingsCommandsAndExplicitCLIOverrides(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "settings.toml")
	if err := os.WriteFile(path, []byte("version=1\n[sound]\nenabled=false\n[speech]\nrate=25\nmodule='example'\n[keyboard]\ndevices=['/dev/input/event1']\n"), 0600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if status := run([]string{"--config", path, "--keyboard-layout", "../../config/keyboard/desktop.toml", "--punctuation-profile", "../../config/punctuation/default.toml", "--check-config"}, &stdout, &stderr); status != 0 {
		t.Fatal(status, stderr.String())
	}
	output := filepath.Join(root, "saved.toml")
	if status := run([]string{"--config", path, "--speech-rate=80", "--speech-module=", "--input-device=/dev/input/event2", "--write-config", output}, &stdout, &stderr); status != 0 {
		t.Fatal(status, stderr.String())
	}
	settings, _, err := config.Load(output, nil)
	if err != nil || settings.Presentation.Speech.Rate != 80 || settings.Presentation.Speech.Module != "" || settings.Presentation.Sound.Enabled || len(settings.Keyboard.Devices) != 1 || settings.Keyboard.Devices[0] != "/dev/input/event2" {
		t.Fatalf("explicit overrides: %+v %v", settings, err)
	}
	if status := run([]string{"--config", filepath.Join(root, "missing.toml"), "--punctuation-profile", "../../config/punctuation/default.toml", "--check-config"}, &stdout, &stderr); status != 2 {
		t.Fatal("ignored missing explicit config", status)
	}
}

func TestDebugFileErrorPrecedesReaderStartup(t *testing.T) {
	var stdout, stderr bytes.Buffer
	path := filepath.Join(t.TempDir(), "missing", "timing.log")
	if status := run([]string{"--keyboard-layout", "../../config/keyboard/desktop.toml", "--debug-file", path}, &stdout, &stderr); status != 1 {
		t.Fatal("wrong exit status", status)
	}
	if !strings.Contains(stderr.String(), "open debug file:") {
		t.Fatal("debug-file error was not reported before reader startup", stderr.String())
	}
}

func TestKeyboardLayoutSelectionAndValidationBeforeStartup(t *testing.T) {
	root := t.TempDir()
	settingsPath := filepath.Join(root, "settings.toml")
	layoutPath := filepath.Join(root, "custom.toml")
	data, err := os.ReadFile("../../config/keyboard/desktop.toml")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(layoutPath, data, 0600); err != nil {
		t.Fatal(err)
	}
	settings := config.Defaults()
	settings.Keyboard.Layout = layoutPath
	if err := config.Save(settingsPath, settings); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if status := run([]string{"--config", settingsPath, "--punctuation-profile", "../../config/punctuation/default.toml", "--check-config"}, &stdout, &stderr); status != 0 || !strings.Contains(stdout.String(), layoutPath) {
		t.Fatal(status, stdout.String(), stderr.String())
	}
	for _, layout := range []string{"", filepath.Join(root, "missing.toml"), filepath.Join(root, "old.conf")} {
		stderr.Reset()
		if status := run([]string{"--config", settingsPath, "--keyboard-layout", layout}, &stdout, &stderr); status != 2 {
			t.Fatal("layout error reached startup", layout, status, stderr.String())
		}
	}
	if err := os.WriteFile(layoutPath, []byte("version=1\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if status := run([]string{"--config", settingsPath, "--punctuation-profile", "../../config/punctuation/default.toml", "--check-config"}, &stdout, &stderr); status != 2 {
		t.Fatal("malformed layout accepted", status)
	}
	if status := run([]string{"--config", settingsPath, "--keyboard-layout", "../../config/keyboard/laptop.toml", "--punctuation-profile", "../../config/punctuation/default.toml", "--check-config"}, &stdout, &stderr); status != 0 {
		t.Fatal("CLI override ignored", status, stderr.String())
	}
}

func TestDriverChoiceUsesSameValidationForFileAndCLI(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "settings.toml")
	if err := config.Save(path, config.Defaults()); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	output := filepath.Join(root, "saved.toml")
	if got := run([]string{"--config", path, "--speech-driver=speech-dispatcher", "--write-config", output}, &stdout, &stderr); got != 0 {
		t.Fatal(got, stderr.String())
	}
	loaded, _, err := config.Load(output, nil)
	if err != nil || loaded.Presentation.Speech.Driver != "speech-dispatcher" {
		t.Fatal(loaded, err)
	}
	for _, driver := range []string{"invented", "", "speech-dispatcher,other"} {
		stderr.Reset()
		if got := run([]string{"--config", path, "--speech-driver=" + driver, "--punctuation-profile", "../../config/punctuation/default.toml", "--check-config"}, &stdout, &stderr); got != 2 || !strings.Contains(stderr.String(), "unknown speech driver") {
			t.Fatal(got, stderr.String())
		}
	}
}

func TestStartupWithoutHome(t *testing.T) {
	account, err := user.LookupId(strconv.Itoa(os.Geteuid()))
	if err != nil {
		t.Fatal(err)
	}
	settingsPath := filepath.Join(t.TempDir(), "settings.toml")
	if err := config.Save(settingsPath, config.Defaults()); err != nil {
		t.Fatal(err)
	}
	for _, unset := range []bool{false, true} {
		name := "empty"
		if unset {
			name = "unset"
		}
		t.Run(name, func(t *testing.T) {
			t.Setenv("HOME", "")
			if unset {
				if err := os.Unsetenv("HOME"); err != nil {
					t.Fatal(err)
				}
			}
			var stdout, stderr bytes.Buffer
			args := []string{"-f", "--config", settingsPath, "--keyboard-layout", "../../config/keyboard/desktop.toml", "--punctuation-profile", "../../config/punctuation/default.toml", "--check-config"}
			if status := run(args, &stdout, &stderr); status != 0 {
				t.Fatalf("exit %d: %s%s", status, &stdout, &stderr)
			}
			if home := os.Getenv("HOME"); home != account.HomeDir {
				t.Fatalf("HOME=%q, want effective account home %q", home, account.HomeDir)
			}
			// Later startup code and child processes must see the same home.
			if cache, err := os.UserCacheDir(); err != nil || !filepath.IsAbs(cache) {
				t.Fatalf("cache directory=%q: %v", cache, err)
			}
		})
	}
}

func TestStartupPreservesExplicitHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	output := filepath.Join(t.TempDir(), "settings.toml")
	var stdout, stderr bytes.Buffer
	if status := run([]string{"--write-config", output}, &stdout, &stderr); status != 0 {
		t.Fatalf("exit %d: %s%s", status, &stdout, &stderr)
	}
	if got := os.Getenv("HOME"); got != home {
		t.Fatalf("HOME=%q, want explicit home %q", got, home)
	}
}

func TestCheckConfigValidatesEffectiveModifierRoles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.toml")
	for _, trial := range []struct {
		reader string
		want   int
	}{
		{"", 0}, {"fenrir_keys=['KEY_INSERT']", 0}, {"fenrir_keys=['KEY_META']", 2},
	} {
		data := "version=3\n[keyboard]\n" + trial.reader + "\n[general]\nscript_keys=['KEY_RIGHTMETA']\n"
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		var stdout, stderr bytes.Buffer
		status := run([]string{"--config", path, "--keyboard-layout", "../../config/keyboard/desktop.toml", "--punctuation-profile", "../../config/punctuation/default.toml", "--check-config"}, &stdout, &stderr)
		if status != trial.want {
			t.Fatal(trial, status, stdout.String(), stderr.String())
		}
	}
}

func TestImportApplicationsRejectsUnknownUserBeforeStartup(t *testing.T) {
	settingsPath := filepath.Join(t.TempDir(), "settings.toml")
	if err := config.Save(settingsPath, config.Defaults()); err != nil {
		t.Fatal(err)
	}
	for _, flag := range []string{"-i", "--import-applications"} {
		var stdout, stderr bytes.Buffer
		if status := run([]string{"--config", settingsPath, flag, "Username-does-not-exist"}, &stdout, &stderr); status != 2 || !strings.Contains(stderr.String(), "import applications") {
			t.Fatal(flag, status, stdout.String(), stderr.String())
		}
	}
}

func TestImportApplicationsRejectsEmptyUser(t *testing.T) {
	for _, option := range []string{"-i", "--import-applications"} {
		var stdout, stderr bytes.Buffer
		// --check-config makes a regression safe: it must not fall through
		// into another mode when the import argument is empty.
		status := run([]string{"--check-config", option, ""}, &stdout, &stderr)
		if status != 2 || !strings.Contains(stderr.String(), "import applications") {
			t.Fatal(option, status, stdout.String(), stderr.String())
		}
	}
}
