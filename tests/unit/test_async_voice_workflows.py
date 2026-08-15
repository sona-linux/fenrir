from unittest.mock import Mock

from fenrirscreenreader.commands.commands import apply_tested_voice
from fenrirscreenreader.commands.commands import voice_browser
from fenrirscreenreader.commands.commands import voice_browser_safe
from fenrirscreenreader.core import dynamicVoiceMenu
from fenrirscreenreader.core.quickMenuManager import QuickMenuManager


class FakeDiscoveryManager:
    def __init__(self):
        self.cached_modules = None
        self.cached_voices = {}
        self.module_callbacks = []
        self.voice_callbacks = {}
        self.test_callbacks = []

    def get_cached_modules(self):
        return self.cached_modules

    def get_cached_voices(self, module):
        return self.cached_voices.get(module)

    def request_modules(self, callback, refresh=False):
        self.module_callbacks.append(callback)
        return len(self.module_callbacks)

    def request_voices(self, module, callback, refresh=False):
        self.voice_callbacks.setdefault(module, []).append(callback)
        return len(self.voice_callbacks[module])

    def request_voice_test(self, module, voice, message, callback):
        self.test_callbacks.append((module, voice, message, callback))
        return len(self.test_callbacks)

    def complete_modules(self, modules, error=""):
        self.cached_modules = modules
        callbacks = self.module_callbacks
        self.module_callbacks = []
        for callback in callbacks:
            callback(list(modules), error)

    def complete_voices(self, module, voices, error=""):
        self.cached_voices[module] = voices
        callbacks = self.voice_callbacks.pop(module, [])
        for callback in callbacks:
            callback(module, list(voices), error)

    def complete_test(self, succeeded, error=""):
        _module, _voice, _message, callback = self.test_callbacks.pop(0)
        callback(succeeded, error)


class RuntimeSettings:
    def __init__(
        self,
        module="rhvoice",
        voice="alan",
        language="en-us",
        driver="speechdDriver",
    ):
        self.values = {
            ("speech", "driver"): driver,
            ("speech", "module"): module,
            ("speech", "voice"): voice,
            ("speech", "language"): language,
        }

    def get_setting(self, section, setting):
        return self.values[(section, setting)]

    def set_setting(self, section, setting, value):
        self.values[(section, setting)] = value


def create_voice_environment(discovery):
    return {
        "runtime": {
            "DebugManager": Mock(),
            "OutputManager": Mock(),
            "SpeechDiscoveryManager": discovery,
        },
        "commandBuffer": {},
    }


def test_safe_browser_records_voice_only_after_successful_test():
    discovery = FakeDiscoveryManager()
    environment = create_voice_environment(discovery)
    browser = voice_browser_safe.command()
    browser.initialize(environment)

    browser.run()
    assert "lastTestedVoice" not in environment["commandBuffer"]

    discovery.complete_modules(["rhvoice"])
    discovery.complete_voices("rhvoice", ["alan", "slt"])
    assert "lastTestedVoice" not in environment["commandBuffer"]

    discovery.complete_test(True)
    assert environment["commandBuffer"]["lastTestedModule"] == "rhvoice"
    assert environment["commandBuffer"]["lastTestedVoice"] == "alan"


def test_safe_browser_does_not_record_failed_test():
    discovery = FakeDiscoveryManager()
    environment = create_voice_environment(discovery)
    browser = voice_browser_safe.command()
    browser.initialize(environment)

    browser.run()
    discovery.complete_modules(["rhvoice"])
    discovery.complete_voices("rhvoice", ["alan"])
    discovery.complete_test(False, "test timed out")

    assert "lastTestedVoice" not in environment["commandBuffer"]


def test_safe_browser_keeps_voxin_language_separate():
    discovery = FakeDiscoveryManager()
    environment = create_voice_environment(discovery)
    browser = voice_browser_safe.command()
    browser.initialize(environment)

    browser.run()
    discovery.complete_modules(["voxin"])
    discovery.complete_voices("voxin", ["Nathan|en-US"])
    discovery.complete_test(True)

    assert environment["commandBuffer"]["lastTestedVoice"] == "Nathan"
    assert environment["commandBuffer"]["lastTestedLanguage"] == "en-US"


def test_interactive_browser_keeps_voxin_language_through_test_and_apply():
    discovery = FakeDiscoveryManager()
    environment = create_voice_environment(discovery)
    environment["runtime"]["SettingsManager"] = Mock(
        settings={"speech": {}},
    )
    browser = voice_browser.command()
    browser.initialize(environment)
    browser.modules = ["voxin"]
    browser.voices = ["Nathan|en-US"]

    browser.test_voice()
    assert discovery.test_callbacks[0][1] == "Nathan"
    discovery.complete_test(True)
    assert environment["commandBuffer"]["lastTestedVoice"] == "Nathan"
    assert environment["commandBuffer"]["lastTestedLanguage"] == "en-US"

    browser.apply_voice()
    speech_settings = environment["runtime"]["SettingsManager"].settings[
        "speech"
    ]
    assert speech_settings["voice"] == "Nathan"
    assert speech_settings["language"] == "en-US"


def test_apply_tested_voice_applies_voxin_language():
    settings = RuntimeSettings()
    speech_driver = Mock()
    environment = {
        "runtime": {
            "OutputManager": Mock(),
            "SettingsManager": settings,
            "SpeechDriver": speech_driver,
        },
        "commandBuffer": {
            "lastTestedModule": "voxin",
            "lastTestedVoice": "Nathan",
            "lastTestedLanguage": "en-US",
        },
    }
    command = apply_tested_voice.command()
    command.initialize(environment)

    command.run()

    assert settings.get_setting("speech", "language") == "en-US"
    speech_driver.set_language.assert_called_once_with("en-US")


def test_dynamic_voice_command_commits_result_on_main_loop_callback():
    discovery = FakeDiscoveryManager()
    environment = create_voice_environment(discovery)
    voice_command = dynamicVoiceMenu.DynamicVoiceCommand(
        "rhvoice", "alan", environment
    )

    voice_command.run()
    assert environment["commandBuffer"] == {}

    discovery.complete_test(True)
    assert environment["commandBuffer"]["pendingVoiceModule"] == "rhvoice"
    assert environment["commandBuffer"]["pendingVoiceVoice"] == "alan"
    assert environment["commandBuffer"]["voiceTestCompleted"] is True


def test_dynamic_voxin_voice_keeps_language_out_of_voice_name():
    discovery = FakeDiscoveryManager()
    environment = create_voice_environment(discovery)
    voice_command = dynamicVoiceMenu.DynamicVoiceCommand(
        "voxin", "Nathan|en-US", environment
    )

    voice_command.run()
    assert discovery.test_callbacks[0][1] == "Nathan"

    discovery.complete_test(True)
    assert environment["commandBuffer"]["pendingVoiceVoice"] == "Nathan"
    assert environment["commandBuffer"]["pendingVoiceLanguage"] == "en-US"


def test_quick_menu_waits_for_discovery_then_applies_module():
    discovery = FakeDiscoveryManager()
    settings = RuntimeSettings()
    output_manager = Mock()
    manager = QuickMenuManager()
    manager.env = {
        "runtime": {
            "DebugManager": Mock(),
            "OutputManager": output_manager,
            "SettingsManager": settings,
            "SpeechDriver": Mock(),
            "SpeechDiscoveryManager": discovery,
        }
    }

    assert manager.cycle_speech_module("next") is False
    assert settings.get_setting("speech", "module") == "rhvoice"

    discovery.complete_modules(["rhvoice", "espeak-ng"])
    discovery.complete_voices("espeak-ng", ["en-us"])

    assert settings.get_setting("speech", "module") == "espeak-ng"
    assert settings.get_setting("speech", "voice") == "en-us"
    output_manager.present_text.assert_any_call("espeak-ng", interrupt=True)


def test_quick_menu_deduplicates_voice_request_for_module_cycle():
    discovery = FakeDiscoveryManager()
    discovery.cached_modules = ["rhvoice", "espeak-ng"]
    settings = RuntimeSettings()
    manager = QuickMenuManager()
    manager.env = {
        "runtime": {
            "DebugManager": Mock(),
            "OutputManager": Mock(),
            "SettingsManager": settings,
            "SpeechDriver": Mock(),
            "SpeechDiscoveryManager": discovery,
        }
    }

    assert manager.cycle_speech_module("next") is False
    assert manager.cycle_speech_module("next") is False
    assert len(discovery.voice_callbacks["espeak-ng"]) == 1


def test_dynamic_vmenu_keeps_loading_entry_until_all_results_arrive():
    discovery = FakeDiscoveryManager()
    environment = create_voice_environment(discovery)
    vmenu_manager = Mock()
    vmenu_manager.env = environment
    vmenu_manager.menuDict = {}
    vmenu_manager._voice_menu_generation = 0
    vmenu_manager.get_active.return_value = False

    dynamicVoiceMenu.add_dynamic_voice_menus(vmenu_manager)
    assert "Loading voices Action" in vmenu_manager.menuDict[
        "Voice Browser Menu"
    ]

    discovery.complete_modules(["rhvoice", "espeak-ng"])
    discovery.complete_voices("rhvoice", ["alan"])
    assert "Loading voices Action" in vmenu_manager.menuDict[
        "Voice Browser Menu"
    ]

    discovery.complete_voices("espeak-ng", ["en-us"])
    voice_menu = vmenu_manager.menuDict["Voice Browser Menu"]
    assert "rhvoice Menu" in voice_menu
    assert "espeak-ng Menu" in voice_menu
    assert "alan Action" in voice_menu["rhvoice Menu"]


def test_dynamic_vmenu_does_not_replace_active_loading_menu():
    discovery = FakeDiscoveryManager()
    environment = create_voice_environment(discovery)
    vmenu_manager = Mock()
    vmenu_manager.env = environment
    vmenu_manager.menuDict = {}
    vmenu_manager._voice_menu_generation = 0
    vmenu_manager.get_active.return_value = False

    dynamicVoiceMenu.add_dynamic_voice_menus(vmenu_manager)
    vmenu_manager.get_active.return_value = True
    discovery.complete_modules(["voxin"])
    discovery.complete_voices("voxin", ["Nathan|en-US"])

    voice_menu = vmenu_manager.menuDict["Voice Browser Menu"]
    assert "Loading voices Action" in voice_menu
    assert vmenu_manager._voice_menu_refresh_pending is True
