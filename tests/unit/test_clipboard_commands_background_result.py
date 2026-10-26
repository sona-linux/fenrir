from unittest.mock import Mock

from fenrirscreenreader.commands.commands import export_clipboard_to_x
from fenrirscreenreader.commands.commands import import_clipboard_from_x


class FakeTaskManager:
    def __init__(self):
        self.callback = None
        self.function = None
        self.args = None

    def submit_task(self, function, callback, *args):
        self.function = function
        self.callback = callback
        self.args = args
        return 7

    def cancel_task(self, _task_id):
        pass


def test_clipboard_import_changes_history_only_after_result_event():
    task_manager = FakeTaskManager()
    memory_manager = Mock()
    environment = {
        "runtime": {
            "BackgroundTaskManager": task_manager,
            "MemoryManager": memory_manager,
            "OutputManager": Mock(),
            "SettingsManager": Mock(get_setting=Mock(return_value=":2")),
            "ClipboardSyncManager": Mock(),
        }
    }
    command = import_clipboard_from_x.command()
    command.initialize(environment)

    command.run()
    assert task_manager.args == (":2",)
    memory_manager.add_value_to_first_index.assert_not_called()

    task_manager.callback(
        {"task_id": 7, "succeeded": True, "value": "copied text"}
    )
    memory_manager.add_value_to_first_index.assert_called_once_with(
        "clipboardHistory", "copied text"
    )
    sync_manager = environment["runtime"]["ClipboardSyncManager"]
    sync_manager.mark_imported_from_x.assert_called_once_with("copied text")


def test_clipboard_export_updates_sync_state_only_after_result_event():
    task_manager = FakeTaskManager()
    memory_manager = Mock(
        is_index_list_empty=Mock(return_value=False),
        get_index_list_element=Mock(return_value="copied text"),
    )
    sync_manager = Mock()
    environment = {
        "runtime": {
            "BackgroundTaskManager": task_manager,
            "ClipboardSyncManager": sync_manager,
            "DebugManager": Mock(),
            "MemoryManager": memory_manager,
            "OutputManager": Mock(),
            "SettingsManager": Mock(get_setting=Mock(return_value=":2")),
        }
    }
    command = export_clipboard_to_x.command()
    command.initialize(environment)

    command.run()
    assert task_manager.args == ("copied text", ":2")
    sync_manager.mark_written_to_x.assert_not_called()

    task_manager.callback(
        {"task_id": 7, "succeeded": True, "value": True}
    )
    sync_manager.mark_written_to_x.assert_called_once_with("copied text")


def test_manual_clipboard_workers_use_configured_display(monkeypatch):
    read_text = Mock(return_value="text")
    write_text = Mock(return_value=True)
    monkeypatch.setattr(import_clipboard_from_x.x_clipboard, "read_text", read_text)
    monkeypatch.setattr(export_clipboard_to_x.x_clipboard, "write_text", write_text)

    assert import_clipboard_from_x.read_clipboard(":2") == "text"
    assert export_clipboard_to_x.write_clipboard("text", ":2") is True
    read_text.assert_called_once_with(":2", scan_displays=True)
    write_text.assert_called_once_with("text", ":2", scan_displays=True)
