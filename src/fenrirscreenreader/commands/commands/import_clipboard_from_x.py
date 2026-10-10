#!/usr/bin/env python3
# -*- coding: utf-8 -*-

# Fenrir TTY screen reader
# By Chrys, Storm Dragon, and contributors.

from fenrirscreenreader.core.i18n import _
from fenrirscreenreader.utils import x_clipboard


def read_clipboard(display):
    """Read the graphical clipboard without accessing Fenrir state."""
    return x_clipboard.read_text(display, scan_displays=True)


class command:
    def __init__(self):
        self._task_ids = set()

    def initialize(self, environment, script_path=""):
        self.env = environment
        self.script_path = script_path

    def shutdown(self):
        task_manager = self.env["runtime"].get("BackgroundTaskManager")
        if task_manager:
            for task_id in self._task_ids:
                task_manager.cancel_task(task_id)
        self._task_ids.clear()

    def get_description(self):
        return _("imports the graphical clipboard to Fenrir's clipboard")

    def run(self):
        display = self.env["runtime"]["SettingsManager"].get_setting(
            "clipboard", "sync_display"
        )
        task_id = self.env["runtime"]["BackgroundTaskManager"].submit_task(
            read_clipboard, self._handle_result, display
        )
        if task_id is not None:
            self._task_ids.add(task_id)

    def _handle_result(self, result):
        self._task_ids.discard(result.get("task_id"))
        clipboard_content = result.get("value")
        if not result.get("succeeded"):
            self.env["runtime"]["OutputManager"].present_text(
                result.get("error", _("Clipboard import failed")),
                sound_icon="",
                interrupt=False,
            )
            return
        if not clipboard_content or not isinstance(clipboard_content, str):
            self.env["runtime"]["OutputManager"].present_text(
                _("No text found in clipboard or no accessible display"),
                interrupt=True,
            )
            return

        self.env["runtime"]["MemoryManager"].add_value_to_first_index(
            "clipboardHistory", clipboard_content
        )
        sync_manager = self.env["runtime"].get("ClipboardSyncManager")
        if sync_manager:
            sync_manager.mark_imported_from_x(clipboard_content)
        self.env["runtime"]["OutputManager"].present_text(
            _("Import to Clipboard"),
            sound_icon="CopyToClipboard",
            interrupt=True,
        )
        self.env["runtime"]["OutputManager"].present_text(
            clipboard_content, sound_icon="", interrupt=False
        )

    def set_callback(self, callback):
        pass
