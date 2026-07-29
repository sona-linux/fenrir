#!/usr/bin/env python3
# -*- coding: utf-8 -*-

# Fenrir TTY screen reader
# By Chrys, Storm Dragon, and contributors.

from fenrirscreenreader.speechDriver.hardwareSerialDriver import (
    hardware_serial_driver,
)


class driver(hardware_serial_driver):
    cancel_command = b"\x03"
    use_xon_xoff = True

    def _speak_bytes(self, text):
        text = self._neutralize_inline_commands(self._clean_text(text))
        return text.encode("ascii", errors="replace") + b"\x0b"

    def _neutralize_inline_commands(self, text):
        return text.replace("[:", "[ :")

    def _rate_command(self, rate):
        value = self._scale_around_default(rate, 75, 180, 650)
        return self._setting_command("ra", value)

    def _pitch_command(self, pitch):
        value = self._scale_around_default(pitch, 50, 122, 350)
        return self._setting_command("dv ap", value)

    def _volume_command(self, volume):
        return self._setting_command("dv g5", self._scale(volume, 60, 86))

    def _scale_around_default(self, value, minimum, default, maximum):
        value = max(0.0, min(1.0, value))
        if value <= 0.5:
            return self._scale(value * 2, minimum, default)
        return self._scale((value - 0.5) * 2, default, maximum)

    def _setting_command(self, command, value):
        return f"[:{command} {value}]".encode("ascii")
