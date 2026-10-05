#!/usr/bin/env python3

import time

from fenrirscreenreader.core.i18n import _


class command:
    def __init__(self):
        self._request_generation = 0
        self._loading = False

    def initialize(self, environment):
        self.env = environment
        self.test_message = _(
            "This is a voice test. The quick brown fox jumps over the lazy dog."
        )
        self.modules = []
        self.voices = []
        self.module_index = 0
        self.voice_index = 0
        self.browserActive = False
        self.originalBindings = {}
        self.lastAnnounceTime = 0

    def shutdown(self):
        self._request_generation += 1
        self._loading = False
        self._leave_voice_browser(False)

    def get_description(self):
        return _("Interactive voice browser with arrow key navigation")

    def run(self):
        if self.browserActive:
            self.exit_voice_browser()
            return

        self.env["runtime"]["OutputManager"].present_text(
            _("Starting voice browser"), interrupt=True
        )

        if self._loading:
            return
        self._loading = True
        self._request_generation += 1
        generation = self._request_generation
        self.env["runtime"]["SpeechDiscoveryManager"].request_modules(
            lambda modules, error: self._modules_ready(
                generation, modules, error
            )
        )

    def _modules_ready(self, generation, modules, error):
        if generation != self._request_generation:
            return
        if error or not modules:
            self._loading = False
            self.env["runtime"]["OutputManager"].present_text(
                _("No speech modules found"), interrupt=True
            )
            return
        self.modules = modules
        current_module = self.env["runtime"]["SettingsManager"].get_setting(
            "speech", "module"
        )
        if current_module and current_module in self.modules:
            self.module_index = self.modules.index(current_module)
        self._request_current_module_voices(generation, True)

    def _request_current_module_voices(self, generation, enter_browser=False):
        module = self.modules[self.module_index]
        self.env["runtime"]["OutputManager"].present_text(
            _("Loading voices for {0}").format(module), interrupt=True
        )
        self.env["runtime"]["SpeechDiscoveryManager"].request_voices(
            module,
            lambda _module, voices, error: self._voices_ready(
                generation, voices, error, enter_browser
            ),
        )

    def _voices_ready(self, generation, voices, error, enter_browser):
        if generation != self._request_generation:
            return
        self._loading = False
        self.voices = voices if not error else []
        self.voice_index = 0
        current_voice = self.env["runtime"]["SettingsManager"].get_setting(
            "speech", "voice"
        )
        if current_voice and current_voice in self.voices:
            self.voice_index = self.voices.index(current_voice)
        if enter_browser:
            self.enter_voice_browser()
        self.announce_current_selection()

    def enter_voice_browser(self):
        """Enter voice browser mode with custom key bindings"""
        self.browserActive = True

        # Store original bindings
        self.originalBindings = self.env["bindings"].copy()

        # Override navigation keys for voice browsing
        # Use lambda to capture self and create bound methods
        self.env["bindings"][str([1, ["KEY_UP"]])] = "VOICE_BROWSER_PREV_VOICE"
        self.env["bindings"][
            str([1, ["KEY_DOWN"]])
        ] = "VOICE_BROWSER_NEXT_VOICE"
        self.env["bindings"][
            str([1, ["KEY_LEFT"]])
        ] = "VOICE_BROWSER_PREV_MODULE"
        self.env["bindings"][
            str([1, ["KEY_RIGHT"]])
        ] = "VOICE_BROWSER_NEXT_MODULE"
        self.env["bindings"][str([1, ["KEY_ENTER"]])] = "VOICE_BROWSER_TEST"
        self.env["bindings"][str([1, ["KEY_SPACE"]])] = "VOICE_BROWSER_APPLY"
        self.env["bindings"][str([1, ["KEY_ESC"]])] = "VOICE_BROWSER_EXIT"

        # Register browser commands
        self.register_browser_commands()

        self.env["runtime"]["OutputManager"].present_text(
            _("Voice browser active"), interrupt=True
        )
        self.env["runtime"]["OutputManager"].present_text(
            _("Up/Down=voices, Left/Right=modules, Enter=test, Space=apply, Esc=exit"),
            interrupt=True,
        )

    def register_browser_commands(self):
        """Register voice browser commands with the command manager"""
        # Create command objects for voice browser actions
        CommandManager = self.env["runtime"]["CommandManager"]

        # This is a hack - we'll store references to our methods in the environment
        # so the key handlers can call them
        if "voiceBrowserInstance" not in self.env["runtime"]:
            self.env["runtime"]["voiceBrowserInstance"] = self

    def exit_voice_browser(self):
        """Exit voice browser and restore normal key bindings"""
        self._leave_voice_browser(True)

    def _leave_voice_browser(self, announce):
        if not self.browserActive:
            return

        self.browserActive = False

        # Restore original bindings
        self.env["bindings"] = self.originalBindings

        # Clean up
        if "voiceBrowserInstance" in self.env["runtime"]:
            del self.env["runtime"]["voiceBrowserInstance"]

        if announce:
            self.env["runtime"]["OutputManager"].present_text(
                _("Voice browser exited"), interrupt=True
            )

    def announce_current_selection(self):
        """Announce current module and voice"""
        # Throttle announcements to avoid spam
        now = time.time()
        if now - self.lastAnnounceTime < 0.3:
            return
        self.lastAnnounceTime = now

        if not self.modules or self.module_index >= len(self.modules):
            return

        module = self.modules[self.module_index]
        if self.voices and self.voice_index < len(self.voices):
            voice = self.voices[self.voice_index].split("|", 1)[0]
            self.env["runtime"]["OutputManager"].present_text(
                _("{0}: {1} ({2}/{3})").format(
                    module, voice, self.voice_index + 1, len(self.voices)
                ),
                interrupt=True,
            )
        else:
            self.env["runtime"]["OutputManager"].present_text(
                _("{0}: No voices").format(module), interrupt=True
            )

    def next_voice(self):
        """Move to next voice"""
        if not self.voices:
            return
        self.voice_index = (self.voice_index + 1) % len(self.voices)
        self.announce_current_selection()

    def prev_voice(self):
        """Move to previous voice"""
        if not self.voices:
            return
        self.voice_index = (self.voice_index - 1) % len(self.voices)
        self.announce_current_selection()

    def next_module(self):
        self._change_module(1)

    def prev_module(self):
        self._change_module(-1)

    def _change_module(self, offset):
        if self._loading or not self.modules:
            return
        self._loading = True
        self._request_generation += 1
        generation = self._request_generation
        self.module_index = (self.module_index + offset) % len(self.modules)
        self._request_current_module_voices(generation)

    def test_voice(self):
        """Test current voice"""
        if not self.voices or self.voice_index >= len(self.voices):
            self.env["runtime"]["OutputManager"].present_text(
                _("No voice selected"), interrupt=True
            )
            return

        module = self.modules[self.module_index]
        encoded_voice = self.voices[self.voice_index]
        voice_name = encoded_voice.split("|", 1)[0]

        self.env["runtime"]["OutputManager"].present_text(
            _("Testing..."), interrupt=True
        )
        self._request_generation += 1
        generation = self._request_generation
        self._loading = True
        self.env["runtime"]["SpeechDiscoveryManager"].request_voice_test(
            module,
            voice_name,
            self.test_message,
            lambda succeeded, error: self._voice_test_ready(
                generation, module, encoded_voice, succeeded, error
            ),
        )

    def _voice_test_ready(
        self, generation, module, voice, succeeded, _error
    ):
        if generation != self._request_generation:
            return
        self._loading = False
        if succeeded:
            self.env["commandBuffer"]["lastTestedModule"] = module
            voice_name, separator, language = voice.partition("|")
            self.env["commandBuffer"]["lastTestedVoice"] = voice_name
            if separator:
                self.env["commandBuffer"]["lastTestedLanguage"] = language
            else:
                self.env["commandBuffer"].pop("lastTestedLanguage", None)
            self.env["runtime"]["OutputManager"].play_sound("Accept")
        else:
            self.env["runtime"]["OutputManager"].play_sound("Error")

    def apply_voice(self):
        """Apply current voice to Fenrir"""
        if not self.voices or self.voice_index >= len(self.voices):
            return

        module = self.modules[self.module_index]
        voice, separator, language = self.voices[self.voice_index].partition(
            "|"
        )

        try:
            SettingsManager = self.env["runtime"]["SettingsManager"]
            SettingsManager.settings["speech"]["driver"] = "speechdDriver"
            SettingsManager.settings["speech"]["module"] = module
            SettingsManager.settings["speech"]["voice"] = voice
            if separator:
                SettingsManager.settings["speech"]["language"] = language

            if "SpeechDriver" in self.env["runtime"]:
                SpeechDriver = self.env["runtime"]["SpeechDriver"]
                SpeechDriver.shutdown()
                SpeechDriver.initialize(self.env)

                self.env["runtime"]["OutputManager"].present_text(
                    _("Voice applied!"), interrupt=True
                )
                self.env["runtime"]["OutputManager"].play_sound("Accept")

        except Exception as e:
            self.env["runtime"]["OutputManager"].present_text(
                _("Apply failed"), interrupt=True
            )
            self.env["runtime"]["OutputManager"].play_sound("Error")

    def set_callback(self, callback):
        pass
