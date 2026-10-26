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
        return _("Set screen encoding to Auto (automatic detection)")

    def run(self):
        current_encoding = self.get_setting("screen", "encoding", "auto")

        if current_encoding.lower() == "auto":
            self.present_text(_("Screen encoding already set to Auto"))
            return

        success = self.set_setting("screen", "encoding", "auto")

        if success:
            self.present_text(
                _(
                    "Screen encoding set to Auto - Fenrir will automatically detect text encoding"
                )
            )
            self.play_sound("Accept")
        else:
            self.present_text(_("Failed to change screen encoding"))
            self.play_sound("Error")
