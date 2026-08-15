#!/usr/bin/env python3
# -*- coding: utf-8 -*-

# Fenrir TTY screen reader
# By Chrys, Storm Dragon, and contributors.

import subprocess
import time

from fenrirscreenreader.core import debug
from fenrirscreenreader.utils.speechd_utils import (
    get_synthesis_voice_name,
    parse_synthesis_voice_line,
)


MODULE_QUERY_TIMEOUT = 5
VOICE_QUERY_TIMEOUT = 8
VOICE_TEST_TIMEOUT = 8


def query_speechd_modules(timeout=MODULE_QUERY_TIMEOUT):
    """Return available Speech Dispatcher output modules."""
    result = subprocess.run(
        ["spd-say", "-O"],
        capture_output=True,
        text=True,
        timeout=timeout,
        check=False,
    )
    if result.returncode != 0:
        raise RuntimeError(result.stderr.strip() or "module discovery failed")
    return [
        line.strip()
        for line in result.stdout.splitlines()[1:]
        if line.strip() and line.strip().lower() != "dummy"
    ]


def query_speechd_voices(module, timeout=VOICE_QUERY_TIMEOUT):
    """Return the synthesis voices exposed by one output module."""
    result = subprocess.run(
        ["spd-say", "-o", module, "-L"],
        capture_output=True,
        text=True,
        timeout=timeout,
        check=False,
    )
    if result.returncode != 0:
        raise RuntimeError(
            result.stderr.strip() or f"voice discovery failed for {module}"
        )

    voices = []
    for line in result.stdout.splitlines()[1:]:
        if not line.strip():
            continue
        voice = get_synthesis_voice_name(module, line)
        if module.lower() == "voxin":
            voice_data = parse_synthesis_voice_line(line)
            if voice_data is not None:
                voice_name, language, _variant = voice_data
                voice = f"{voice_name}|{language}" if language else None
        if voice:
            voices.append(voice)
    return voices


def test_speechd_voice(module, voice, message, timeout=VOICE_TEST_TIMEOUT):
    """Play one bounded voice test and return when Speech Dispatcher finishes."""
    result = subprocess.run(
        ["spd-say", "-C", "-w", "-o", module, "-y", voice, message],
        capture_output=True,
        text=True,
        timeout=timeout,
        check=False,
    )
    if result.returncode != 0:
        raise RuntimeError(result.stderr.strip() or "voice test failed")
    return True


class SpeechDiscoveryManager:
    """Cache and coordinate asynchronous Speech Dispatcher discovery."""

    def __init__(self):
        self.env = None
        self.cache_timeout = 300
        self._modules = None
        self._modules_timestamp = 0
        self._voices = {}
        self._voice_timestamps = {}
        self._module_callbacks = []
        self._voice_callbacks = {}
        self._task_ids = set()
        self._module_task_id = None
        self._voice_task_ids = {}

    def initialize(self, environment):
        self.env = environment

    def shutdown(self):
        task_manager = self.env["runtime"].get("BackgroundTaskManager")
        if task_manager:
            for task_id in self._task_ids:
                task_manager.cancel_task(task_id)
        self._task_ids.clear()
        self._module_callbacks = []
        self._voice_callbacks = {}

    def get_cached_modules(self):
        if not self._cache_is_current(self._modules_timestamp):
            return None
        return list(self._modules) if self._modules is not None else None

    def get_cached_voices(self, module):
        if not self._cache_is_current(self._voice_timestamps.get(module, 0)):
            return None
        voices = self._voices.get(module)
        return list(voices) if voices is not None else None

    def request_modules(self, callback, refresh=False):
        modules = None if refresh else self.get_cached_modules()
        if modules is not None:
            callback(modules, "")
            return None

        self._module_callbacks.append(callback)
        if self._module_task_id is not None:
            return self._module_task_id

        task_id = self._submit_task(query_speechd_modules, self._finish_modules)
        if task_id is None:
            self._finish_modules(self._submission_failure())
            return None
        self._module_task_id = task_id
        return task_id

    def request_voices(self, module, callback, refresh=False):
        voices = None if refresh else self.get_cached_voices(module)
        if voices is not None:
            callback(module, voices, "")
            return None

        callbacks = self._voice_callbacks.setdefault(module, [])
        callbacks.append(callback)
        if module in self._voice_task_ids:
            return self._voice_task_ids[module]

        task_id = self._submit_task(
            query_speechd_voices,
            lambda result: self._finish_voices(module, result),
            module,
        )
        if task_id is None:
            self._finish_voices(module, self._submission_failure())
            return None
        self._voice_task_ids[module] = task_id
        return task_id

    def request_voice_test(self, module, voice, message, callback):
        task_id = self._submit_task(
            test_speechd_voice,
            lambda result: callback(
                bool(result.get("succeeded")), result.get("error", "")
            ),
            module,
            voice,
            message,
        )
        if task_id is None:
            callback(False, "background task manager is unavailable")
        return task_id

    def invalidate_cache(self):
        self._modules = None
        self._modules_timestamp = 0
        self._voices = {}
        self._voice_timestamps = {}

    def _cache_is_current(self, timestamp):
        return timestamp > 0 and time.time() - timestamp < self.cache_timeout

    def _submit_task(self, function, callback, *args):
        task_manager = self.env["runtime"]["BackgroundTaskManager"]

        def finish(result):
            self._task_ids.discard(result.get("task_id"))
            callback(result)

        task_id = task_manager.submit_task(function, finish, *args)
        if task_id is None:
            self.env["runtime"]["DebugManager"].write_debug_out(
                "SpeechDiscoveryManager could not submit background task",
                debug.DebugLevel.ERROR,
            )
            return None
        self._task_ids.add(task_id)
        return task_id

    @staticmethod
    def _submission_failure():
        return {
            "task_id": None,
            "succeeded": False,
            "value": None,
            "error": "background task manager is unavailable",
        }

    def _finish_modules(self, result):
        self._module_task_id = None
        callbacks = self._module_callbacks
        self._module_callbacks = []
        error = result.get("error", "")
        modules = []
        if result.get("succeeded"):
            modules = list(result.get("value") or [])
            self._modules = modules
            self._modules_timestamp = time.time()
        self._run_callbacks(callbacks, list(modules), error)

    def _finish_voices(self, module, result):
        self._voice_task_ids.pop(module, None)
        callbacks = self._voice_callbacks.pop(module, [])
        error = result.get("error", "")
        voices = []
        if result.get("succeeded"):
            voices = list(result.get("value") or [])
            self._voices[module] = voices
            self._voice_timestamps[module] = time.time()
        self._run_callbacks(callbacks, module, list(voices), error)

    def _run_callbacks(self, callbacks, *args):
        for callback in callbacks:
            try:
                callback(*args)
            except Exception as error:
                self.env["runtime"]["DebugManager"].write_debug_out(
                    "SpeechDiscoveryManager callback failed: " + str(error),
                    debug.DebugLevel.ERROR,
                )
