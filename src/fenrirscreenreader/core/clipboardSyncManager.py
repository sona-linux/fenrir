#!/usr/bin/env python3
# -*- coding: utf-8 -*-

# Fenrir TTY screen reader
# By Chrys, Storm Dragon, and contributors.

import os
import threading

from fenrirscreenreader.core import debug
from fenrirscreenreader.core.eventData import FenrirEventType
from fenrirscreenreader.utils import x_clipboard


def synchronize_clipboards(
    display, fenrir_text, last_observed_fenrir, last_observed_x
):
    """Perform one clipboard I/O cycle without accessing Fenrir managers."""
    result = {}
    try:
        x_text = x_clipboard.read_text(display)
        if not isinstance(x_text, str) or not x_text:
            x_text = None
    except Exception as error:
        return {"error": "ClipboardSyncManager paste failed: " + str(error)}

    if fenrir_text and x_text and fenrir_text == x_text:
        return {
            "last_observed_fenrir": fenrir_text,
            "last_observed_x": x_text,
        }

    fenrir_changed = (
        fenrir_text and fenrir_text != last_observed_fenrir
    )
    x_changed = x_text and x_text != last_observed_x

    if fenrir_changed:
        try:
            written = x_clipboard.write_text(fenrir_text, display)
        except Exception as error:
            written = False
            result["error"] = (
                "ClipboardSyncManager copy failed: " + str(error)
            )
        if written:
            result["last_observed_fenrir"] = fenrir_text
            result["last_written_to_x"] = fenrir_text
            result["last_observed_x"] = fenrir_text
        return result

    if x_changed:
        return {
            "import_text": x_text,
            "last_imported_from_x": x_text,
            "last_observed_fenrir": x_text,
            "last_observed_x": x_text,
        }

    if fenrir_text:
        result["last_observed_fenrir"] = fenrir_text
    if x_text:
        result["last_observed_x"] = x_text
    return result


class ClipboardSyncManager:
    def __init__(self):
        self.env = None
        self.enabled = False
        self.display = ""
        self.interval = 0.5
        self.running = False
        self._task_id = None
        self._transfer_revision = 0
        self._scheduler_stop = threading.Event()
        self._sync_event_pending = threading.Event()
        self._scheduler_thread = None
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
        self._transfer_revision += 1
        self.last_written_to_x = text
        self.last_observed_fenrir = text
        self.last_observed_x = text

    def mark_imported_from_x(self, text):
        if not isinstance(text, str) or not text:
            return
        self._transfer_revision += 1
        self.last_imported_from_x = text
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
        self._scheduler_stop.clear()
        self._scheduler_thread = threading.Thread(
            target=self._schedule_sync_events,
            name="fenrir-clipboard-scheduler",
            daemon=True,
        )
        self._scheduler_thread.start()

    def stop(self):
        self.running = False
        task_manager = self.env["runtime"].get("BackgroundTaskManager")
        if task_manager and self._task_id is not None:
            task_manager.cancel_task(self._task_id)
        self._task_id = None
        self._scheduler_stop.set()
        self._sync_event_pending.clear()
        if self._scheduler_thread:
            self._scheduler_thread.join(timeout=1.0)
            self._scheduler_thread = None

    def _schedule_sync_events(self):
        while self.running:
            if not self._sync_event_pending.is_set():
                self._sync_event_pending.set()
                self.env["runtime"]["EventManager"].put_to_event_queue(
                    FenrirEventType.clipboard_sync, None
                )
            if self._scheduler_stop.wait(self.interval):
                return

    def handle_sync_event(self):
        """Schedule clipboard I/O while keeping manager state on the loop."""
        if not self.running or self._task_id is not None:
            return

        fenrir_text = self._get_fenrir_clipboard_text()
        transfer_revision = self._transfer_revision
        self._task_id = self.env["runtime"][
            "BackgroundTaskManager"
        ].submit_task(
            synchronize_clipboards,
            lambda result: self._handle_poll_result(
                fenrir_text, transfer_revision, result
            ),
            self.display,
            fenrir_text,
            self.last_observed_fenrir,
            self.last_observed_x,
        )
        if self._task_id is None:
            self._sync_event_pending.clear()

    def _handle_poll_result(
        self, fenrir_snapshot, transfer_revision, task_result
    ):
        self._task_id = None
        self._sync_event_pending.clear()
        if not self.running:
            return
        if not task_result.get("succeeded"):
            self._debug(
                "ClipboardSyncManager poll failed: "
                + task_result.get("error", "unknown error")
            )
            return

        result = task_result.get("value") or {}
        if result.get("error"):
            self._debug(result["error"])
        if (
            self._get_fenrir_clipboard_text() != fenrir_snapshot
            or transfer_revision != self._transfer_revision
        ):
            return
        import_text = result.get("import_text")
        if import_text:
            self.env["runtime"]["MemoryManager"].add_value_to_first_index(
                "clipboardHistory", import_text
            )
        for attribute in (
            "last_written_to_x",
            "last_imported_from_x",
            "last_observed_fenrir",
            "last_observed_x",
        ):
            if attribute in result:
                setattr(self, attribute, result[attribute])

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
