#!/usr/bin/env python3
# -*- coding: utf-8 -*-

# Fenrir TTY screen reader
# By Chrys, Storm Dragon, and contributors.

import _thread

from fenrirscreenreader.core.i18n import _
from fenrirscreenreader.utils import x_clipboard


class command:
    def __init__(self):
        pass

    def initialize(self, environment, script_path=""):
        self.env = environment
        self.script_path = script_path

    def shutdown(self):
        pass

    def get_description(self):
        return _("Export current fenrir clipboard to X or GUI clipboard")

    def run(self):
        _thread.start_new_thread(self._thread_run, ())

    def _thread_run(self):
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

            try:
                success = x_clipboard.write_text(
                    clipboard, scan_displays=True
                )
            except Exception:
                success = False

            # Notify the user of the result
            if success:
                sync_manager = self.env["runtime"].get(
                    "ClipboardSyncManager"
                )
                if sync_manager:
                    sync_manager.mark_written_to_x(clipboard)
                self.env["runtime"]["OutputManager"].present_text(
                    _("exported to the X session."), interrupt=True
                )
            else:
                self.env["runtime"]["OutputManager"].present_text(
                    _(
                        "failed to export to X clipboard. No available display "
                        "found."
                    ),
                    interrupt=True,
                )

        except Exception as e:
            self.env["runtime"]["OutputManager"].present_text(
                str(e), sound_icon="", interrupt=False
            )

    def set_callback(self, callback):
        pass
