#!/usr/bin/env python3
# -*- coding: utf-8 -*-

# Fenrir TTY screen reader
# By Chrys, Storm Dragon, and contributors.

import os
import threading
import time

from fenrirscreenreader.core import debug
from fenrirscreenreader.utils import x_clipboard


class ClipboardSyncManager:
    def __init__(self):
        self.env = None
        self.enabled = False
        self.display = ""
        self.interval = 0.5
        self.running = False
        self.thread = None
        self.last_written_to_x = None
        self.last_imported_from_x = None
        self.last_observed_fenrir = None
        self.last_observed_x = None

    def initialize(self, environment):
        self.env = environment
        self.enabled, self.display = self._resolve_startup()
        self.interval = max(
            0.1,
            self.env["runtime"]["SettingsManager"].get_setting_as_float(
                "clipboard", "sync_interval"
            ),
        )
        if self.enabled:
            self._debug(
                "Clipboard sync enabled for display "
                + self.display
                + " at interval "
                + str(self.interval)
            )
            self.start()
        else:
            self._debug("Clipboard sync disabled at startup")

    def shutdown(self):
        self.stop()

    def mark_written_to_x(self, text):
        if not isinstance(text, str) or not text:
            return
        self.last_written_to_x = text
        self.last_observed_fenrir = text
        self.last_observed_x = text

    def _resolve_startup(self):
        settings_manager = self.env["runtime"]["SettingsManager"]
        if not settings_manager.get_setting_as_bool(
            "clipboard", "sync_enabled"
        ):
            return False, ""

        configured_display = settings_manager.get_setting(
            "clipboard", "sync_display"
        )
        screen_driver = settings_manager.get_setting("screen", "driver")
        keyboard_driver = settings_manager.get_setting("keyboard", "driver")
        is_x_mode = (
            screen_driver == "ptyDriver" and keyboard_driver == "x11Driver"
        )

        if configured_display:
            return True, configured_display
        if is_x_mode:
            current_display = os.environ.get("DISPLAY", "")
            return bool(current_display), current_display
        return False, ""

    def start(self):
        if self.running:
            return
        self.running = True
        self.thread = threading.Thread(target=self._run, daemon=True)
        self.thread.start()

    def stop(self):
        self.running = False
        if self.thread:
            self.thread.join(timeout=1.0)
            self.thread = None

    def _run(self):
        while self.running:
            self.poll_once()
            time.sleep(self.interval)

    def poll_once(self):
        fenrir_text = self._get_fenrir_clipboard_text()
        x_text = self._get_x_clipboard_text()

        if fenrir_text and x_text and fenrir_text == x_text:
            self.last_observed_fenrir = fenrir_text
            self.last_observed_x = x_text
            return

        fenrir_changed = (
            fenrir_text
            and fenrir_text != self.last_observed_fenrir
        )
        x_changed = (
            x_text
            and x_text != self.last_observed_x
        )

        if fenrir_changed:
            if self._write_x_clipboard_text(fenrir_text):
                self.last_written_to_x = fenrir_text
                self.last_observed_x = fenrir_text
            self.last_observed_fenrir = fenrir_text
            return

        if x_changed:
            self.env["runtime"]["MemoryManager"].add_value_to_first_index(
                "clipboardHistory", x_text
            )
            self.last_imported_from_x = x_text
            self.last_observed_fenrir = x_text
            self.last_observed_x = x_text
            return

        if fenrir_text:
            self.last_observed_fenrir = fenrir_text
        if x_text:
            self.last_observed_x = x_text

    def _get_fenrir_clipboard_text(self):
        memory_manager = self.env["runtime"]["MemoryManager"]
        if memory_manager.is_index_list_empty("clipboardHistory"):
            return None
        text = memory_manager.get_index_list_element("clipboardHistory")
        if isinstance(text, str) and text:
            return text
        return None

    def _get_x_clipboard_text(self):
        try:
            text = x_clipboard.read_text(self.display)
            if isinstance(text, str) and text:
                return text
            return None
        except Exception as error:
            self.env["runtime"]["DebugManager"].write_debug_out(
                "ClipboardSyncManager paste failed: " + str(error),
                debug.DebugLevel.INFO,
            )
            return None

    def _write_x_clipboard_text(self, text):
        try:
            return x_clipboard.write_text(text, self.display)
        except Exception as error:
            self._debug("ClipboardSyncManager copy failed: " + str(error))
            return False

    def _debug(self, message):
        self.env["runtime"]["DebugManager"].write_debug_out(
            message,
            debug.DebugLevel.INFO,
        )
