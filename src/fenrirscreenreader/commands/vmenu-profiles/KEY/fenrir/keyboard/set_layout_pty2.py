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
        return "Set keyboard layout to PTY2 (alternative terminal layout)"

    def run(self):
        current_layout = self.get_setting("keyboard", "keyboardLayout", "desktop")
        
        if current_layout.lower() == "pty2":
            self.present_text("Keyboard layout already set to PTY2")
            return
        
        success = self.set_setting("keyboard", "keyboardLayout", "pty2")
        
        if success:
            self.present_text("Keyboard layout set to PTY2 alternative terminal layout")
            self.present_text("Please restart Fenrir for this change to take effect")
            self.play_sound("Accept")
        else:
            self.present_text("Failed to change keyboard layout")
            self.play_sound("Error")