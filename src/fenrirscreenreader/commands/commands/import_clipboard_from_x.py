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
        return _("imports the graphical clipboard to Fenrir's clipboard")

    def run(self):
        _thread.start_new_thread(self._thread_run, ())

    def _thread_run(self):
        try:
            try:
                clipboard_content = x_clipboard.read_text(
                    scan_displays=True
                )
            except Exception:
                clipboard_content = None

            # Process the clipboard content if we found any
            if clipboard_content and isinstance(clipboard_content, str):
                self.env["runtime"]["MemoryManager"].add_value_to_first_index(
                    "clipboardHistory", clipboard_content
                )
                self.env["runtime"]["OutputManager"].present_text(
                    "Import to Clipboard",
                    sound_icon="CopyToClipboard",
                    interrupt=True,
                )
                self.env["runtime"]["OutputManager"].present_text(
                    clipboard_content, sound_icon="", interrupt=False
                )
            else:
                self.env["runtime"]["OutputManager"].present_text(
                    "No text found in clipboard or no accessible display",
                    interrupt=True,
                )
        except Exception as e:
            self.env["runtime"]["OutputManager"].present_text(
                str(e), sound_icon="", interrupt=False
            )

    def set_callback(self, callback):
        pass
