#!/usr/bin/env python3
# -*- coding: utf-8 -*-

# Fenrir TTY screen reader
# By Chrys, Storm Dragon, and contributors.

from fenrirscreenreader.core.i18n import _


class command:
    def __init__(self):
        pass

    def initialize(self, environment):
        self.env = environment

    def shutdown(self):
        pass

    def get_description(self):
        return _("copies current speech history item to the clipboard")

    def run(self):
        self.env["runtime"]["SpeechHistoryManager"].copy_current_to_clipboard()

    def set_callback(self, callback):
        pass
