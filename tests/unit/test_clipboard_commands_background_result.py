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
        }
    }
    command = import_clipboard_from_x.command()
    command.initialize(environment)

    command.run()
    memory_manager.add_value_to_first_index.assert_not_called()

    task_manager.callback(
        {"task_id": 7, "succeeded": True, "value": "copied text"}
    )
    memory_manager.add_value_to_first_index.assert_called_once_with(
        "clipboardHistory", "copied text"
    )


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
        }
    }
    command = export_clipboard_to_x.command()
    command.initialize(environment)

    command.run()
    sync_manager.mark_written_to_x.assert_not_called()

    task_manager.callback(
        {"task_id": 7, "succeeded": True, "value": True}
    )
    sync_manager.mark_written_to_x.assert_called_once_with("copied text")
