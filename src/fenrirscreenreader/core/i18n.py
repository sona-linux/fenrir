#!/usr/bin/env python3
# -*- coding: utf-8 -*-

# Fenrir TTY screen reader
# By Chrys, Storm Dragon, and contributors.

import gettext

# Singular and plural messages must use the same domain and language selection.
_translation = gettext.translation("fenrir", fallback=True)
_translation.install()

# Make _ available for import to satisfy static analysis tools
_ = _translation.gettext
ngettext = _translation.ngettext
