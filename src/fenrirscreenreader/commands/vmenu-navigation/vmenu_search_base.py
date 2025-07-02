#!/usr/bin/env python3
# -*- coding: utf-8 -*-

# Fenrir TTY screen reader
# By Chrys, Storm Dragon, and contributers.

from fenrirscreenreader.core.i18n import _


class VMenuSearchCommand():
    """Base class for VMenu search commands"""

    def __init__(self, search_char):
        self.search_char = search_char.lower()

    def initialize(self, environment):
        self.env = environment

    def shutdown(self):
        pass

    def getDescription(self):
        return _('search for an menu entry')

    def run(self):
        text = self.env['runtime']['vmenuManager'].searchEntry(
            self.search_char)
        if text != '':
            self.env['runtime']['outputManager'].presentText(
                text, interrupt=True)
        else:
            self.env['runtime']['outputManager'].presentText(
                _('not found'), soundIcon='ErrorScreen', interrupt=True)

    def setCallback(self, callback):
        pass
