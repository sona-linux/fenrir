from unittest.mock import Mock

from fenrirscreenreader.core.speechDiscoveryManager import (
    SpeechDiscoveryManager,
    query_speechd_voices,
)


class FakeBackgroundTaskManager:
    def __init__(self):
        self.tasks = []

    def submit_task(self, function, callback, *args, **kwargs):
        task_id = len(self.tasks) + 1
        self.tasks.append((task_id, function, callback, args, kwargs))
        return task_id

    def cancel_task(self, task_id):
        pass

    def complete(self, task_id, value=None, error=""):
        _, _function, callback, _args, _kwargs = self.tasks[task_id - 1]
        callback(
            {
                "task_id": task_id,
                "succeeded": not error,
                "value": value,
                "error": error,
            }
        )


def create_manager():
    task_manager = FakeBackgroundTaskManager()
    manager = SpeechDiscoveryManager()
    manager.initialize(
        {
            "runtime": {
                "BackgroundTaskManager": task_manager,
                "DebugManager": Mock(),
            }
        }
    )
    return manager, task_manager


def test_module_requests_share_one_worker_and_cache_main_thread_result():
    manager, task_manager = create_manager()
    first_callback = Mock()
    second_callback = Mock()

    first_task_id = manager.request_modules(first_callback)
    second_task_id = manager.request_modules(second_callback)

    assert first_task_id == second_task_id
    assert len(task_manager.tasks) == 1

    task_manager.complete(first_task_id, ["rhvoice", "espeak-ng"])

    first_callback.assert_called_once_with(["rhvoice", "espeak-ng"], "")
    second_callback.assert_called_once_with(["rhvoice", "espeak-ng"], "")

    cached_callback = Mock()
    assert manager.request_modules(cached_callback) is None
    cached_callback.assert_called_once_with(["rhvoice", "espeak-ng"], "")
    assert len(task_manager.tasks) == 1


def test_voice_requests_are_deduplicated_per_module():
    manager, task_manager = create_manager()
    rhvoice_callback = Mock()
    repeated_callback = Mock()
    espeak_callback = Mock()

    rhvoice_task = manager.request_voices("rhvoice", rhvoice_callback)
    repeated_task = manager.request_voices("rhvoice", repeated_callback)
    espeak_task = manager.request_voices("espeak-ng", espeak_callback)

    assert rhvoice_task == repeated_task
    assert espeak_task != rhvoice_task
    assert len(task_manager.tasks) == 2

    task_manager.complete(rhvoice_task, ["alan", "slt"])
    rhvoice_callback.assert_called_once_with("rhvoice", ["alan", "slt"], "")
    repeated_callback.assert_called_once_with(
        "rhvoice", ["alan", "slt"], ""
    )
    espeak_callback.assert_not_called()


def test_failing_discovery_callback_does_not_hide_result_from_others():
    manager, task_manager = create_manager()
    failing_callback = Mock(side_effect=RuntimeError("consumer failed"))
    second_callback = Mock()

    task_id = manager.request_modules(failing_callback)
    manager.request_modules(second_callback)
    task_manager.complete(task_id, ["rhvoice"])

    failing_callback.assert_called_once_with(["rhvoice"], "")
    second_callback.assert_called_once_with(["rhvoice"], "")
    manager.env["runtime"]["DebugManager"].write_debug_out.assert_called_once()


def test_voice_query_preserves_multiword_synthesis_voice_names(monkeypatch):
    voice_list = (
        "                     NAME                 LANGUAGE                  VARIANT\n"
        "             Perfect Paul                    en-US                     none\n"
        "                  Big Bob                    en-US                     none\n"
    )
    monkeypatch.setattr(
        "fenrirscreenreader.core.speechDiscoveryManager.subprocess.run",
        Mock(return_value=Mock(returncode=0, stdout=voice_list, stderr="")),
    )

    assert query_speechd_voices("doubletalk") == ["Perfect Paul", "Big Bob"]
