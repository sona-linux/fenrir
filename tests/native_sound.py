#!/usr/bin/env python3
"""Private X11 sound settings/startup checks; ALSA null never plays audio."""

import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import tomllib

from native_terminal import KeyboardFixture, SpeechServer, wait_for


def main():
    if not os.environ.get("DISPLAY") or os.environ.get("FENRIR_PRIVATE_X11") != "1":
        raise SystemExit("Use xvfb-run -a env FENRIR_PRIVATE_X11=1 python3 tests/native_sound.py")
    repository = Path(__file__).resolve().parents[1]
    fixture = str(repository / "tests/native_terminal.py")
    binary = os.environ.get("FENRIR_TEST_BINARY", str(repository / "fenrir"))
    with tempfile.TemporaryDirectory(prefix="fenrir-sound-", dir="/tmp") as directory:
        suiteRoot = Path(directory)
        keyboard = KeyboardFixture()
        try:
            for layout in ("desktop", "laptop"):
                for scenario in ("bundled", "pack", "missing-pack", "missing-device"):
                    root = suiteRoot / (layout + "-" + scenario)
                    root.mkdir()
                    (root / "home").mkdir()
                    (root / "keyboard").mkdir()
                    layoutName = "laptop.toml" if layout == "laptop" else "custom.toml"
                    (root / "keyboard" / layoutName).write_bytes((repository / "config/keyboard" / (layout + ".toml")).read_bytes())
                    if layout == "laptop":
                        (root / "mode").write_text("laptop")
                    shell = root / "shell"
                    shell.write_text(f'#!{sys.executable}\nimport runpy, sys\nsys.argv = [{fixture!r}, "--fixture-shell"]\nrunpy.run_path({fixture!r}, run_name="__main__")\n')
                    shell.chmod(0o700)
                    packRoot = root / "home/.local/stormux/fenrir/sounds"
                    pack = packRoot / "fixture-pack"
                    pack.mkdir(parents=True)
                    # An intentionally partial pack: blank falls back to speech.
                    (pack / "soundicons.toml").write_text("[icons]\nready='ready.wav'\nblank='missing.wav'\n")
                    (pack / "ready.wav").write_bytes((repository / "config/sound/default/ScreenReaderOn.wav").read_bytes())
                    theme = "default" if scenario == "bundled" else ("unavailable-fixture-pack" if scenario == "missing-pack" else "fixture-pack")
                    device = "fenrir-nonexistent-fixture" if scenario == "missing-device" else "null"
                    settings = root / "settings.toml"
                    settings.write_text('version=3\n[presentation.sound]\nenabled=true\ndriver="alsa"\n'
                                        f'device="{device}"\ntheme="{theme}"\nvolume=0.7\n'
                                        '[reading]\npunctuation_level="none"\nspellcheck=false\n'
                                        f'[remote]\nsocket_file="{root / "remote.sock"}"\n')
                    server = SpeechServer(root / "speech.sock")
                    environment = dict(os.environ, FENRIR_TEST_BINARY=binary, FENRIR_FIXTURE_DIR=str(root),
                                       HOME=str(root / "home"), TMPDIR=str(root), LOGNAME="Username", USER="Username",
                                       SPEECHD_ADDRESS="unix_socket:" + str(root / "speech.sock"),
                                       PULSE_SERVER="unix:" + str(root / "unused-pulse.sock"))
                    terminal = subprocess.Popen(["xterm", "-geometry", "80x25", "-e", sys.executable, fixture, "--outer", str(root)], env=environment, cwd=root)

                    def spoken(text, start=0):
                        wait_for(lambda: any(text in item for item in server.events[start:]),
                                 f"{layout}/{scenario}: {text!r}; recent={server.events[-8:]}")

                    def focus_control(label):
                        for _ in range(64):
                            before = len(server.events)
                            keyboard.key("Tab")
                            text = wait_for(lambda: next((item for item in reversed(server.events[before:]) if item != "CANCEL"), None), "next form control")
                            if label in text:
                                return
                        raise AssertionError("Form control missing: " + label)

                    try:
                        wait_for(lambda: (root / "started").exists(), "reader startup")
                        state = json.loads((root / "started").read_text())
                        subprocess.run(["xdotool", "windowfocus", "--sync", state["window"]], check=True)
                        spoken("prompt")
                        before = len(server.events)
                        keyboard.key("Insert+f")
                        spoken("Fenrir Menu", before)
                        focus_control("Select sound theme combo box " + theme)
                        if scenario != "bundled":
                            before = len(server.events)
                            keyboard.key("Home")
                            spoken("default", before)
                        focus_control("OK button")
                        before = len(server.events)
                        keyboard.key("Return")
                        spoken("Fenrir Menu closed", before)
                        saved = tomllib.loads(settings.read_text())["presentation"]["sound"]
                        assert saved["driver"] == "alsa" and saved["theme"] == "default" and saved["device"] == device, saved
                        before = len(server.events)
                        keyboard.key("Insert+i" if layout == "laptop" else "KP_Up")
                        spoken("prompt", before)
                        assert not (root / "input").exists() or not (root / "input").read_bytes(), "form/review keys leaked to PTY"
                        keyboard.key("a")
                        wait_for(lambda: (root / "input").read_bytes() == b"a", "typing after sound settings")
                        keyboard.key("Insert+q")
                        wait_for(lambda: (root / "finished").exists(), "reader shutdown")
                        result = json.loads((root / "finished").read_text())
                        assert result == {"status": 0, "restored": True, "flagsRestored": True}, result
                        errors = (root / "reader-errors").read_text() + (root / "timing.log").read_text()
                        if scenario == "bundled":
                            assert "sound unavailable or incomplete" not in errors, errors
                        else:
                            assert "sound unavailable or incomplete" in errors, errors
                        assert 'SET SELF CLIENT_NAME "fenrir:fenrir:main"' in server.settings, server.settings
                        assert 'SET SELF CLIENT_NAME "fenrir:fenrir:control"' in server.settings, server.settings
                        assert not server.errors, server.errors
                        print(f"PASS: {layout}/{scenario}: audio loading, theme selection/save, review, typing and clean shutdown", flush=True)
                    finally:
                        terminal.terminate()
                        try:
                            terminal.wait(timeout=3)
                        except subprocess.TimeoutExpired:
                            terminal.kill()
                            terminal.wait()
                        server.close()
        finally:
            keyboard.close()


if __name__ == "__main__":
    main()
