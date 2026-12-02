// Copyright (c) 2026 Storm Dragon
// SPDX-License-Identifier: GPL-3.0-or-later

//go:build linux && cgo

package terminal

import (
	"debug/elf"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"git.stormux.org/storm/fenrir/internal/input"
)

func TestVTermIsOptionalRuntimeLibrary(t *testing.T) {
	path, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	binary, err := elf.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer binary.Close()
	libraries, err := binary.ImportedLibraries()
	if err != nil {
		t.Fatal(err)
	}
	for _, library := range libraries {
		if strings.Contains(library, "libvterm") {
			t.Fatalf("console startup still requires %s", library)
		}
	}
}

func TestVTermUnavailable(t *testing.T) {
	if want := os.Getenv("FENRIR_TEST_VTERM_ERROR"); want != "" {
		// Each subprocess gets a fresh pthread_once and never touches the live
		// display, terminal, keyboards or speech service.
		if _, err := newEmulator(4, 20); err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("emulator error = %v, want %q", err, want)
		}
		if _, err := Open(nil, nil, input.Router{}); err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("X11 startup error = %v, want %q", err, want)
		}
		return
	}
	directory := t.TempDir()
	compile := func(name, source string) string {
		t.Helper()
		path := filepath.Join(directory, name)
		cmd := exec.Command("cc", "-shared", "-fPIC", "-x", "c", "-", "-o", path, "-ldl")
		cmd.Stdin = strings.NewReader(source)
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("compile %s: %v\n%s", name, err, output)
		}
		return path
	}
	preload := compile("unavailable.so", `
#define _GNU_SOURCE
#include <dlfcn.h>
#include <stdlib.h>
#include <string.h>
void *dlopen(const char *filename, int flags) {
    void *(*realOpen)(const char *, int) = dlsym(RTLD_NEXT, "dlopen");
    if (!realOpen) return NULL;
    if (filename && strcmp(filename, "libvterm.so.0") == 0) {
        const char *stubPath = getenv("FENRIR_TEST_VTERM_LIBRARY");
        return stubPath && *stubPath ? realOpen(stubPath, flags) : NULL;
    }
    return realOpen(filename, flags);
}
`)
	incomplete := compile("incomplete.so", "void unused(void) {}\n")
	for _, fixture := range []struct {
		name, library, want string
	}{
		{"missing", "", "libvterm.so.0; the library could not be loaded"},
		{"incomplete", incomplete, "libvterm.so.0; required symbols are missing"},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			cmd := exec.Command(os.Args[0], "-test.run=^TestVTermUnavailable$")
			cmd.Env = append(os.Environ(), "LD_PRELOAD="+preload,
				"FENRIR_TEST_VTERM_LIBRARY="+fixture.library, "FENRIR_TEST_VTERM_ERROR="+fixture.want)
			if output, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("unavailable libvterm: %v\n%s", err, output)
			}
		})
	}
}
