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
        return self._clean_text(text).encode("ascii", errors="replace") + b"\x0b"

    def _rate_command(self, rate):
        return self._setting_command("ra", self._scale(rate, 75, 650))

    def _pitch_command(self, pitch):
        return self._setting_command("dv ap", self._scale(pitch, 50, 350))

    def _volume_command(self, volume):
        return self._setting_command("dv g5", self._scale(volume, 60, 86))

    def _setting_command(self, command, value):
        return f"[:{command} {value}]".encode("ascii")
