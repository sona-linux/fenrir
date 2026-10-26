#!/usr/bin/env python3

import importlib.util
import os

from fenrirscreenreader.core.i18n import _

# Load base configuration class
_base_path = os.path.join(os.path.dirname(__file__), "..", "config_base.py")
_spec = importlib.util.spec_from_file_location("config_base", _base_path)
_module = importlib.util.module_from_spec(_spec)
_spec.loader.exec_module(_module)
config_command = _module.config_command


class command(config_command):
    def __init__(self):
        super().__init__()

    def get_description(self):
        return _("Set character echo to Always (echo all typed characters)")

    def run(self):
        current_mode = self.get_setting("keyboard", "char_echo_mode", "1")

        if current_mode == "1":
            self.present_text(_("Character echo already set to Always"))
            return

        success = self.set_setting("keyboard", "char_echo_mode", "1")

        if success:
            self.present_text(
                _("Character echo set to Always - all typed characters will be spoken")
            )
            self.play_sound("Accept")
        else:
            self.present_text(_("Failed to change character echo mode"))
            self.play_sound("Error")
