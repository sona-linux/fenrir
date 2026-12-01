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

// Package i18n is Fenrir's setup of the shared gettext loader: the "fenrir"
// domain, installed catalogs under /usr/share/locale and the catalogs bundled
// from locale/. Screen contents and internal command/cue IDs must never pass
// through this package.
package i18n

import (
	"embed"
	"io/fs"

	common "git.stormux.org/storm/screenreader-common/i18n"
)

const Domain = "fenrir"
const LocaleDir = common.LocaleDir

//go:embed locale/*/LC_MESSAGES/fenrir.po
var bundled embed.FS

type Catalog = common.Catalog

var active common.Active

// Language follows Python gettext's environment precedence.
func Language() string { return common.Language() }

// New loads Fenrir's installed catalogs under root, then its bundled ones.
func New(root, languages string) *Catalog {
	return common.New(Domain, root, languages, fs.FS(bundled), "locale")
}

// Use installs an immutable catalog and returns the previous one. Configure
// once at startup; no catalog loading belongs on the input/event path.
func Use(catalog *Catalog) *Catalog { return active.Use(catalog) }

func T(message string) string { return active.T(message) }

func N(singular, plural string, count int) string { return active.N(singular, plural, count) }

// Format substitutes Python-style positional fields after lookup. Keeping
// {0}/{1} intact lets the Go reader reuse existing catalog message IDs.
func Format(message string, fields ...string) string { return active.Format(message, fields...) }
