from unittest.mock import Mock

import pytest

from fenrirscreenreader.core.eventData import FenrirEventType
from fenrirscreenreader.core.fenrirManager import FenrirManager
from fenrirscreenreader.core.inputManager import InputManager


def create_input_manager():
    input_driver = Mock(get_led_state=Mock(return_value=False))
    settings_manager = Mock()
    settings_manager.get_setting_as_float.return_value = 0.2
    manager = InputManager()
    manager.env = {
        "input": {
            "curr_input": [],
            "prev_input": [],
            "event_buffer": [object()],
            "shortcut_repeat": 1,
            "old_num_lock": False,
            "new_num_lock": False,
            "old_caps_lock": False,
            "new_caps_lock": False,
            "old_scroll_lock": False,
            "new_scroll_lock": False,
        },
        "runtime": {
            "DebugManager": Mock(),
            "InputDriver": input_driver,
            "SettingsManager": settings_manager,
        },
    }
    manager.lastDeepestInput = []
    manager.lastInputTime = 0
    manager.handle_led_states = Mock()
    return manager


def send_input(manager, event_name, event_state):
    manager.handle_input_event(
        {"event_name": event_name, "event_state": event_state}
    )


def create_handle_input_manager(no_key_pressed):
    manager = FenrirManager.__new__(FenrirManager)
    manager.modifierInput = False
    manager.modifier_prefix_input = True
    manager.singleKeyCommand = False
    manager.command = ""
    manager.detect_shortcut_command = Mock()
    manager.update_key_forward = Mock()

    input_manager = Mock(
        convert_event_name=Mock(side_effect=lambda key_name: key_name),
        no_key_pressed=Mock(return_value=no_key_pressed),
    )
    manager.environment = {
        "input": {"key_forward": 0},
        "runtime": {
            "DebugManager": Mock(write_debug_out=Mock()),
            "InputManager": input_manager,
            "ScreenManager": Mock(is_ignored_screen=Mock(return_value=False)),
            "HelpManager": Mock(is_tutorial_mode=Mock(return_value=False)),
            "VmenuManager": Mock(get_active=Mock(return_value=False)),
            "DiffReviewManager": Mock(is_active=Mock(return_value=False)),
            "SpeechHistoryManager": Mock(is_active=Mock(return_value=False)),
            "CommandManager": Mock(execute_default_trigger=Mock()),
        },
    }
    return manager, input_manager


@pytest.mark.unit
def test_input_manager_recognizes_conventional_modifier_prefix():
    input_manager = InputManager()
    input_manager.env = {"input": {"curr_input": ["KEY_CTRL", "KEY_SHIFT"]}}

    assert input_manager.curr_input_is_modifier_prefix() is True

    input_manager.env["input"]["curr_input"].append("KEY_S")

    assert input_manager.curr_input_is_modifier_prefix() is False


@pytest.mark.unit
def test_bare_key_taps_advance_shortcut_repeat(monkeypatch):
    manager = create_input_manager()
    monkeypatch.setattr(
        "fenrirscreenreader.core.inputManager.time.time", lambda: 1.0
    )

    send_input(manager, "KEY_KP5", 1)
    assert manager.env["input"]["shortcut_repeat"] == 1
    send_input(manager, "KEY_KP5", 0)
    send_input(manager, "KEY_KP5", 1)
    assert manager.env["input"]["shortcut_repeat"] == 2
    send_input(manager, "KEY_KP5", 0)
    send_input(manager, "KEY_KP5", 1)
    assert manager.env["input"]["shortcut_repeat"] == 3


@pytest.mark.unit
def test_tutorial_toggle_runs_while_tutorial_mode_is_active():
    manager = FenrirManager.__new__(FenrirManager)
    command_manager = Mock()
    command_manager.command_exists.return_value = False
    manager.environment = {
        "runtime": {
            "HelpManager": Mock(
                is_tutorial_mode=Mock(return_value=True)
            ),
            "CommandManager": command_manager,
            "ReadAllManager": Mock(is_active=Mock(return_value=False)),
            "VmenuManager": Mock(get_active=Mock(return_value=False)),
            "SpeechHistoryManager": Mock(is_active=Mock(return_value=False)),
        }
    }

    manager.handle_execute_command({"data": "TOGGLE_TUTORIAL_MODE"})

    command_manager.run_command.assert_called_once_with(
        "TOGGLE_TUTORIAL_MODE", "commands"
    )
    command_manager.execute_command.assert_not_called()


@pytest.mark.unit
def test_tutorial_mode_swallows_input_on_ignored_screen():
    manager, input_manager = create_handle_input_manager(
        no_key_pressed=False
    )
    manager.environment["runtime"]["HelpManager"].is_tutorial_mode.return_value = (
        True
    )
    manager.environment["runtime"]["ScreenManager"].is_ignored_screen.return_value = (
        True
    )

    manager.handle_input(
        {"data": {"event_name": "KEY_A", "event_state": 1}}
    )

    input_manager.clear_event_buffer.assert_called()
    input_manager.write_event_buffer.assert_not_called()
    input_manager.key_echo.assert_called_once_with(
        {"event_name": "KEY_A", "event_state": 1}
    )
    manager.detect_shortcut_command.assert_called_once_with()


@pytest.mark.unit
def test_tutorial_mode_promotes_non_fenrir_chord_to_command():
    manager = FenrirManager.__new__(FenrirManager)
    manager.modifierInput = False
    manager.modifier_prefix_input = False
    manager.singleKeyCommand = False
    manager.command = ""
    input_manager = Mock(
        is_key_press=Mock(return_value=False),
        curr_input_has_command_modifier=Mock(return_value=False),
        curr_input_is_modifier_prefix=Mock(return_value=False),
        no_key_pressed=Mock(return_value=False),
        get_curr_shortcut=Mock(
            return_value=str([1, ["KEY_CTRL", "KEY_S"]])
        ),
        get_command_for_shortcut=Mock(return_value="SPELL_CHECK"),
    )
    event_manager = Mock()
    manager.environment = {
        "input": {
            "key_forward": 0,
            "prev_input": ["KEY_CTRL"],
            "curr_input": ["KEY_CTRL", "KEY_S"],
        },
        "runtime": {
            "InputManager": input_manager,
            "EventManager": event_manager,
            "HelpManager": Mock(
                is_tutorial_mode=Mock(return_value=True)
            ),
            "VmenuManager": Mock(get_active=Mock(return_value=False)),
            "DiffReviewManager": Mock(is_active=Mock(return_value=False)),
            "SpeechHistoryManager": Mock(is_active=Mock(return_value=False)),
        },
    }

    manager.detect_shortcut_command()

    event_manager.put_to_event_queue.assert_called_once_with(
        FenrirEventType.execute_command, "SPELL_CHECK"
    )


@pytest.mark.unit
def test_bare_key_taps_resolve_progressive_shortcuts(monkeypatch):
    manager = create_input_manager()
    monkeypatch.setattr(
        "fenrirscreenreader.core.inputManager.time.time", lambda: 1.0
    )
    manager.env["runtime"]["CursorManager"] = Mock(
        should_process_numpad_commands=Mock(return_value=True)
    )
    manager.env["bindings"] = {
        str([1, ["KEY_KP5"]]): "REVIEW_CURR_WORD",
        str([2, ["KEY_KP5"]]): "REVIEW_CURR_WORD_SPELL",
        str([3, ["KEY_KP5"]]): "REVIEW_CURR_WORD_PHONETIC",
    }

    resolved_commands = []
    for _tap in range(3):
        send_input(manager, "KEY_KP5", 1)
        shortcut = manager.get_curr_shortcut()
        resolved_commands.append(manager.get_command_for_shortcut(shortcut))
        send_input(manager, "KEY_KP5", 0)

    assert resolved_commands == [
        "REVIEW_CURR_WORD",
        "REVIEW_CURR_WORD_SPELL",
        "REVIEW_CURR_WORD_PHONETIC",
    ]


@pytest.mark.unit
def test_different_bare_key_starts_new_repeat_sequence(monkeypatch):
    manager = create_input_manager()
    monkeypatch.setattr(
        "fenrirscreenreader.core.inputManager.time.time", lambda: 1.0
    )

    send_input(manager, "KEY_KP5", 1)
    send_input(manager, "KEY_KP5", 0)
    send_input(manager, "KEY_KP5", 1)
    assert manager.env["input"]["shortcut_repeat"] == 2
    send_input(manager, "KEY_KP5", 0)
    send_input(manager, "KEY_KP2", 1)
    assert manager.env["input"]["shortcut_repeat"] == 1


@pytest.mark.unit
def test_bare_key_tap_after_timeout_starts_new_sequence(monkeypatch):
    manager = create_input_manager()
    current_time = [1.0]
    monkeypatch.setattr(
        "fenrirscreenreader.core.inputManager.time.time",
        lambda: current_time[0],
    )

    send_input(manager, "KEY_KP5", 1)
    send_input(manager, "KEY_KP5", 0)
    current_time[0] = 2.0
    send_input(manager, "KEY_KP5", 1)

    assert manager.env["input"]["shortcut_repeat"] == 1


@pytest.mark.unit
def test_modifier_chord_taps_still_advance_shortcut_repeat(monkeypatch):
    manager = create_input_manager()
    monkeypatch.setattr(
        "fenrirscreenreader.core.inputManager.time.time", lambda: 1.0
    )

    send_input(manager, "KEY_FENRIR", 1)
    send_input(manager, "KEY_T", 1)
    assert manager.env["input"]["shortcut_repeat"] == 1
    send_input(manager, "KEY_T", 0)
    send_input(manager, "KEY_T", 1)
    assert manager.env["input"]["shortcut_repeat"] == 2


@pytest.mark.unit
def test_first_conventional_modifier_starts_deferred_prefix():
    manager = FenrirManager.__new__(FenrirManager)
    manager.modifierInput = False
    manager.modifier_prefix_input = False
    manager.singleKeyCommand = False
    manager.command = ""
    input_manager = Mock(
        is_key_press=Mock(return_value=True),
        curr_input_has_command_modifier=Mock(return_value=False),
        curr_input_is_modifier_prefix=Mock(return_value=True),
        get_curr_shortcut=Mock(return_value=str([1, ["KEY_CTRL"]])),
        get_command_for_shortcut=Mock(return_value=""),
    )
    manager.environment = {
        "input": {
            "key_forward": 0,
            "prev_input": [],
            "curr_input": ["KEY_CTRL"],
        },
        "runtime": {
            "InputManager": input_manager,
            "EventManager": Mock(put_to_event_queue=Mock()),
            "VmenuManager": Mock(get_active=Mock(return_value=False)),
            "DiffReviewManager": Mock(is_active=Mock(return_value=False)),
            "SpeechHistoryManager": Mock(is_active=Mock(return_value=False)),
        },
    }

    manager.detect_shortcut_command()

    assert manager.modifier_prefix_input is True


@pytest.mark.unit
def test_fenrir_shortcut_is_dispatched_when_ctrl_is_pressed_first():
    manager = FenrirManager.__new__(FenrirManager)
    manager.modifierInput = False
    manager.modifier_prefix_input = True
    manager.singleKeyCommand = False
    manager.command = ""

    event_manager = Mock(put_to_event_queue=Mock())
    input_manager = Mock(
        is_key_press=Mock(return_value=False),
        no_key_pressed=Mock(return_value=False),
        curr_input_has_command_modifier=Mock(return_value=True),
        get_curr_shortcut=Mock(
            side_effect=[
                str([1, ["KEY_CTRL", "KEY_FENRIR"]]),
                str([1, ["KEY_CTRL", "KEY_FENRIR", "KEY_S"]]),
            ]
        ),
        get_command_for_shortcut=Mock(side_effect=["", "SAVE_SETTINGS"]),
    )
    manager.environment = {
        "input": {
            "key_forward": 0,
            "prev_input": ["KEY_CTRL"],
            "curr_input": ["KEY_CTRL", "KEY_FENRIR"],
        },
        "runtime": {
            "InputManager": input_manager,
            "EventManager": event_manager,
            "VmenuManager": Mock(get_active=Mock(return_value=False)),
            "DiffReviewManager": Mock(is_active=Mock(return_value=False)),
            "SpeechHistoryManager": Mock(is_active=Mock(return_value=False)),
        },
    }

    manager.detect_shortcut_command()

    assert manager.modifierInput is True
    assert manager.modifier_prefix_input is False
    event_manager.put_to_event_queue.assert_not_called()

    manager.environment["input"]["prev_input"] = [
        "KEY_CTRL",
        "KEY_FENRIR",
    ]
    manager.environment["input"]["curr_input"] = [
        "KEY_CTRL",
        "KEY_FENRIR",
        "KEY_S",
    ]
    manager.detect_shortcut_command()

    event_manager.put_to_event_queue.assert_called_once_with(
        FenrirEventType.execute_command, "SAVE_SETTINGS"
    )


@pytest.mark.unit
def test_action_key_disarms_modifier_prefix():
    manager = FenrirManager.__new__(FenrirManager)
    manager.modifierInput = False
    manager.modifier_prefix_input = True
    manager.singleKeyCommand = False
    manager.command = ""
    input_manager = Mock(
        is_key_press=Mock(return_value=False),
        no_key_pressed=Mock(return_value=False),
        curr_input_has_command_modifier=Mock(return_value=False),
        curr_input_is_modifier_prefix=Mock(return_value=False),
        get_curr_shortcut=Mock(return_value=str([1, ["KEY_C", "KEY_CTRL"]])),
        get_command_for_shortcut=Mock(return_value=""),
    )
    manager.environment = {
        "input": {
            "key_forward": 0,
            "prev_input": ["KEY_CTRL"],
            "curr_input": ["KEY_C", "KEY_CTRL"],
        },
        "runtime": {
            "InputManager": input_manager,
            "EventManager": Mock(put_to_event_queue=Mock()),
            "VmenuManager": Mock(get_active=Mock(return_value=False)),
            "DiffReviewManager": Mock(is_active=Mock(return_value=False)),
            "SpeechHistoryManager": Mock(is_active=Mock(return_value=False)),
        },
    }

    manager.detect_shortcut_command()

    assert manager.modifier_prefix_input is False


@pytest.mark.unit
def test_modifier_prefix_is_not_forwarded_before_chord_is_known():
    manager, input_manager = create_handle_input_manager(False)

    manager.handle_input(
        {"data": {"event_name": "KEY_CTRL", "event_state": 1}}
    )

    input_manager.write_event_buffer.assert_not_called()
    input_manager.clear_event_buffer.assert_not_called()


@pytest.mark.unit
def test_modifier_prefix_is_forwarded_when_released_unused():
    manager, input_manager = create_handle_input_manager(True)

    manager.handle_input(
        {"data": {"event_name": "KEY_CTRL", "event_state": 0}}
    )

    input_manager.write_event_buffer.assert_called_once_with()
    input_manager.clear_last_deep_input.assert_not_called()
    assert manager.modifier_prefix_input is False
