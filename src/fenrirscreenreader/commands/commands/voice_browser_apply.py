#!/usr/bin/env python3

from fenrirscreenreader.core.i18n import _


class command():
    def __init__(self):
        pass

    def initialize(self, environment):
        self.env = environment

    def shutdown(self):
        pass

    def getDescription(self):
        return "Voice browser: apply current voice"

    def run(self):
        if 'voiceBrowserInstance' in self.env['runtime']:
            self.env['runtime']['voiceBrowserInstance'].applyVoice()

    def setCallback(self, callback):
        pass
