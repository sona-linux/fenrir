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
        return _("Adjust sound volume")

    def run(self):
        settings_manager = self.env["runtime"]["SettingsManager"]
        try:
            current_volume = settings_manager.get_setting_as_float("sound", "volume")
        except Exception:
            self.present_text(_("Failed to change sound volume"))
            self.play_sound("Error")
            return

        # Present current volume
        volume_percent = int(current_volume * 100)
        self.present_text(_("Current sound volume: {0} percent").format(volume_percent))

        # Adjust volume by 10%
        new_volume = min(1.0, round(current_volume + 0.1, 2))
        if new_volume == current_volume:
            new_volume = max(0.0, round(current_volume - 0.1, 2))
        if not self.set_setting("sound", "volume", str(new_volume)):
            self.present_text(_("Failed to change sound volume"))
            self.play_sound("Error")
            return
        if settings_manager.get_setting_as_float("sound", "volume") != new_volume:
            self.present_text(_("Failed to change sound volume"))
            self.play_sound("Error")
            return

        if new_volume != current_volume:
            new_percent = int(new_volume * 100)
            self.present_text(
                _("Sound volume set to {0} percent").format(new_percent),
                interrupt=False,
            )
            self.play_sound("Accept")
        else:
            self.present_text(_("Sound volume unchanged"), interrupt=False)
            self.play_sound("Cancel")
