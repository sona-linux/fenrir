// Copyright (c) 2026 Storm Dragon
// SPDX-License-Identifier: GPL-3.0-or-later

package speech

import (
	"fmt"
	"strings"
	"testing"

	sd "git.stormux.org/storm/screenreader-common/speechdispatcher"
)

func TestLargeVoiceCatalogAndSilentPreparation(t *testing.T) {
	server := newFakeServer(t, false)
	server.mu.Lock()
	for index := range 14805 {
		server.voices = append(server.voices, fmt.Sprintf("Voice %d\ten-US\tnone", index))
	}
	server.mu.Unlock()
	catalog, err := Discover(Options{Socket: server.path})
	if err != nil || len(catalog.Voices["fixture"]) != 14805 || len(catalog.Errors) != 0 {
		t.Fatal(len(catalog.Voices["fixture"]), err, catalog.Errors)
	}
	for _, options := range []Options{
		{Socket: server.path, Module: "absent"},
		{Socket: server.path, Module: "fixture", Language: "de"},
		{Socket: server.path, Module: "fixture", Voice: "missing"},
		{Socket: server.path, Voice: "bad\r\nCANCEL ALL"},
	} {
		if client, err := Prepare("speech-dispatcher", options); err == nil {
			client.Close()
			t.Fatal("accepted unavailable selection", options)
		}
	}
	candidate, err := Prepare("speech-dispatcher", Options{Socket: server.path, Module: "fixture", Language: "en-US", Voice: "Voice 12000"})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case event := <-server.events:
		t.Fatal("preparation spoke or canceled active speech", event)
	default:
	}
	server.mu.Lock()
	commands := strings.Join(server.settings, "|")
	server.mu.Unlock()
	if !strings.Contains(commands, "SET SELF LANGUAGE en-US|SET SELF OUTPUT_MODULE fixture|SET SELF SYNTHESIS_VOICE Voice 12000") {
		t.Fatal("explicit module must follow language, then voice")
	}
	candidate.Close()
}

func TestBoundedRepliesAndInjection(t *testing.T) {
	for _, row := range []string{"Missing tabs", "name\ten\tvariant\textra", "name\ten\rCANCEL ALL", "bad\x00name\ten"} {
		if _, err := sd.ParseVoices([]string{row}); err == nil {
			t.Fatal("accepted malformed catalog row", row)
		}
	}
}

func TestCandidateRejectionLeavesOriginalClientUsable(t *testing.T) {
	server := newFakeServer(t, false)
	original, err := Open(Options{Socket: server.path})
	if err != nil {
		t.Fatal(err)
	}
	defer original.Close()
	server.mu.Lock()
	server.reject = "SET SELF SYNTHESIS_VOICE"
	server.mu.Unlock()
	if candidate, err := Prepare("speech-dispatcher", Options{Socket: server.path, Module: "fixture", Voice: "Base Voice"}); err == nil {
		candidate.Close()
		t.Fatal("accepted rejected voice")
	}
	if err := original.Say("still working"); err != nil {
		t.Fatal(err)
	}
	waitEvent(t, server.events, "say:still working")
}

func TestCatalogPreservesEspeakVoiceWhitespace(t *testing.T) {
	voices, err := sd.ParseVoices([]string{"Cherokee \tchr\tnone"})
	if err != nil || len(voices) != 1 || voices[0].Name != "Cherokee " {
		t.Fatal(voices, err)
	}
	if err := ValidateSelection("espeak-ng", "chr", "Cherokee "); err != nil {
		t.Fatal(err)
	}
	if err := ValidateSelection("espeak-ng", "chr", "   "); err == nil {
		t.Fatal("accepted whitespace-only name")
	}
}
