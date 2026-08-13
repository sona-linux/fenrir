import ast
from unittest.mock import Mock

import pytest

from fenrirscreenreader.core.commandManager import CommandManager
from fenrirscreenreader.core.helpManager import HelpManager


def create_help_manager(capture_succeeds=True):
    manager = HelpManager()
    bindings = {
        str([1, ["KEY_F1", "KEY_FENRIR"]]): "TOGGLE_TUTORIAL_MODE",
        str([1, ["KEY_FENRIR", "KEY_S"]]): "SPELL_CHECK",
        str([1, ["KEY_FENRIR", "KEY_W"]]): "READ_WORD",
        str([2, ["KEY_FENRIR", "KEY_W"]]): "READ_WORD",
        str([1, ["KEY_SCRIPT", "KEY_U"]]): (
            "MUSICPLAYER__-__KEY_U"
        ),
    }
    raw_bindings = {
        shortcut: ast.literal_eval(shortcut) for shortcut in bindings
    }
    command_manager = Mock()
    descriptions = {
        "SPELL_CHECK": "spell check",
        "READ_WORD": "read current word",
        "UNBOUND_ACTION": "an action without a shortcut",
        "MUSICPLAYER__-__KEY_U": "music player plugin",
    }
    command_manager.get_command_description.side_effect = (
        lambda command, section="commands": descriptions.get(command, "")
    )
    input_manager = Mock()
    input_manager.set_help_capture.return_value = capture_succeeds
    internal_command = Mock()
    internal_command.help_visible = False
    plugin_command = Mock()
    plugin_command.help_category = "plugins"
    manager.initialize(
        {
            "general": {"tutorialMode": False},
            "bindings": bindings.copy(),
            "rawBindings": {
                shortcut: [raw[0], raw[1].copy()]
                for shortcut, raw in raw_bindings.items()
            },
            "commands": {
                "commands": {
                    "READ_WORD": Mock(),
                    "SPELL_CHECK": Mock(),
                    "TOGGLE_TUTORIAL_MODE": Mock(),
                    "UNBOUND_ACTION": Mock(),
                    "00_INIT_COMMANDS": internal_command,
                    "MUSICPLAYER__-__KEY_U": plugin_command,
                }
            },
            "runtime": {
                "CommandManager": command_manager,
                "DebugManager": Mock(),
                "InputDriver": Mock(refresh_grabs=Mock()),
                "InputManager": input_manager,
                "VmenuManager": Mock(get_active=Mock(return_value=False)),
            },
        }
    )
    return manager, bindings, raw_bindings


@pytest.mark.unit
def test_help_lists_bound_actions_once_with_all_shortcuts():
    manager, _bindings, raw_bindings = create_help_manager()

    manager.set_tutorial_mode(True)

    active_text = " ".join(manager.help_lists["active"])
    assert active_text.count("read word") == 1
    assert "fenrir, w" in active_text
    assert "2 times fenrir, w" in active_text
    assert "unbound action" not in active_text
    assert "musicplayer" not in active_text
    assert "00 init commands" not in active_text
    assert all(
        "00 init commands" not in entry
        for entry in manager.help_lists["unbound"]
    )
    assert manager.help_lists["unbound"] == [
        "unbound action, Shortcuts unbound, Description an action without a shortcut"
    ]
    assert manager.help_lists["plugins"] == [
        "musicplayer, Shortcuts script, u, Description music player plugin"
    ]
    assert raw_bindings[str([1, ["KEY_FENRIR", "KEY_S"]])] == [
        1,
        ["KEY_FENRIR", "KEY_S"],
    ]


@pytest.mark.unit
def test_help_navigation_defaults_to_active_and_starts_before_first_item():
    manager, _bindings, _raw_bindings = create_help_manager()
    manager.set_tutorial_mode(True)

    assert manager.get_help_section_name() == "Active actions"
    assert manager.get_help_for_current_index() == "Active actions"

    manager.next_index()
    assert manager.get_help_for_current_index() == manager.help_lists["active"][0]

    assert manager.select_help_section("unbound") == "Unbound actions"
    assert manager.get_help_for_current_index() == "Unbound actions"
    manager.prev_index()
    assert manager.get_help_for_current_index() == manager.help_lists["unbound"][-1]

    assert manager.next_help_section() == "Plugins"
    assert manager.next_help_section() == "Active actions"
    assert manager.prev_help_section() == "Plugins"


@pytest.mark.unit
def test_help_installs_and_restores_modal_bindings_exactly():
    manager, bindings, raw_bindings = create_help_manager()

    manager.set_tutorial_mode(True)

    assert (
        manager.env["bindings"][str([1, ["KEY_LEFT"]])]
        == "PREV_HELP_SECTION"
    )
    assert (
        manager.env["bindings"][str([1, ["KEY_RIGHT"]])]
        == "NEXT_HELP_SECTION"
    )
    assert manager.env["bindings"][str([1, ["KEY_ESC"]])] == "TOGGLE_TUTORIAL_MODE"
    assert manager.env["rawBindings"][str([1, ["KEY_RIGHT"]])] == [
        1,
        ["KEY_RIGHT"],
    ]
    manager.env["runtime"]["InputManager"].set_help_capture.assert_called_once_with(
        True
    )

    manager.set_tutorial_mode(False)

    assert manager.env["bindings"] == bindings
    assert manager.env["rawBindings"] == raw_bindings
    manager.env["runtime"]["InputManager"].set_help_capture.assert_called_with(
        False
    )


@pytest.mark.unit
def test_help_records_degraded_capture_without_refusing_mode():
    manager, _bindings, _raw_bindings = create_help_manager(
        capture_succeeds=False
    )

    manager.set_tutorial_mode(True)

    assert manager.is_tutorial_mode() is True
    assert manager.is_capture_degraded() is True


@pytest.mark.unit
def test_help_does_not_claim_exit_when_capture_release_fails():
    manager, bindings, raw_bindings = create_help_manager()
    manager.set_tutorial_mode(True)
    manager.env["runtime"]["InputManager"].set_help_capture.return_value = False

    assert manager.set_tutorial_mode(False) is False

    assert manager.is_tutorial_mode() is True
    assert manager.env["bindings"] != bindings
    assert manager.env["rawBindings"] != raw_bindings


@pytest.mark.unit
def test_command_description_is_presented_on_ignored_screen_in_help():
    command_manager = CommandManager()
    output_manager = Mock()
    command_manager.env = {
        "runtime": {
            "ScreenManager": Mock(
                is_ignored_screen=Mock(return_value=True)
            ),
            "HelpManager": Mock(
                is_tutorial_mode=Mock(return_value=True)
            ),
            "DebugManager": Mock(),
            "OutputManager": output_manager,
        }
    }
    command_manager.command_exists = Mock(return_value=True)
    command_manager.get_command_description = Mock(
        return_value="spell check"
    )

    command_manager.execute_command("SPELL_CHECK", "commands")

    output_manager.present_text.assert_called_once_with(
        "spell check", interrupt=False
    )
