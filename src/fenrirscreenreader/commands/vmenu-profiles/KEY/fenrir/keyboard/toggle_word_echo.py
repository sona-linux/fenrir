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
        return _("Toggle word echo when pressing space")

    def run(self):
        new_state = self.toggle_boolean_setting("keyboard", "word_echo")

        if new_state is not None:
            self.present_text(
                _("Word echo enabled") if new_state else _("Word echo disabled")
            )
            if new_state:
                self.present_text(_("Words will be spoken when you press space"))
            else:
                self.present_text(_("Words will not be spoken when you press space"))
            self.play_sound("Accept")
        else:
            self.present_text(_("Failed to change word echo setting"))
            self.play_sound("Error")
