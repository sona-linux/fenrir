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
        return _("Set punctuation to All (every punctuation mark)")

    def run(self):
        current_level = self.get_setting("general", "punctuation_level", "some")

        if current_level.lower() == "all":
            self.present_text(_("Punctuation level already set to All"))
            return

        success = self.set_setting("general", "punctuation_level", "all")

        if success:
            self.present_text(
                _(
                    "Punctuation level set to All - every punctuation mark will be spoken"
                )
            )
            self.play_sound("Accept")
        else:
            self.present_text(_("Failed to change punctuation level"))
            self.play_sound("Error")
