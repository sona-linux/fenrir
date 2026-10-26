#!/usr/bin/env python3

from fenrirscreenreader.core import debug
from fenrirscreenreader.core.i18n import _


class command:
    def __init__(self):
        self._request_generation = 0
        self._loading = False

    def initialize(self, environment):
        self.env = environment
        self.test_message = (
            _("Voice test: The quick brown fox jumps over the lazy dog.")
        )

    def shutdown(self):
        self._request_generation += 1
        self._loading = False

    def get_description(self):
        return _("browse and test Speech Dispatcher voices")

    def run(self):
        if self._loading:
            return
        self._loading = True
        self._request_generation += 1
        generation = self._request_generation
        self.env["runtime"]["OutputManager"].present_text(
            _("Loading speech modules"), interrupt=True
        )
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
            self._report_error(_("No speech modules found"), error)
            return

        module_index = self.env["commandBuffer"].get(
            "safeBrowserModuleIndex", 0
        )
        if module_index >= len(modules):
            module_index = 0
        module = modules[module_index]
        self.env["runtime"]["OutputManager"].present_text(
            _("Loading voices for {module}").format(module=module),
            interrupt=True,
        )
        self.env["runtime"]["SpeechDiscoveryManager"].request_voices(
            module,
            lambda _module, voices, voice_error: self._voices_ready(
                generation,
                modules,
                module_index,
                voices,
                voice_error,
            ),
        )

    def _voices_ready(
        self, generation, modules, module_index, voices, error
    ):
        if generation != self._request_generation:
            return
        if error or not voices:
            self._loading = False
            next_module = (module_index + 1) % len(modules)
            self.env["commandBuffer"]["safeBrowserModuleIndex"] = next_module
            self.env["commandBuffer"]["safeBrowserVoiceIndex"] = 0
            self._report_error(_("No voices found"), error)
            return

        voice_index = self.env["commandBuffer"].get(
            "safeBrowserVoiceIndex", 0
        )
        if voice_index >= len(voices):
            voice_index = 0
        module = modules[module_index]
        voice = voices[voice_index]
        voice_name = voice.split("|", 1)[0]
        self.env["runtime"]["OutputManager"].present_text(
            _("Module: {module}, voice: {voice}").format(
                module=module, voice=voice_name
            ),
            interrupt=True,
        )
        self.env["runtime"]["OutputManager"].present_text(
            _("Testing voice"), interrupt=True
        )
        self.env["runtime"]["SpeechDiscoveryManager"].request_voice_test(
            module,
            voice_name,
            self.test_message,
            lambda succeeded, test_error: self._test_ready(
                generation,
                modules,
                module_index,
                voices,
                voice_index,
                succeeded,
                test_error,
            ),
        )

    def _test_ready(
        self,
        generation,
        modules,
        module_index,
        voices,
        voice_index,
        succeeded,
        error,
    ):
        if generation != self._request_generation:
            return
        self._loading = False
        module = modules[module_index]
        voice_name, separator, language = voices[voice_index].partition("|")
        if succeeded:
            self.env["commandBuffer"]["lastTestedModule"] = module
            self.env["commandBuffer"]["lastTestedVoice"] = voice_name
            if separator:
                self.env["commandBuffer"]["lastTestedLanguage"] = language
            else:
                self.env["commandBuffer"].pop("lastTestedLanguage", None)
            self.env["runtime"]["OutputManager"].present_text(
                _("Voice test completed successfully"), interrupt=True
            )
        else:
            self._report_error(_("Voice test failed"), error)

        voice_index += 1
        if voice_index >= len(voices):
            voice_index = 0
            module_index = (module_index + 1) % len(modules)
        self.env["commandBuffer"]["safeBrowserModuleIndex"] = module_index
        self.env["commandBuffer"]["safeBrowserVoiceIndex"] = voice_index

    def _report_error(self, message, detail):
        if detail:
            self.env["runtime"]["DebugManager"].write_debug_out(
                f"voice_browser_safe: {detail}",
                debug.DebugLevel.ERROR,
            )
        self.env["runtime"]["OutputManager"].present_text(
            message, interrupt=True
        )

    def set_callback(self, callback):
        pass
