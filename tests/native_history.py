#!/usr/bin/env python3
# Copyright (c) 2026 Storm Dragon
# SPDX-License-Identifier: GPL-3.0-or-later
"""Exercise real Bash history through Fenrir's private X11/PTY input path.

Run: xvfb-run -a env FENRIR_PRIVATE_X11=1 python3 -B tests/native_history.py
Captures SSIP requests; does not connect to live speech or the user's reader.
"""

import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import time

from native_terminal import KeyboardFixture, SpeechServer, wait_for


def main():
    if not os.environ.get("DISPLAY") or os.environ.get("FENRIR_PRIVATE_X11") != "1":
        raise SystemExit("Use xvfb-run -a env FENRIR_PRIVATE_X11=1 python3 -B tests/native_history.py")
    repository = Path(__file__).resolve().parents[1]
    fixture = str(repository / "tests/native_terminal.py")
    binary = os.environ.get("FENRIR_TEST_BINARY", str(repository / "fenrir"))
    with tempfile.TemporaryDirectory(prefix="fenrir-history-", dir="/tmp") as directory:
        root = Path(directory)
        (root / "home").mkdir()
        (root / "keyboard").mkdir()
        (root / "keyboard/custom.toml").write_bytes((repository / "config/keyboard/desktop.toml").read_bytes())
        (root / "settings.toml").write_text(
            'version=3\n[presentation.sound]\nenabled=false\n'
            '[presentation.progress]\nenabled=false\n'
            '[keyboard]\ncharacter_echo=false\nword_echo=false\n'
            '[reading]\npunctuation_level="none"\nspellcheck=false\n'
            f'[remote]\nsocket_file="{root / "remote.sock"}"\n')
        history = root / "history"
        history.write_text("/ooc hello person1\n/ooc hello person2\n")
        shell = root / "shell"
        shell.write_text(
            f'#!{sys.executable}\nimport os\n'
            f'os.environ.update(HISTFILE={str(history)!r}, HISTSIZE="100", '
            'HISTCONTROL="", HISTIGNORE="", PS1="Username@host:~$ ", '
            'INPUTRC="/dev/null", PROMPT_COMMAND="")\n'
            'os.execv("/bin/bash", ["bash", "--noprofile", "--norc", "-i"])\n')
        shell.chmod(0o700)
        server = SpeechServer(root / "speech.sock")
        keyboard = KeyboardFixture()
        environment = dict(os.environ, FENRIR_TEST_BINARY=binary, FENRIR_FIXTURE_DIR=str(root),
                           HOME=str(root / "home"), TMPDIR=str(root), LOGNAME="Username", USER="Username",
                           SPEECHD_ADDRESS="unix_socket:" + str(root / "speech.sock"), LC_ALL="C", LANGUAGE="C")
        terminal = subprocess.Popen(["xterm", "-geometry", "80x25", "-e", sys.executable,
                                     fixture, "--outer", str(root)], env=environment, cwd=root)
        try:
            wait_for(lambda: (root / "started").exists(), "reader startup")
            state = json.loads((root / "started").read_text())
            subprocess.run(["xdotool", "windowfocus", "--sync", state["window"]], check=True)
            wait_for(lambda: any("Username" in item for item in server.events), "initial Bash prompt")

            for chord, expected in [("Up", "hello person2"), ("Up", "hello person1"),
                                    ("Down", "hello person2"), ("Down", "blank")]:
                start = len(server.events)
                keyboard.key(chord)
                wait_for(lambda: any(expected in item for item in server.events[start:]),
                         f"history {chord}: {expected}; recent={server.events[-12:]}")
                time.sleep(0.1)  # Include any duplicate echo after the recall.
                utterances = [item for item in server.events[start:] if item != "CANCEL"]
                assert len(utterances) == 1, (chord, expected, utterances)
                assert "Username" not in utterances[0], utterances
                if expected != "blank":
                    assert "ooc hello person" in utterances[0], utterances
                print(f"PASS: Bash {chord} reads {expected!r} once without the prompt", flush=True)

            # Raw review still includes the prompt; it must not be mistaken
            # for a history key or use the stripped automatic presentation.
            start = len(server.events)
            keyboard.key("KP_Up")
            wait_for(lambda: any("Username" in item for item in server.events[start:]), "raw prompt review")
            keyboard.key("Insert+q")
            wait_for(lambda: (root / "finished").exists(), "reader shutdown")
            result = json.loads((root / "finished").read_text())
            assert result == {"status": 0, "restored": True, "flagsRestored": True}, result
            assert not server.errors, server.errors
        except BaseException:
            print("SSIP:", server.events[-25:], file=sys.stderr)
            for name in ("reader-errors", "timing.log"):
                if (root / name).exists():
                    print(name + ":", (root / name).read_text()[-6000:], file=sys.stderr)
            raise
        finally:
            terminal.terminate()
            try:
                terminal.wait(timeout=3)
            except subprocess.TimeoutExpired:
                terminal.kill()
                terminal.wait()
            keyboard.close()
            server.close()


if __name__ == "__main__":
    main()
