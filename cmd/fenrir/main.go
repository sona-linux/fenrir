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
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"git.stormux.org/storm/fenrir/internal/app"
	"git.stormux.org/storm/fenrir/internal/config"
	"git.stormux.org/storm/fenrir/internal/i18n"
	"git.stormux.org/storm/fenrir/internal/input"
	"git.stormux.org/storm/fenrir/internal/punctuation"
	"git.stormux.org/storm/fenrir/internal/version"
)

func main() {
	i18n.Use(i18n.New(i18n.LocaleDir, i18n.Language()))
	if os.Getenv(daemonStatusEnv) == "3" {
		// Do not pass the private startup channel to scripts or synthesizers.
		_ = os.Unsetenv(daemonStatusEnv) // Fails only for invalid names.
		syscall.CloseOnExec(3)
		statusFile := os.NewFile(3, "daemon startup")
		os.Exit(runDaemonChild(os.Args[1:], os.Stdout, statusFile))
	}
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	return runWithReady(args, stdout, stderr, nil)
}

func runWithReady(args []string, stdout, stderr io.Writer, ready func() error) int {
	flags := flag.NewFlagSet("fenrir", flag.ContinueOnError)
	flags.SetOutput(stderr)
	showVersion := flags.Bool("version", false, "print the version and release channel")
	terminalMode := flags.Bool("x", false, "run an unprivileged shell in this X11 terminal")
	foreground := flags.Bool("f", false, "stay in the foreground (always enabled with -x)")
	configPath := flags.String("config", "", "settings.toml path (default: Fenrir user/system settings directories)")
	keyboardLayout := flags.String("keyboard-layout", "", "keyboard layout name or TOML path (overrides keyboard.layout)")
	punctuationProfile := flags.String("punctuation-profile", "", "punctuation profile name or TOML path (overrides reading.punctuation_profile)")
	checkConfig := flags.Bool("check-config", false, "validate settings and exit without opening devices")
	writeConfig := flags.String("write-config", "", "atomically write effective settings to PATH and exit")
	driver := flags.String("speech-driver", "speech-dispatcher", "speech driver ID (overrides presentation.speech.driver)")
	rate := flags.Int("speech-rate", config.Defaults().Presentation.Speech.Rate, "Speech Dispatcher rate (-100 to 100)")
	module := flags.String("speech-module", "", "Speech Dispatcher output module (empty uses server default)")
	debugFile := flags.String("debug-file", "", "append timing and reader-decision diagnostics without text or key values")
	var importUser string
	const importUsage = "import USER's application profiles into this settings directory and exit (existing profiles are skipped)"
	flags.StringVar(&importUser, "import-applications", "", importUsage)
	flags.StringVar(&importUser, "i", "", "shorthand for --import-applications")
	var devices []string
	flags.Func("input-device", "keyboard event path; repeat to select devices (default: discover keyboards)", func(value string) error {
		if value == "" {
			return fmt.Errorf("input device path cannot be empty")
		}
		devices = append(devices, value)
		return nil
	})
	flags.Usage = func() {
		fmt.Fprintln(flags.Output(), "Usage: fenrir [options]")
		fmt.Fprintln(flags.Output(), "\nFenrir is a Linux console screen reader.")
		fmt.Fprintln(flags.Output(), "TTY mode requires console, evdev and uinput access. Use -x in an X11 terminal without sudo.")
		fmt.Fprintln(flags.Output(), "NumLock off: keypad 7/8/9 lines, 4/5/6 words, 1/2/3 characters.")
		fmt.Fprintln(flags.Output(), "Insert or keypad 0 is the Fenrir key. Fenrir+F menu; Fenrir+H help; Fenrir+Q quit.")
		fmt.Fprintln(flags.Output(), "\nOptions:")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if flags.NArg() != 0 {
		fmt.Fprintln(stderr, "fenrir: unexpected positional arguments")
		return 2
	}
	if *showVersion {
		fmt.Fprintln(stdout, "fenrir", version.Label())
		return 0
	}
	importRequested := false
	flags.Visit(func(option *flag.Flag) {
		if option.Name == "i" || option.Name == "import-applications" {
			importRequested = true
		}
	})
	if importRequested && strings.TrimSpace(importUser) == "" {
		fmt.Fprintln(stderr, "fenrir: import applications: a user name is required")
		return 2
	}
	if err := initializeHome(); err != nil {
		fmt.Fprintln(stderr, "fenrir: settings:", err)
		return 2
	}
	settings, path, err := loadSettings(flags, *configPath, *rate, *module, devices, *keyboardLayout, *driver, *punctuationProfile)
	if err != nil {
		fmt.Fprintln(stderr, "fenrir: settings:", path, err)
		return 2
	}
	if importUser != "" {
		return importApplications(importUser, path, stdout, stderr)
	}
	if *writeConfig != "" {
		if err := config.Save(*writeConfig, settings); err != nil {
			fmt.Fprintln(stderr, "fenrir: save settings:", err)
			return 1
		}
		fmt.Fprintln(stdout, "Settings written to", *writeConfig)
		return 0
	}
	if !*checkConfig && *terminalMode && len(settings.Keyboard.Devices) != 0 {
		fmt.Fprintln(stderr, "fenrir: -x does not use keyboard.devices or --input-device")
		return 2
	}
	bindings, bindingPath, err := loadKeyboard(settings.Keyboard.Layout)
	if err != nil {
		fmt.Fprintln(stderr, "fenrir: keyboard layout:", bindingPath, err)
		return 2
	}
	modifierRouter, modifierErr := input.NewRouter(bindings)
	if modifierErr == nil {
		modifierErr = modifierRouter.ConfigureModifiers(settings.Keyboard.FenrirKeys, settings.General.ScriptKeys)
	}
	if modifierErr != nil {
		fmt.Fprintln(stderr, "fenrir: keyboard modifiers:", modifierErr)
		return 2
	}
	if *checkConfig {
		if _, profilePath, err := punctuation.Open(settings.Reading.PunctuationProfile); err != nil {
			fmt.Fprintln(stderr, "fenrir: punctuation profile:", profilePath, err)
			return 2
		}
		fmt.Fprintln(stdout, "Settings valid. Keyboard layout:", bindingPath)
		return 0
	}
	logOutput, logLevel := stderr, slog.LevelInfo
	if *debugFile != "" {
		file, err := os.OpenFile(*debugFile, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0600)
		if err != nil {
			fmt.Fprintln(stderr, "fenrir: open debug file:", err)
			return 1
		}
		defer file.Close()
		logOutput, logLevel = file, slog.LevelDebug
	}
	if !*foreground && !*terminalMode && ready == nil {
		return startDaemon(args, stderr)
	}
	if ready != nil && *debugFile == "" {
		logOutput = io.Discard
	}
	previousLogger := slog.Default()
	defer slog.SetDefault(previousLogger)
	slog.SetDefault(slog.New(slog.NewTextHandler(logOutput, &slog.HandlerOptions{
		Level: logLevel,
		ReplaceAttr: func(groups []string, attribute slog.Attr) slog.Attr {
			// Warnings and timing records put timestamps after the message.
			if attribute.Key == slog.TimeKey {
				return slog.Attr{}
			}
			return attribute
		},
	})))
	slog.Info("reader starting", "pid", os.Getpid(), "terminal_mode", *terminalMode, "at", time.Now())
	ctx, stop := terminationContext()
	defer stop()
	if *terminalMode {
		err = app.StartTerminal(ctx, settings, path, bindings)
	} else {
		err = app.StartWithReady(ctx, settings, path, bindings, ready)
	}
	if err != nil {
		if *debugFile != "" {
			slog.Error("reader stopped", "pid", os.Getpid(), "error", err, "at", time.Now())
		}
		fmt.Fprintln(stderr, "fenrir:", err)
		return 1
	}
	slog.Info("reader stopped", "pid", os.Getpid(), "at", time.Now())
	return 0
}

func terminationContext() (context.Context, func()) {
	ctx, cancel := context.WithCancel(context.Background())
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGQUIT, syscall.SIGTSTP)
	done := make(chan struct{})
	go func() {
		defer close(done)
		select {
		case received := <-signals:
			slog.Info("reader received signal", "signal", received.String(), "pid", os.Getpid(), "at", time.Now())
			cancel()
		case <-ctx.Done():
		}
	}()
	return ctx, func() {
		signal.Stop(signals)
		cancel()
		<-done
	}
}

func loadKeyboard(layout string) (input.Layout, string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return input.Layout{}, "", err
	}
	executable, err := os.Executable()
	if err != nil {
		return input.Layout{}, "", err
	}
	bundledDirectory := filepath.Join(filepath.Dir(executable), "config", "keyboard")
	paths, err := input.LayoutPaths(layout, home, os.Geteuid(), bundledDirectory)
	if err != nil {
		return input.Layout{}, "", err
	}
	return input.LoadBindings(paths)
}

func loadSettings(flags *flag.FlagSet, requested string, rate int, module string, devices []string, keyboardLayout string, driver string, punctuationProfile string) (config.Settings, string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return config.Settings{}, "", err
	}
	settings, path, err := config.LoadStartup(requested, config.Paths(home, os.Geteuid()))
	if err != nil {
		return config.Settings{}, path, err
	}
	flags.Visit(func(option *flag.Flag) {
		switch option.Name {
		case "punctuation-profile":
			settings.Reading.PunctuationProfile = punctuationProfile
		case "speech-driver":
			settings.Presentation.Speech.Driver = driver
		case "speech-rate":
			settings.Presentation.Speech.Rate = rate
		case "speech-module":
			settings.Presentation.Speech.Module = module
		case "keyboard-layout":
			settings.Keyboard.Layout = keyboardLayout
		case "input-device":
			settings.Keyboard.Devices = devices
		}
	})
	return settings, path, settings.Validate()
}

// Service managers need not export HOME. Resolve it once before configuration
// discovery so all resources and child processes use the effective account's
// home, while preserving explicitly supplied environments (including sudo).
func initializeHome() error {
	if os.Getenv("HOME") != "" {
		return nil
	}
	account, err := user.LookupId(strconv.Itoa(os.Geteuid()))
	if err != nil {
		return fmt.Errorf("look up effective user home: %w", err)
	}
	if !filepath.IsAbs(account.HomeDir) {
		return fmt.Errorf("effective user home is not an absolute path: %q", account.HomeDir)
	}
	return os.Setenv("HOME", account.HomeDir)
}

// importApplications copies another account's application profiles, e.g.
// from a user's fenrir -x into root console Fenrir with sudo fenrir -i USER.
func importApplications(name, settingsPath string, stdout, stderr io.Writer) int {
	account, err := user.Lookup(name)
	if err != nil {
		fmt.Fprintln(stderr, "fenrir: import applications:", err)
		return 2
	}
	uid, err := strconv.Atoi(account.Uid)
	if err != nil || !filepath.IsAbs(account.HomeDir) {
		fmt.Fprintln(stderr, "fenrir: import applications: invalid account", name)
		return 2
	}
	source := config.ApplicationsDir(config.Paths(account.HomeDir, uid)[0])
	destination := config.ApplicationsDir(settingsPath)
	if filepath.Clean(source) == filepath.Clean(destination) {
		fmt.Fprintln(stderr, "fenrir: import applications: source and destination are the same:", source)
		return 2
	}
	result, err := config.ImportApplications(source, destination)
	if errors.Is(err, os.ErrNotExist) || err == nil && len(result.Imported)+len(result.Skipped)+len(result.Invalid) == 0 {
		fmt.Fprintln(stdout, "No application profiles found in", source)
		return 0
	}
	for _, line := range []struct {
		label string
		ids   []string
	}{{"Imported:", result.Imported}, {"Skipped (already exists):", result.Skipped}, {"Invalid:", result.Invalid}} {
		if len(line.ids) != 0 {
			fmt.Fprintln(stdout, line.label, strings.Join(line.ids, ", "))
		}
	}
	if err != nil {
		fmt.Fprintln(stderr, "fenrir: import applications:", err)
		return 1
	}
	if len(result.Imported) != 0 {
		fmt.Fprintln(stdout, "Profiles saved to", destination)
	}
	return 0
}
