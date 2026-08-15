#!/usr/bin/env python3
# -*- coding: utf-8 -*-

# Fenrir TTY screen reader
# By Chrys, Storm Dragon, and contributors.

import itertools
import queue
import threading

from fenrirscreenreader.core import debug
from fenrirscreenreader.core.eventData import FenrirEventType


class BackgroundTaskManager:
    """Run bounded auxiliary work without exposing Fenrir state to workers."""

    def __init__(self, worker_count=4, external_worker_count=2):
        self.worker_count = worker_count
        self.external_worker_count = external_worker_count
        self.env = None
        self._accepting_tasks = False
        self._callbacks = {}
        self._callback_lock = threading.Lock()
        self._task_ids = itertools.count(1)
        self._task_queues = {
            "default": queue.Queue(),
            "external": queue.Queue(),
        }
        self._workers = []

    def initialize(self, environment):
        self.env = environment
        self._accepting_tasks = True
        self._start_workers("default", self.worker_count)
        self._start_workers("external", self.external_worker_count)

    def _start_workers(self, lane, worker_count):
        task_queue = self._task_queues[lane]
        for worker_index in range(worker_count):
            worker = threading.Thread(
                target=self._run_worker,
                args=(task_queue,),
                name=f"fenrir-{lane}-{worker_index + 1}",
                daemon=True,
            )
            self._workers.append(worker)
            worker.start()

    def shutdown(self):
        self._accepting_tasks = False
        with self._callback_lock:
            self._callbacks.clear()

        for task_queue in self._task_queues.values():
            try:
                while True:
                    task_queue.get_nowait()
                    task_queue.task_done()
            except queue.Empty:
                pass

        for _worker_index in range(self.worker_count):
            self._task_queues["default"].put(None)
        for _worker_index in range(self.external_worker_count):
            self._task_queues["external"].put(None)
        for worker in self._workers:
            worker.join(timeout=0.25)
        self._workers = []

    def submit_task(self, function, callback, *args, **kwargs):
        """Schedule a pure worker function and return its task identifier."""
        return self._submit_to_lane(
            "default", function, callback, args, kwargs
        )

    def submit_external_task(self, function, callback, *args, **kwargs):
        """Schedule potentially long-running user scripts on an isolated lane."""
        return self._submit_to_lane(
            "external", function, callback, args, kwargs
        )

    def _submit_to_lane(self, lane, function, callback, args, kwargs):
        if not self._accepting_tasks or not callable(function):
            return None
        if not callable(callback):
            return None

        task_id = next(self._task_ids)
        with self._callback_lock:
            self._callbacks[task_id] = callback
        self._task_queues[lane].put((task_id, function, args, kwargs))
        return task_id

    def cancel_task(self, task_id):
        """Discard delivery for a task that is no longer relevant."""
        if task_id is None:
            return
        with self._callback_lock:
            self._callbacks.pop(task_id, None)

    def handle_result(self, result):
        """Deliver a completed task on Fenrir's main event-loop thread."""
        if not isinstance(result, dict):
            return
        task_id = result.get("task_id")
        with self._callback_lock:
            callback = self._callbacks.pop(task_id, None)
        if callback is None:
            return
        try:
            callback(result)
        except Exception as error:
            self.env["runtime"]["DebugManager"].write_debug_out(
                "BackgroundTaskManager handle_result: " + str(error),
                debug.DebugLevel.ERROR,
            )

    def _run_worker(self, task_queue):
        while True:
            task = task_queue.get()
            try:
                if task is None:
                    return
                task_id, function, args, kwargs = task
                try:
                    value = function(*args, **kwargs)
                    result = {
                        "task_id": task_id,
                        "succeeded": True,
                        "value": value,
                        "error": "",
                    }
                except Exception as error:
                    result = {
                        "task_id": task_id,
                        "succeeded": False,
                        "value": None,
                        "error": str(error),
                    }

                if self._accepting_tasks:
                    self.env["runtime"]["EventManager"].put_to_event_queue(
                        FenrirEventType.background_task_result,
                        result,
                    )
            finally:
                task_queue.task_done()
