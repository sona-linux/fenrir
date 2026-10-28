// Copyright (c) 2026 Storm Dragon
// SPDX-License-Identifier: GPL-3.0-or-later

// Package version supplies the version and release channel for CLI and speech.
package version

// Keep editable release metadata here, following Cthulhu's version package.
const Version = "2026.10.27"
const Channel = "testing"

// Build defaults to Version; release builders can override it using -ldflags -X.
var Build = Version

func Label() string {
	return Build + "-" + Channel
}
