#!/usr/bin/env python3
# -*- coding: utf-8 -*-

# Fenrir TTY screen reader
# By Chrys, Storm Dragon, and contributors.

import os
import subprocess

from fenrirscreenreader.core.i18n import _


def run_script(script_path, current_user):
    """Run an external command without accessing Fenrir's shared state."""
    process = subprocess.Popen(
        [script_path, current_user],
        stdout=subprocess.PIPE,
        stderr=subprocess.PIPE,
        text=True,
    )
    stdout, stderr = process.communicate()
    return {
        "return_code": process.returncode,
        "stdout": stdout,
        "stderr": stderr,
    }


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
        return _("script: {0} fullpath: {1}").format(
            os.path.basename(self.script_path), self.script_path
        )

    def run(self):
        if not os.path.exists(self.script_path):
            self.env["runtime"]["OutputManager"].present_text(
                _("Script file not found"), sound_icon="", interrupt=False
            )
            return
        if not os.path.isfile(self.script_path):
            self.env["runtime"]["OutputManager"].present_text(
                _("Script source is not a valid file"),
                sound_icon="",
                interrupt=False,
            )
            return
        if not os.access(self.script_path, os.X_OK):
            self.env["runtime"]["OutputManager"].present_text(
                _("Script file is not executable"),
                sound_icon="",
                interrupt=False,
            )
            return

        task_id = self.env["runtime"][
            "BackgroundTaskManager"
        ].submit_external_task(
            run_script,
            self._handle_result,
            self.script_path,
            self.env["general"]["curr_user"],
        )
        if task_id is not None:
            self._task_ids.add(task_id)

    def _handle_result(self, result):
        self._task_ids.discard(result.get("task_id"))
        if not result.get("succeeded"):
            self.env["runtime"]["OutputManager"].present_text(
                result.get("error", _("Script failed")),
                sound_icon="",
                interrupt=False,
            )
            return

        output = result.get("value") or {}
        stderr = output.get("stderr", "")
        stdout = output.get("stdout", "")
        self.env["runtime"]["OutputManager"].interrupt_output()
        if stderr:
            self.env["runtime"]["OutputManager"].present_text(
                stderr, sound_icon="", interrupt=False
            )
        if stdout:
            self.env["runtime"]["OutputManager"].present_text(
                stdout, sound_icon="", interrupt=False
            )

    def set_callback(self, callback):
        pass
