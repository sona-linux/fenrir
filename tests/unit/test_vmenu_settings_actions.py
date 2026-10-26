from configparser import ConfigParser
import importlib.util
from pathlib import Path
from unittest.mock import Mock

import pytest

from fenrirscreenreader.commands.commands import save_settings
from fenrirscreenreader.core import settingsManager


def load_action(relative_path):
    candidates = []
    for parent in Path(__file__).resolve().parents:
        candidates.append(parent / "src/fenrirscreenreader")
    candidates.extend(Path(settingsManager.__file__).resolve().parents)
    for root in candidates:
        path = root / "commands/vmenu-profiles/KEY/fenrir" / relative_path
        if path.is_file():
            spec = importlib.util.spec_from_file_location("vmenu_action", path)
            module = importlib.util.module_from_spec(spec)
            spec.loader.exec_module(module)
            return module.command()
    pytest.fail("Cannot locate bundled VMenu action " + relative_path)


@pytest.fixture
def environment(tmp_path):
    config = ConfigParser()
    config.read_dict(
        {
            "keyboard": {"word_echo": "False", "grab_devices": "True"},
            "sound": {"enabled": "True", "volume": "0.7"},
        }
    )
    settings = settingsManager.SettingsManager()
    settings.settings_file = str(tmp_path / "settings.conf")
    settings.save_settings_path = settings.settings_file
    env = {
        "settings": config,
        "runtime": {
            "SettingsManager": settings,
            "OutputManager": Mock(),
            "DebugManager": Mock(),
        },
    }
    settings.initialize(env)
    return env


@pytest.mark.parametrize(
    "action_path,section,setting",
    [
        ("keyboard/toggle_word_echo.py", "keyboard", "word_echo"),
        ("sound/toggle_enabled.py", "sound", "enabled"),
    ],
)
@pytest.mark.parametrize("initial", [False, True])
def test_boolean_actions_toggle_effective_setting_twice(
    environment, action_path, section, setting, initial
):
    settings = environment["runtime"]["SettingsManager"]
    settings.set_setting(section, setting, str(initial))
    action = load_action(action_path)
    action.initialize(environment)
    action.run()
    assert settings.get_setting_as_bool(section, setting) is not initial
    action.run()
    assert settings.get_setting_as_bool(section, setting) is initial
    assert not Path(settings.settings_file).exists()


@pytest.mark.parametrize(
    "action_path,section,setting",
    [
        ("keyboard/toggle_word_echo.py", "keyboard", "word_echo"),
        ("sound/toggle_enabled.py", "sound", "enabled"),
    ],
)
@pytest.mark.parametrize("failure", ["exception", "ignored"])
def test_boolean_actions_report_failed_write(
    environment, monkeypatch, action_path, section, setting, failure
):
    settings = environment["runtime"]["SettingsManager"]
    initial = settings.get_setting_as_bool(section, setting)
    monkeypatch.setattr(
        settings,
        "set_setting",
        Mock(
            side_effect=ValueError("Write rejected") if failure == "exception" else None
        ),
    )
    action = load_action(action_path)
    action.initialize(environment)
    action.run()
    assert settings.get_setting_as_bool(section, setting) is initial
    texts = [
        call.args[0]
        for call in environment["runtime"]["OutputManager"].present_text.call_args_list
    ]
    assert any("Failed to change" in text for text in texts)
    assert not any(
        text.endswith("enabled") or text.endswith("disabled") for text in texts
    )


@pytest.mark.parametrize("initial", [False, True])
def test_grab_action_defers_until_saved_and_restarted(environment, initial):
    settings = environment["runtime"]["SettingsManager"]
    settings.set_setting("keyboard", "grab_devices", str(initial))
    action = load_action("keyboard/toggle_grab_devices.py")
    action.initialize(environment)
    action.run()
    assert settings.get_grab_devices_for_restart() is not initial
    assert settings.get_setting_as_bool("keyboard", "grab_devices") is initial
    assert settings.get_setting("keyboard", "grab_devices") == str(initial)
    assert not Path(settings.settings_file).exists()

    settings.set_setting("keyboard", "word_echo", "True")
    save_action = load_action("management/save_config.py")
    save_action.initialize(environment)
    save_action.run()
    persisted = ConfigParser()
    persisted.read(settings.settings_file)
    assert persisted.getboolean("keyboard", "grab_devices") is not initial
    assert persisted.getboolean("keyboard", "word_echo") is True
    assert settings.get_setting_as_bool("keyboard", "grab_devices") is initial

    # Even a reload must leave cleanup using the active device-grabbing mode.
    assert settings.load_settings(settings.settings_file)
    assert settings.get_setting_as_bool("keyboard", "grab_devices") is initial
    restarted = settingsManager.SettingsManager()
    restarted.initialize({"settings": persisted})
    assert restarted.get_setting_as_bool("keyboard", "grab_devices") is not initial


def test_grab_action_can_cancel_a_pending_change(environment):
    settings = environment["runtime"]["SettingsManager"]
    action = load_action("keyboard/toggle_grab_devices.py")
    action.initialize(environment)
    action.run()
    action.run()
    assert settings.get_grab_devices_for_restart() is True
    assert settings.save_settings()
    config = ConfigParser()
    config.read(settings.settings_file)
    assert config.getboolean("keyboard", "grab_devices") is True


@pytest.mark.parametrize(
    "initial,expected", [(0.0, 0.1), (0.7, 0.8), (0.95, 1.0), (1.0, 0.9)]
)
def test_volume_action_adjusts_and_reverses_at_maximum(environment, initial, expected):
    settings = environment["runtime"]["SettingsManager"]
    settings.set_setting("sound", "volume", str(initial))
    action = load_action("sound/adjust_volume.py")
    action.initialize(environment)
    action.run()
    assert settings.get_setting_as_float("sound", "volume") == expected
    assert settings.get_setting_as_bool("sound", "enabled") is True
    assert not Path(settings.settings_file).exists()


def test_volume_action_reports_rejected_write(environment, monkeypatch):
    settings = environment["runtime"]["SettingsManager"]
    monkeypatch.setattr(settings, "set_setting", Mock())
    action = load_action("sound/adjust_volume.py")
    action.initialize(environment)
    action.run()
    assert settings.get_setting_as_float("sound", "volume") == 0.7
    texts = [
        call.args[0]
        for call in environment["runtime"]["OutputManager"].present_text.call_args_list
    ]
    assert "Failed to change sound volume" in texts
    assert not any("Sound volume set" in text for text in texts)


@pytest.mark.parametrize(
    "action_path",
    [None, "management/save_config.py", "management/save_session_settings.py"],
)
def test_save_actions_report_failure(environment, action_path):
    settings = environment["runtime"]["SettingsManager"]
    # Writing over a directory fails without relying on permissions or root.
    settings.save_settings_path = str(Path(settings.settings_file).parent)
    action = (
        save_settings.command() if action_path is None else load_action(action_path)
    )
    action.initialize(environment)
    action.run()
    texts = [
        call.args[0]
        for call in environment["runtime"]["OutputManager"].present_text.call_args_list
    ]
    assert any("Failed to save" in text for text in texts)
    assert not any(
        "saved successfully" in text or text == "Settings saved." for text in texts
    )


def test_normal_save_command_persists_staged_grab_choice(environment):
    settings = environment["runtime"]["SettingsManager"]
    settings.stage_grab_devices(False)
    action = save_settings.command()
    action.initialize(environment)
    action.run()
    config = ConfigParser()
    config.read(settings.settings_file)
    assert config.getboolean("keyboard", "grab_devices") is False
    assert settings.get_setting_as_bool("keyboard", "grab_devices") is True


@pytest.mark.parametrize(
    "action_path,setting",
    [
        ("keyboard/toggle_word_echo.py", "word_echo"),
        ("keyboard/toggle_grab_devices.py", "grab_devices"),
    ],
)
def test_keyboard_actions_save_when_config_uses_section_defaults(
    environment, action_path, setting
):
    environment["settings"].remove_section("keyboard")
    settings = environment["runtime"]["SettingsManager"]
    action = load_action(action_path)
    action.initialize(environment)
    initial = settings.get_setting_as_bool("keyboard", setting)
    action.run()
    assert settings.save_settings()
    config = ConfigParser()
    config.read(settings.settings_file)
    assert config.getboolean("keyboard", setting) is not initial
