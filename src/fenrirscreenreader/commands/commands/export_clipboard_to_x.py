#!/usr/bin/env python3
# -*- coding: utf-8 -*-

# Fenrir TTY screen reader
# By Chrys, Storm Dragon, and contributors.

from fenrirscreenreader.core import debug
from fenrirscreenreader.core.i18n import _
from fenrirscreenreader.utils import x_clipboard


def write_clipboard(clipboard, display):
    """Write the graphical clipboard without accessing Fenrir state."""
    return x_clipboard.write_text(clipboard, display, scan_displays=True)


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
        return _("Export current fenrir clipboard to X or GUI clipboard")

    def run(self):
        try:
            # Check if clipboard is empty
            if self.env["runtime"]["MemoryManager"].is_index_list_empty(
                "clipboardHistory"
            ):
                self.env["runtime"]["OutputManager"].present_text(
                    _("clipboard empty"), interrupt=True
                )
                return

            # Get current clipboard content
            clipboard = self.env["runtime"][
                "MemoryManager"
            ].get_index_list_element("clipboardHistory")
            display = self.env["runtime"]["SettingsManager"].get_setting(
                "clipboard", "sync_display"
            )

            task_id = self.env["runtime"][
                "BackgroundTaskManager"
            ].submit_task(
                write_clipboard,
                lambda result: self._handle_result(clipboard, result),
                clipboard,
                display,
            )
            if task_id is not None:
                self._task_ids.add(task_id)

        except Exception as e:
            self.env["runtime"]["OutputManager"].present_text(
                str(e), sound_icon="", interrupt=False
            )

    def _handle_result(self, clipboard, result):
        self._task_ids.discard(result.get("task_id"))
        if result.get("succeeded") and result.get("value"):
            sync_manager = self.env["runtime"].get("ClipboardSyncManager")
            if sync_manager:
                sync_manager.mark_written_to_x(clipboard)
            self.env["runtime"]["OutputManager"].present_text(
                _("exported to the X session."), interrupt=True
            )
            return

        if not result.get("succeeded") and result.get("error"):
            self.env["runtime"]["DebugManager"].write_debug_out(
                "Clipboard export failed: " + result["error"],
                debug.DebugLevel.ERROR,
            )
        self.env["runtime"]["OutputManager"].present_text(
            _(
                "failed to export to X clipboard. No available display found."
            ),
            interrupt=True,
        )

    def set_callback(self, callback):
        pass
