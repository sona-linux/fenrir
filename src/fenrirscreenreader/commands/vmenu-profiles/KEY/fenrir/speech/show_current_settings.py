#!/usr/bin/env python3

from fenrirscreenreader.core.i18n import _


class command:
    def __init__(self):
        pass

    def initialize(self, environment):
        self.env = environment

    def shutdown(self):
        pass

    def get_description(self):
        return _("Show current speech settings")

    def run(self):
        # Get current speech settings
        driver = self.env["runtime"]["SettingsManager"].get_setting(
            "speech", "driver"
        )
        module = self.env["runtime"]["SettingsManager"].get_setting(
            "speech", "module"
        )
        voice = self.env["runtime"]["SettingsManager"].get_setting(
            "speech", "voice"
        )
        rate = self.env["runtime"]["SettingsManager"].get_setting(
            "speech", "rate"
        )
        pitch = self.env["runtime"]["SettingsManager"].get_setting(
            "speech", "pitch"
        )
        volume = self.env["runtime"]["SettingsManager"].get_setting(
            "speech", "volume"
        )
        enabled = self.env["runtime"]["SettingsManager"].get_setting(
            "speech", "enabled"
        )

        self.env["runtime"]["OutputManager"].present_text(
            _("Current speech settings:"), interrupt=True
        )

        # Present all settings
        self.env["runtime"]["OutputManager"].present_text(
            _("Speech enabled: {0}").format(enabled), interrupt=True
        )
        self.env["runtime"]["OutputManager"].present_text(
            _("Driver: {0}").format(driver), interrupt=True
        )

        if module:
            self.env["runtime"]["OutputManager"].present_text(
                _("Module: {0}").format(module), interrupt=True
            )

        if voice:
            self.env["runtime"]["OutputManager"].present_text(
                _("Voice: {0}").format(voice), interrupt=True
            )

        try:
            rate_percent = int(float(rate) * 100)
            self.env["runtime"]["OutputManager"].present_text(
                _("Rate: {0} percent").format(rate_percent), interrupt=True
            )
        except Exception as e:
            self.env["runtime"]["OutputManager"].present_text(
                _("Rate: {0}").format(rate), interrupt=True
            )

        try:
            pitch_percent = int(float(pitch) * 100)
            self.env["runtime"]["OutputManager"].present_text(
                _("Pitch: {0} percent").format(pitch_percent), interrupt=True
            )
        except Exception as e:
            self.env["runtime"]["OutputManager"].present_text(
                _("Pitch: {0}").format(pitch), interrupt=True
            )

        try:
            volume_percent = int(float(volume) * 100)
            self.env["runtime"]["OutputManager"].present_text(
                _("Volume: {0} percent").format(volume_percent), interrupt=True
            )
        except Exception as e:
            self.env["runtime"]["OutputManager"].present_text(
                _("Volume: {0}").format(volume), interrupt=True
            )

        self.env["runtime"]["OutputManager"].play_sound("Accept")

    def set_callback(self, callback):
        pass
