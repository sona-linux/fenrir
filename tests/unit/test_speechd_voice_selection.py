import sys
from types import SimpleNamespace
from unittest.mock import Mock

from fenrirscreenreader.commands.commands import voice_browser
from fenrirscreenreader.commands.commands import voice_browser_safe
from fenrirscreenreader.core import dynamicVoiceMenu
from fenrirscreenreader.core.quickMenuManager import (
    QuickMenuManager,
    SpeechHelperMixin,
)
from fenrirscreenreader.speechDriver import speechdDriver
from fenrirscreenreader.utils.speechd_utils import get_synthesis_voice_name


VOICE_LIST = (
    "                     NAME                 LANGUAGE                  VARIANT\n"
    "             Perfect Paul                    en-US                     none\n"
    "                  Big Bob                    en-US                     none\n"
)


def completed_voice_list():
    return SimpleNamespace(returncode=0, stdout=VOICE_LIST)


def test_quick_menu_preserves_multiword_synthesis_voice_names(monkeypatch):
    monkeypatch.setattr(
        "fenrirscreenreader.core.quickMenuManager.subprocess.run",
        Mock(return_value=completed_voice_list()),
    )
    helper = SpeechHelperMixin()
    helper.env = {"runtime": {"DebugManager": Mock()}}

    assert helper.get_module_voices("doubletalk") == [
        "Perfect Paul",
        "Big Bob",
    ]


def test_safe_voice_browser_preserves_multiword_synthesis_voice_names(
    monkeypatch,
):
    monkeypatch.setattr(
        voice_browser_safe.subprocess,
        "run",
        Mock(return_value=completed_voice_list()),
    )
    browser = voice_browser_safe.command()
    browser.initialize({"runtime": {}})

    assert browser.get_module_voices_with_timeout("doubletalk") == [
        "Perfect Paul",
        "Big Bob",
    ]


def test_interactive_voice_browser_preserves_multiword_synthesis_voice_names(
    monkeypatch,
):
    monkeypatch.setattr(
        voice_browser.subprocess,
        "run",
        Mock(return_value=completed_voice_list()),
    )
    browser = voice_browser.command()

    assert browser.get_module_voices("doubletalk") == [
        "Perfect Paul",
        "Big Bob",
    ]


def test_dynamic_voice_menu_preserves_multiword_synthesis_voice_names(
    monkeypatch,
):
    monkeypatch.setattr(
        dynamicVoiceMenu.subprocess,
        "run",
        Mock(return_value=completed_voice_list()),
    )

    assert dynamicVoiceMenu.get_module_voices("doubletalk") == [
        "Perfect Paul",
        "Big Bob",
    ]


def test_espeak_voice_selection_keeps_language_and_variant_behavior():
    voice = get_synthesis_voice_name(
        "espeak-ng",
        "English (America)+female3 en-US female3",
    )

    assert voice == "en-us+female3"


class RuntimeSettings:
    def __init__(self, module="", voice="en-us", language=""):
        self.values = {
            ("speech", "module"): module,
            ("speech", "voice"): voice,
            ("speech", "language"): language,
        }

    def get_setting(self, section, setting):
        return self.values[(section, setting)]

    def set_setting(self, section, setting, value):
        self.values[(section, setting)] = value


def test_speechd_driver_resolves_blank_module_from_active_default(monkeypatch):
    settings = RuntimeSettings()
    client = Mock()
    client.get_output_module.return_value = "rhvoice"
    speechd = SimpleNamespace(
        SSIPClient=Mock(return_value=client),
        PunctuationMode=Mock(return_value=Mock()),
    )
    monkeypatch.setitem(sys.modules, "speechd", speechd)
    environment = {
        "runtime": {
            "DebugManager": Mock(),
            "SettingsManager": settings,
        }
    }

    driver = speechdDriver.driver()
    driver.initialize(environment)

    assert settings.get_setting("speech", "module") == "rhvoice"
    assert driver.module == "rhvoice"


def test_speechd_driver_keeps_running_when_default_module_query_fails(
    monkeypatch,
):
    settings = RuntimeSettings()
    client = Mock()
    client.get_output_module.side_effect = RuntimeError("query failed")
    speechd = SimpleNamespace(
        SSIPClient=Mock(return_value=client),
        PunctuationMode=Mock(return_value=Mock()),
    )
    monkeypatch.setitem(sys.modules, "speechd", speechd)
    environment = {
        "runtime": {
            "DebugManager": Mock(),
            "SettingsManager": settings,
        }
    }

    driver = speechdDriver.driver()
    driver.initialize(environment)

    assert driver._is_initialized is True
    assert settings.get_setting("speech", "module") == ""


def test_quick_menu_espeak_voice_can_move_away_and_return():
    settings = RuntimeSettings(module="rhvoice")
    manager = QuickMenuManager()
    manager.env = {
        "runtime": {
            "DebugManager": Mock(),
            "OutputManager": Mock(),
            "SettingsManager": settings,
            "SpeechDriver": Mock(),
        }
    }
    manager._modules_cache = ["rhvoice", "espeak-ng"]
    manager._cache_timestamp = float("inf")
    manager._voices_cache["espeak-ng"] = [
        "en-gb",
        "en-us",
        "en-us+female2",
    ]

    assert manager.cycle_speech_module("next") is True
    assert settings.get_setting("speech", "module") == "espeak-ng"
    assert settings.get_setting("speech", "voice") == "en-us"

    assert manager.cycle_speech_voice("next") is True
    assert settings.get_setting("speech", "voice") == "en-us+female2"

    assert manager.cycle_speech_voice("prev") is True
    assert settings.get_setting("speech", "voice") == "en-us"
