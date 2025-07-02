#!/usr/bin/env python3
# -*- coding: utf-8 -*-

# Fenrir TTY screen reader
# By Chrys, Storm Dragon, and contributers.


from fenrirscreenreader.core.i18n import _


class command():
    def __init__(self):
        pass

    def initialize(self, environment):
        self.env = environment

    def shutdown(self):
        pass

    def getDescription(self):
        return _('get previous quick menu value')

    def run(self):
        if self.env['runtime']['quickMenuManager'].prevValue():
            value = self.env['runtime']['quickMenuManager'].getCurrentValue()
            self.env['runtime']['outputManager'].presentText(
                value, interrupt=True)

    def setCallback(self, callback):
        pass
