#!/usr/bin/env python3
# -*- coding: utf-8 -*-

# Fenrir TTY screen reader
# By Chrys, Storm Dragon, and contributors.
# generic driver

import shlex
import subprocess
from queue import Empty
from queue import Queue
from subprocess import Popen
from threading import Lock
from threading import Thread

from fenrirscreenreader.core import debug
from fenrirscreenreader.core.speechDriver import speech_driver


class SpeakQueue(Queue):
    def clear(self):
        try:
            while True:
                self.get_nowait()
        except Empty:
            pass


class driver(speech_driver):
    def __init__(self):
        speech_driver.__init__(self)
        self.proc = None
        self.speech_thread = Thread(target=self.worker)
        self.lock = Lock()
        self.text_queue = SpeakQueue()

    def initialize(self, environment):
        self.env = environment
        self.min_volume = self.env["runtime"][
            "SettingsManager"
        ].get_setting_as_int("speech", "fenrir_min_volume")
        self.max_volume = self.env["runtime"][
            "SettingsManager"
        ].get_setting_as_int("speech", "fenrir_max_volume")
        self.min_pitch = self.env["runtime"][
            "SettingsManager"
        ].get_setting_as_int("speech", "fenrir_min_pitch")
        self.max_pitch = self.env["runtime"][
            "SettingsManager"
        ].get_setting_as_int("speech", "fenrir_max_pitch")
        self.min_rate = self.env["runtime"][
            "SettingsManager"
        ].get_setting_as_int("speech", "fenrir_min_rate")
        self.max_rate = self.env["runtime"][
            "SettingsManager"
        ].get_setting_as_int("speech", "fenrir_max_rate")

        self.speech_command = self.env["runtime"][
            "SettingsManager"
        ].get_setting("speech", "generic_speech_command")
        if self.speech_command == "":
            self.speech_command = (
                "espeak -a fenrir_volume -s fenrir_rate -p fenrir_pitch "
                '-v fenrir_voice -- "fenrir_text"'
            )
        if False:  # for debugging overwrite here
            # self.speech_command = 'spd-say --wait -r 100 -i 100 "fenrir_text"'
            self.speech_command = 'flite -t "fenrir_text"'

        self._is_initialized = True
        if self._is_initialized:
            self.speech_thread.start()

    def shutdown(self):
        if not self._is_initialized:
            return
        self.cancel()
        self.text_queue.put(-1)

    def speak(self, text, queueable=True, ignore_punctuation=False):
        if not self._is_initialized:
            return
        if not queueable:
            self.cancel()
        utterance = {
            "text": text,
            "volume": self.volume,
            "rate": self.rate,
            "pitch": self.pitch,
            "module": self.module,
            "language": self.language,
            "voice": self.voice,
        }
        self.text_queue.put(utterance.copy())

    def cancel(self):
        if not self._is_initialized:
            return
        self.clear_buffer()
        self.lock.acquire(True)
        try:
            if self.proc:
                try:
                    self.proc.terminate()
                    # Wait for process to finish to prevent zombies
                    try:
                        self.proc.wait(timeout=1.0)
                    except subprocess.TimeoutExpired:
                        # If terminate didn't work, force kill
                        self.proc.kill()
                        self.proc.wait(timeout=1.0)
                except Exception as e:
                    self.env["runtime"]["DebugManager"].write_debug_out(
                        "speech_driver:Cancel:self.proc.terminate():" + str(e),
                        debug.DebugLevel.WARNING,
                    )
                    try:
                        self.proc.kill()
                        # Wait after kill to prevent zombies
                        self.proc.wait(timeout=1.0)
                    except Exception as e:
                        self.env["runtime"]["DebugManager"].write_debug_out(
                            "speech_driver:Cancel:self.proc.kill():" + str(e),
                            debug.DebugLevel.WARNING,
                        )
                self.proc = None
        finally:
            # Ensure lock is always released, even if process termination fails
            self.lock.release()


    def clear_buffer(self):
        if not self._is_initialized:
            return
        self.text_queue.clear()

    def set_voice(self, voice):
        if not self._is_initialized:
            return
        self.voice = str(voice)

    def set_pitch(self, pitch):
        if not self._is_initialized:
            return
        self.pitch = str(
            self.min_pitch + pitch * (self.max_pitch - self.min_pitch)
        )

    def set_rate(self, rate):
        if not self._is_initialized:
            return
        self.rate = str(self.min_rate + rate * (self.max_rate - self.min_rate))

    def set_module(self, module):
        if not self._is_initialized:
            return
        self.module = str(module)

    def set_language(self, language):
        if not self._is_initialized:
            return
        self.language = str(language)

    def set_volume(self, volume):
        if not self._is_initialized:
            return
        self.volume = str(
            self.min_volume + volume * (self.max_volume - self.min_volume)
        )

    def _build_speech_command(self, utterance):
        replacements = {
            "fenrir_volume": str(utterance["volume"]),
            "fenrir_module": str(utterance["module"]),
            "fenrir_language": str(utterance["language"]),
            "fenrir_voice": str(utterance["voice"]),
            "fenrir_pitch": str(utterance["pitch"]),
            "fenrir_rate": str(utterance["rate"]),
            "fenrir_text": shlex.quote(str(utterance["text"])),
        }
        speech_command = shlex.split(self.speech_command)
        for idx, word in enumerate(speech_command):
            for placeholder, value in replacements.items():
                word = word.replace(placeholder, value)
            speech_command[idx] = word
        return speech_command

    def worker(self):
        while True:
            utterance = self.text_queue.get()

            if isinstance(utterance, int):
                if utterance == -1:
                    return
                else:
                    continue
            elif not isinstance(utterance, dict):
                continue
            # no text means nothing to speak
            if "text" not in utterance:
                continue
            if not isinstance(utterance["text"], str):
                continue
            if utterance["text"] == "":
                continue
            # check for valid data fields
            if "volume" not in utterance:
                utterance["volume"] = ""
            if not isinstance(utterance["volume"], str):
                utterance["volume"] = ""
            if "module" not in utterance:
                utterance["module"] = ""
            if not isinstance(utterance["module"], str):
                utterance["module"] = ""
            if "language" not in utterance:
                utterance["language"] = ""
            if not isinstance(utterance["language"], str):
                utterance["language"] = ""
            if "voice" not in utterance:
                utterance["voice"] = ""
            if not isinstance(utterance["voice"], str):
                utterance["voice"] = ""
            if "pitch" not in utterance:
                utterance["pitch"] = ""
            if not isinstance(utterance["pitch"], str):
                utterance["pitch"] = ""
            if "rate" not in utterance:
                utterance["rate"] = ""
            if not isinstance(utterance["rate"], str):
                utterance["rate"] = ""

            popen_speech_command = self._build_speech_command(utterance)

            try:
                self.env["runtime"]["DebugManager"].write_debug_out(
                    "speech_driver:worker:" + " ".join(popen_speech_command),
                    debug.DebugLevel.INFO,
                )
                self.lock.acquire(True)
                self.proc = Popen(
                    popen_speech_command,
                    stdin=None,
                    stdout=None,
                    stderr=None,
                    shell=False,
                )
                self.lock.release()
                self.proc.wait()
            except Exception as e:
                self.env["runtime"]["DebugManager"].write_debug_out(
                    "speech_driver:worker:" + str(e), debug.DebugLevel.ERROR
                )

            self.lock.acquire(True)
            self.proc = None
            self.lock.release()
