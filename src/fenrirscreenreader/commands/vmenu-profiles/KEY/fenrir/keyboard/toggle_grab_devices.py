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
        return _("Toggle exclusive keyboard access")

    def run(self):
        settings_manager = self.env["runtime"]["SettingsManager"]
        try:
            new_state = not settings_manager.get_grab_devices_for_restart()
            settings_manager.stage_grab_devices(new_state)
        except Exception:
            new_state = None

        if new_state is not None:
            self.present_text(
                _(
                    "Exclusive keyboard access will be enabled after saving and restarting Fenrir"
                )
                if new_state
                else _(
                    "Exclusive keyboard access will be disabled after saving and restarting Fenrir"
                )
            )
            self.present_text(
                _("Save settings, then restart Fenrir for this change to take effect")
            )
            self.play_sound("Accept")
        else:
            self.present_text(_("Failed to change keyboard grab setting"))
            self.play_sound("Error")
