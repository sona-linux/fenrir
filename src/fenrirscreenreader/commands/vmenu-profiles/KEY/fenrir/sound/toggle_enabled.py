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
        return _("Toggle sound output on or off")

    def run(self):
        new_state = self.toggle_boolean_setting("sound", "enabled")

        if new_state is not None:
            self.present_text(_("Sound enabled") if new_state else _("Sound disabled"))
            # Only play sound if we enabled sound
            if new_state:
                self.play_sound("Accept")
        else:
            self.present_text(_("Failed to change sound setting"))
