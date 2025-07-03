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

    def get_description(self):
        return 'No description found'

    def run(self):
        if self.env['runtime']['HelpManager'].is_tutorial_mode():
            self.env['runtime']['InputManager'].key_echo()

    def set_callback(self, callback):
        pass
