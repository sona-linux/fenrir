#!/usr/bin/env python3
"""Private-X11 PTY acceptance fixture; never connects to live speech/input.

Run with: xvfb-run -a env FENRIR_PRIVATE_X11=1 python3 tests/native_terminal.py
This verifies protocol output and XTest input, not audible speech or Cthulhu.
"""

import fcntl
import ctypes
import json
import os
from pathlib import Path
import signal
import socket
import struct
import subprocess
import sys
import tempfile
import termios
import threading
import time
import tomllib
import tty


def wait_for(predicate, label, timeout=8):
    deadline = time.monotonic() + timeout
    while time.monotonic() < deadline:
        result = predicate()
        if result:
            return result
        time.sleep(0.02)
    raise AssertionError("Timed out: " + label)


def fixture_shell():
    root = Path(os.environ["FENRIR_FIXTURE_DIR"])
    tty.setraw(0)

    def record_size(*_):
        rows, cols, _, _ = struct.unpack("HHHH", fcntl.ioctl(0, termios.TIOCGWINSZ, bytes(8)))
        (root / "size").write_text(f"{rows} {cols}")

    signal.signal(signal.SIGWINCH, record_size)
    # Inject application output without an X keypress restoring speech first.
    def emit_output(*_):
        os.write(1, (root / "prompt-output").read_bytes())

    signal.signal(signal.SIGUSR1, emit_output)
    (root / "shell-pid").write_text(str(os.getpid()))
    record_size()
    mode = (root / "mode").read_text() if (root / "mode").exists() else "fixture"
    regionText = b"compose"
    if mode == "table":
        os.write(1, b"\x1b[2J\x1b[HName | Subject\r\nSender | Hello world\r\nOther | Next subject\x1b[1;1H")
    elif mode.startswith("spellcheck"):
        os.write(1, b"\x1b[2J\x1b[Hhelo\r\nprompt> ")
    elif mode in ("attributes", "attributes-laptop"):
        os.write(1, b"\x1b[2J\x1b[Hroot\r\n\x1b[1;4;5;31;44mstyled\r\npeer\x1b[0m\r\nplain\x1b[1;1H")
    elif mode in ("indentation", "indentation-laptop"):
        os.write(1, b"\x1b[2J\x1b[Hroot\r\n    child\r\n    peer\r\n\r\n        deeper\r\nroot again\x1b[1;1H")
    elif mode in ("regions", "regions-laptop"):
        os.write(1, b"\x1b[2J\x1b[Hcompose\r\nruler eight\x1b[1;8H")
    else:
        os.write(1, b"\x1b[2J\x1b[Halpha\r\nbravo\r\ncharlie\r\nprompt> ")
    with (root / "input").open("ab", buffering=0) as record:
        while True:
            data = os.read(0, 4096)
            if not data:
                return
            record.write(data)
            if b"\x04" in data:
                return
            if b"\x01" in data:
                os.write(1, b"\x1b[?1049h\x1b[2J\x1b[Heditor")
            elif b"\x02" in data:
                os.write(1, b"\x1b[?1049l")
            elif b"\x05" in data:
                os.write(1, b"\x1b[6n")
            elif b"\x06" in data:
                (root / "flood-ready").write_text("ready")
                wait_for(lambda: (root / "flood-release").exists(), "flood release")
                remaining = b"flood-line\r\n" * 32768
                while remaining:
                    remaining = remaining[os.write(1, remaining):]
                (root / "flood-done").write_text("done")
            elif b"\x07" in data:
                os.write(1, b"\r\nprogram-output\r\n")
            elif mode in ("regions", "regions-laptop"):
                regionText += data
                os.write(1, b"\x1b[1;1H" + regionText + b"\x1b[2;1H\x1b[2Kruler nine" +
                         f"\x1b[1;{len(regionText) + 1}H".encode())
            else:
                os.write(1, data)


def outer_terminal():
    root = Path(sys.argv[2])
    mode = (root / "mode").read_text() if (root / "mode").exists() else "fixture"
    os.environ["SHELL"] = {"shell": "/bin/sh", "failure": str(root / "missing-shell")}.get(mode, str(root / "shell"))
    os.environ["PS1"] = "fixture> "
    original = termios.tcgetattr(0)
    flags = fcntl.fcntl(0, fcntl.F_GETFL)
    binary = os.environ.get("FENRIR_TEST_BINARY", str(Path(__file__).resolve().parents[1] / "fenrir"))
    layout = root / "keyboard" / ("laptop.toml" if mode in ("laptop", "indentation-laptop", "attributes-laptop", "spellcheck-laptop", "spellcheck-no-enchant-laptop", "regions-laptop") else "custom.toml")
    if mode.startswith("spellcheck"):
        os.environ["LC_ALL"] = "zz_ZZ.UTF-8" if mode == "spellcheck-missing" else "en_US.UTF-8"
    childEnvironment = dict(os.environ)
    if mode.startswith("spellcheck-no-enchant"):
        childEnvironment["LD_PRELOAD"] = str(root / "no-enchant.so")
        childEnvironment["FENRIR_TEST_ENCHANT_LIBRARY"] = str(root / "incomplete-enchant.so") if mode.endswith("incomplete") else ""
    with (root / "reader-errors").open("w") as errors:
        child = subprocess.Popen([binary, "--punctuation-profile", str(Path(__file__).resolve().parents[1] / "config/punctuation/default.toml"), "-x", "--config", str(root / "settings.toml"),
                                  "--keyboard-layout", str(layout),
                                  "--debug-file", str(root / "timing.log")], stderr=errors, env=childEnvironment)
    (root / "started").write_text(json.dumps({"pid": child.pid, "window": os.environ["WINDOWID"]}))
    status = child.wait(timeout=float(os.environ.get("FENRIR_TEST_READER_TIMEOUT", "30")))
    (root / "finished").write_text(json.dumps({
        "status": status,
        "restored": termios.tcgetattr(0) == original,
        "flagsRestored": fcntl.fcntl(0, fcntl.F_GETFL) == flags,
    }))
    # Remain mapped so the parent can check passive-grab cleanup.
    time.sleep(10)


class SpeechServer:
    def __init__(self, path):
        self.events = []
        self.settings = []
        self.errors = []
        self.connections = []
        self.listener = socket.socket(socket.AF_UNIX)
        self.listener.bind(str(path))
        self.listener.listen()
        self.stopped = False
        self.worker = threading.Thread(target=self.accept, daemon=True)
        self.worker.start()

    def accept(self):
        while not self.stopped:
            try:
                conn, _ = self.listener.accept()
            except OSError:
                return
            self.connections.append(conn)
            threading.Thread(target=self.serve, args=(conn,), daemon=True).start()

    def serve(self, conn):
        try:
            reader = conn.makefile("rb")
            for data in reader:
                line = data.decode().rstrip("\r\n")
                if line == "LIST OUTPUT_MODULES":
                    reply = b"200-fixture-module\r\n200-other-module\r\n200 OK\r\n"
                elif line == "LIST SYNTHESIS_VOICES":
                    reply = b"249-Base Voice\ten-US\tnone\r\n249-Base Voice+Variant\ten-US\tVariant\r\n249-German\tde\tnone\r\n249 OK\r\n"
                elif line == "HISTORY GET CLIENT_ID":
                    reply = b"245-41\r\n245 OK CLIENT ID SENT\r\n"
                elif line == "SPEAK":
                    conn.sendall(b"230 OK\r\n")
                    lines = []
                    for data in reader:
                        text = data.decode().rstrip("\r\n")
                        if text == ".":
                            break
                        lines.append(text[1:] if text.startswith("..") else text)
                    self.events.append("\n".join(lines))
                    reply = b"225-1\r\n225 OK\r\n"
                elif line.startswith("CHAR "):
                    self.events.append(line[5:])
                    reply = b"200 OK\r\n"
                elif line.startswith("CANCEL "):
                    assert line == "CANCEL 41", line
                    self.events.append("CANCEL")
                    reply = b"200 OK\r\n"
                elif line.startswith("SET "):
                    self.settings.append(line)
                    reply = b"200 OK\r\n"
                else:
                    raise AssertionError("Unexpected SSIP: " + line)
                conn.sendall(reply)
        except (OSError, ValueError):
            return
        except BaseException as error:
            self.errors.append(str(error))

    def close(self):
        self.stopped = True
        self.listener.close()
        for conn in self.connections:
            try:
                conn.shutdown(socket.SHUT_RDWR)
            except OSError:
                pass
            conn.close()


class KeyboardFixture:
    """Send physical keycodes, without xdotool's implicit NumLock changes."""
    def __init__(self):
        self.x11 = ctypes.CDLL("libX11.so.6")
        self.xtest = ctypes.CDLL("libXtst.so.6")
        self.x11.XOpenDisplay.restype = ctypes.c_void_p
        self.x11.XOpenDisplay.argtypes = [ctypes.c_char_p]
        self.display = self.x11.XOpenDisplay(None)
        self.x11.XStringToKeysym.restype = ctypes.c_ulong
        self.x11.XStringToKeysym.argtypes = [ctypes.c_char_p]
        self.x11.XKeysymToKeycode.restype = ctypes.c_uint
        self.x11.XKeysymToKeycode.argtypes = [ctypes.c_void_p, ctypes.c_ulong]
        self.x11.XSync.argtypes = [ctypes.c_void_p, ctypes.c_int]
        self.x11.XCloseDisplay.argtypes = [ctypes.c_void_p]
        self.x11.XDefaultRootWindow.argtypes = [ctypes.c_void_p]
        self.x11.XDefaultRootWindow.restype = ctypes.c_ulong
        self.xtest.XTestFakeKeyEvent.argtypes = [ctypes.c_void_p, ctypes.c_uint, ctypes.c_int, ctypes.c_ulong]

    def event(self, name, down):
        name = {"ctrl": "Control_L"}.get(name, name)
        symbol = self.x11.XStringToKeysym(name.encode())
        code = self.x11.XKeysymToKeycode(self.display, symbol)
        assert code, name
        self.xtest.XTestFakeKeyEvent(self.display, code, down, 0)
        self.x11.XSync(self.display, 0)
        time.sleep(0.015)

    def key(self, *names):
        for chord in names:
            keys = chord.split("+")
            for name in keys:
                self.event(name, True)
            for name in reversed(keys):
                self.event(name, False)

    def grab_key(self, window, name):
        self.x11.XGrabKey.argtypes = [ctypes.c_void_p, ctypes.c_int, ctypes.c_uint, ctypes.c_ulong, ctypes.c_int, ctypes.c_int, ctypes.c_int]
        symbol = self.x11.XStringToKeysym(name.encode())
        code = self.x11.XKeysymToKeycode(self.display, symbol)
        self.x11.XGrabKey(self.display, code, 1 << 15, int(window), False, 1, 1)
        self.x11.XSync(self.display, 0)

    def ungrab_key(self, window, name):
        self.x11.XUngrabKey.argtypes = [ctypes.c_void_p, ctypes.c_int, ctypes.c_uint, ctypes.c_ulong]
        symbol = self.x11.XStringToKeysym(name.encode())
        code = self.x11.XKeysymToKeycode(self.display, symbol)
        self.x11.XUngrabKey(self.display, code, 1 << 15, int(window))
        self.x11.XSync(self.display, 0)

    def transient_focus(self, count):
        # Another client can destroy its focused window while Fenrir walks
        # that window's parent chain. Use real X requests to exercise the race.
        xlib = self.x11
        xlib.XDefaultRootWindow.argtypes = [ctypes.c_void_p]
        xlib.XDefaultRootWindow.restype = ctypes.c_ulong
        xlib.XCreateSimpleWindow.argtypes = [ctypes.c_void_p, ctypes.c_ulong, ctypes.c_int, ctypes.c_int,
                                            ctypes.c_uint, ctypes.c_uint, ctypes.c_uint, ctypes.c_ulong, ctypes.c_ulong]
        xlib.XCreateSimpleWindow.restype = ctypes.c_ulong
        xlib.XMapWindow.argtypes = [ctypes.c_void_p, ctypes.c_ulong]
        xlib.XSetInputFocus.argtypes = [ctypes.c_void_p, ctypes.c_ulong, ctypes.c_int, ctypes.c_ulong]
        xlib.XDestroyWindow.argtypes = [ctypes.c_void_p, ctypes.c_ulong]
        xlib.XFlush.argtypes = [ctypes.c_void_p]
        rootWindow = xlib.XDefaultRootWindow(self.display)
        for _ in range(count):
            window = xlib.XCreateSimpleWindow(self.display, rootWindow, 0, 0, 40, 40, 0, 0, 0)
            xlib.XMapWindow(self.display, window)
            xlib.XSetInputFocus(self.display, window, 1, 0)
            xlib.XFlush(self.display)
            time.sleep(0.0002)
            xlib.XDestroyWindow(self.display, window)
            xlib.XFlush(self.display)
        xlib.XSync(self.display, 0)

    def close(self):
        self.x11.XCloseDisplay(self.display)

    def grab_keyboard(self, window):
        self.x11.XGrabKeyboard.argtypes = [ctypes.c_void_p, ctypes.c_ulong, ctypes.c_int,
                                          ctypes.c_int, ctypes.c_int, ctypes.c_ulong]
        result = self.x11.XGrabKeyboard(self.display, int(window), False, 1, 1, 0)
        assert result == 0, result

    def release_keyboard(self):
        self.x11.XUngrabKeyboard.argtypes = [ctypes.c_void_p, ctypes.c_ulong]
        self.x11.XUngrabKeyboard(self.display, 0)
        self.x11.XSync(self.display, 0)

    def advance_grab_time(self, window):
        self.grab_keyboard(window)
        self.release_keyboard()

    def send_observed_key(self, window, name, down):
        # Deliver an already queued key while another client owns the keyboard.
        # XTest cannot create that ordering: its input goes to the new owner.
        class KeyEvent(ctypes.Structure):
            _fields_ = [("type", ctypes.c_int), ("serial", ctypes.c_ulong),
                        ("send_event", ctypes.c_int), ("display", ctypes.c_void_p),
                        ("window", ctypes.c_ulong), ("root", ctypes.c_ulong),
                        ("subwindow", ctypes.c_ulong), ("time", ctypes.c_ulong),
                        ("x", ctypes.c_int), ("y", ctypes.c_int),
                        ("x_root", ctypes.c_int), ("y_root", ctypes.c_int),
                        ("state", ctypes.c_uint), ("keycode", ctypes.c_uint),
                        ("same_screen", ctypes.c_int)]
        event = (ctypes.c_long * 24)()
        keyEvent = ctypes.cast(event, ctypes.POINTER(KeyEvent)).contents
        keyEvent.type = 2 if down else 3
        keyEvent.display, keyEvent.window = self.display, int(window)
        keyEvent.root = self.x11.XDefaultRootWindow(self.display)
        keyEvent.keycode = self.x11.XKeysymToKeycode(self.display, self.x11.XStringToKeysym(name.encode()))
        keyEvent.same_screen = True
        self.x11.XSendEvent.argtypes = [ctypes.c_void_p, ctypes.c_ulong, ctypes.c_int,
                                      ctypes.c_long, ctypes.c_void_p]
        assert self.x11.XSendEvent(self.display, int(window), False, 1 if down else 2, event)
        self.x11.XSync(self.display, 0)


def main():
    if not os.environ.get("DISPLAY") or os.environ.get("FENRIR_PRIVATE_X11") != "1":
        raise SystemExit("Use a private display: xvfb-run -a env FENRIR_PRIVATE_X11=1 python3 tests/native_terminal.py")
    script = str(Path(__file__).resolve())
    binary = os.environ.get("FENRIR_TEST_BINARY", str(Path(script).parents[1] / "fenrir"))
    cliVersion = subprocess.check_output([binary, "--version"], text=True).strip().removeprefix("fenrir ")
    with tempfile.TemporaryDirectory(prefix="fenrir-x11-", dir="/tmp") as directory:
        root = Path(directory)
        keyboardDir = root / "keyboard"
        keyboardDir.mkdir()
        sourceKeyboardDir = Path(__file__).resolve().parents[1] / "config/keyboard"
        (keyboardDir / "custom.toml").write_text(
            (sourceKeyboardDir / "desktop.toml").read_text().replace(
                'keys = ["FENRIR", "F"]', 'keys = ["FENRIR", "G"]', 1))
        (keyboardDir / "laptop.toml").write_bytes((sourceKeyboardDir / "laptop.toml").read_bytes())
        multiPressBindings = ('\n[[bindings]]\nname="Multi-press trial"\n'
                              'keys=["FENRIR","F1"]\ncommand="time"\n'
                              'double_command="date"\ntriple_command="current_quick_menu_entry"\n'
                              '\n[[bindings]]\nname="Physical brace"\n'
                              'keys=["FENRIR","RIGHTBRACE"]\ncommand="current_quick_menu_value"\n'
                              '\n[[bindings]]\nname="Bare minus"\n'
                              'keys=["KPMINUS"]\ncommand="current_quick_menu_value"\n'
                              '\n[[bindings]]\nname="Bare divide"\n'
                              'keys=["KPSLASH"]\ncommand="current_quick_menu_value"\n')
        for layoutPath in keyboardDir.iterdir():
            # This fixture intentionally remaps F1 for the multi-press trial.
            tutorialAlias = '\n[[bindings]]\nname = "Tutorial"\nkeys = ["FENRIR", "F1"]\ncommand = "help"\n'
            layoutPath.write_text(layoutPath.read_text().replace(tutorialAlias, "").replace(
                '\n[[bindings]]\nname = "Attributes"\nkeys = ["KPMINUS"]\ncommand = "attribute_cursor"\n', '\n[[bindings]]\nname = "Attributes"\nkeys = ["FENRIR", "SHIFT", "A"]\ncommand = "attribute_cursor"\n') + multiPressBindings)
        if os.environ.get("FENRIR_CAPS_TEST_ONLY") == "1" or os.environ.get("FENRIR_MODIFIERS_TEST_ONLY") == "1":
            (root / "mode").write_text("laptop")
        server = SpeechServer(root / "speech.sock")
        (root / "settings.toml").write_text(
            'version=3\n[presentation.sound]\nenabled=false\n'
            '[presentation.speech]\nrate=80\n'
            '[presentation.time_and_date]\ntime_format="24-hour-words"\ndate_format="numbers-ymd"\n'
            '[screen]\nignored_vts=[1,7,8,10,63]\n'
            f'[remote]\nsocket_file="{root / "remote.sock"}"\n'
            f'[general]\nscript_path="{root / "scripts"}"\n'
        )
        (root / "scripts").mkdir()
        (root / "home").mkdir()
        if os.environ.get("FENRIR_MODIFIERS_TEST_ONLY") == "1":
            modifierScript = root / "scripts/modifiertest__-__KEY_Z.sh"
            modifierScript.write_text("#!/bin/sh\necho script modifier works\n")
            modifierScript.chmod(0o700)
        controller = root / "scripts/musicplayer__-__KEY_SHIFT__+__KEY_U.sh"
        controller.write_text('#!/bin/sh\necho "$1"\n')
        controller.chmod(0o700)
        (root / "scripts/musicplayer__-__KEY_X.sh").symlink_to(controller.name)
        hanging = root / "scripts/hang__-__KEY_H.sh"
        hanging.write_text('#!/bin/sh\nsleep 30\n')
        hanging.chmod(0o700)
        selfvoice = root / "scripts/selfvoice__-__KEY_V.py"
        selfvoice.write_text(
            f'#!{sys.executable}\nimport os, socket\n'
            'connection = socket.socket(socket.AF_UNIX)\n'
            'connection.connect(os.environ["FENRIR_FIXTURE_DIR"] + "/remote.sock")\n'
            'connection.sendall(b"command say legacy-self-voice\\n")\n'
            'connection.shutdown(socket.SHUT_WR)\n'
            'connection.recv(1024)\nconnection.close()\n'
        )
        selfvoice.chmod(0o700)
        subprocess.run(["xmodmap", "-e", "keycode 135 = Multi_key"], check=True)
        shell = root / "shell"
        shell.write_text(f'#!{sys.executable}\nimport runpy, sys\nsys.argv = [{script!r}, "--fixture-shell"]\nrunpy.run_path({script!r}, run_name="__main__")\n')
        shell.chmod(0o700)
        environment = dict(os.environ, SHELL=str(shell), FENRIR_FIXTURE_DIR=str(root),
                               HOME=str(root / "home"), TMPDIR=str(root), LOGNAME="Username", USER="Username",
                               SPEECHD_ADDRESS="unix_socket:" + str(root / "speech.sock"))
        processes = []
        keyboard = KeyboardFixture()
        try:
            terminal = subprocess.Popen(["xterm", "-geometry", "80x25", "-T", "FenrirFixture", "-e",
                                         sys.executable, script, "--outer", str(root)], env=environment)
            processes.append(terminal)
            wait_for(lambda: (root / "started").exists(), "reader launch")
            state = json.loads((root / "started").read_text())
            window = state["window"]

            def xdo(*args):
                subprocess.run(["xdotool", *map(str, args)], check=True, stdout=subprocess.DEVNULL)

            def key(*args):
                keyboard.key(*args)

            def spoken(text, start=0):
                return wait_for(lambda: any(text in item for item in server.events[start:]),
                                f"speech {text!r}; recent={server.events[-8:]}")

            def speech_sequence(expected, start):
                wait_for(lambda: len([item for item in server.events[start:] if item != "CANCEL"]) >= len(expected),
                         f"spelled sequence {expected!r}; recent={server.events[-12:]}")
                actual = [item for item in server.events[start:] if item != "CANCEL"]
                assert actual == expected, (actual, expected)

            def select_quick(label):
                # Select by its announced label; backend changes can rebuild
                # the Speech category and reset its selected entry.
                for chord in ["Insert+space"] + ["Insert+Right"] * 8:
                    before = len(server.events)
                    key(chord)
                    text = wait_for(lambda: next((item for item in reversed(server.events[before:])
                                                 if item != "CANCEL"), None), "quick setting")
                    if text.startswith(label + " "):
                        return
                raise AssertionError("Quick settings did not offer " + label)

            def recorded():
                return (root / "input").read_bytes() if (root / "input").exists() else b""

            def focus_menu(label, chord="Tab"):
                # Follow announced controls as settings are added or reordered.
                for _ in range(64):
                    before = len(server.events)
                    key(chord)
                    text = wait_for(lambda: next((item for item in reversed(server.events[before:])
                                                 if item != "CANCEL"), None), "next menu control")
                    if text == label:
                        return
                raise AssertionError("Menu traversal did not reach " + label)

            def save_menu():
                focus_menu("OK button")
                before = len(server.events)
                key("Return")
                spoken("Fenrir Menu closed", before)

            xdo("windowfocus", "--sync", window)
            spoken("prompt")

            if os.environ.get("FENRIR_MODIFIERS_TEST_ONLY") == "1":
                originalSettings = (root / "settings.toml").read_bytes()
                start = len(server.events)
                key("Caps_Lock+f", "Right")
                spoken("Keyboard tab", start)
                for expected in ["Devices entry", "Layout combo box", "Character echo", "Word echo", "Echo on CapsLock", "Fenrir keys. Keypad Insert checked", "Insert checked", "Caps Lock checked"]:
                    start = len(server.events)
                    key("Tab")
                    spoken(expected, start)
                key("space")  # Caps Lock will become a script key on next launch.
                start = len(server.events)
                key("Tab", "space")  # Fenrir Super on.
                spoken("Super checked", start)
                for expected in ["Script keys. Keypad Insert unchecked", "Insert unchecked", "Caps Lock unchecked"]:
                    start = len(server.events)
                    key("Tab")
                    spoken(expected, start)
                key("space", "Tab", "space")  # Script Caps Lock and Super on.
                focus_menu("OK button")
                start = len(server.events)
                key("Return")
                spoken("cannot be both a Fenrir key and a script key", start)
                assert (root / "settings.toml").read_bytes() == originalSettings
                focus_menu("Super checked", "Shift_L+Tab")
                key("space")  # Remove Script Super.
                keyboard.grab_key(window, "Super_L")
                start = len(server.events)
                save_menu()
                spoken("Previous keys remain active", start)
                start = len(server.events)
                key("Caps_Lock+i")
                spoken("prompt", start)
                key("Multi_key+z")
                spoken("script modifier works", start)
                keyboard.grab_key(window, "Super_R")  # No partially added grab leaked.
                keyboard.ungrab_key(window, "Super_R")
                keyboard.ungrab_key(window, "Super_L")
                # Retry the same saved choices, while holding the closing key
                # and old modifier across the asynchronous save completion.
                key("Caps_Lock+f", "Right")
                for _ in range(32):
                    before = len(server.events)
                    key("Tab")
                    text = wait_for(lambda: next((item for item in reversed(server.events[before:]) if item != "CANCEL"), None), "retry next control")
                    if text == "OK button":
                        break
                else:
                    raise AssertionError("Retry did not reach OK")
                start = len(server.events)
                keyboard.event("Caps_Lock", True)
                keyboard.event("Return", True)
                spoken("Fenrir Menu closed", start)
                time.sleep(0.15)
                keyboard.event("Return", False)
                start = len(server.events)
                key("i")  # Old Caps modifier still owns its held chord.
                spoken("prompt", start)
                keyboard.event("Caps_Lock", False)
                time.sleep(0.1)
                saved = tomllib.loads((root / "settings.toml").read_text())
                readerKeys = saved["keyboard"]["fenrir_keys"]
                scriptKeys = saved["general"]["script_keys"]
                assert "KEY_CAPSLOCK" not in readerKeys and "KEY_META" in readerKeys, saved
                assert "KEY_CAPSLOCK" in scriptKeys and "KEY_META" not in scriptKeys, saved
                start = len(server.events)
                key("Super_L+i")  # New assignments work without a restart.
                spoken("prompt", start)
                start = len(server.events)
                key("Caps_Lock+z")
                spoken("script modifier works", start)
                assert recorded() == b"", recorded()
                key("Super_L+q")
                wait_for(lambda: (root / "finished").exists(), "modifier first session quit")
                assert json.loads((root / "finished").read_text())["status"] == 0
                for name in ["started", "finished", "size", "input", "shell-pid"]:
                    (root / name).unlink(missing_ok=True)
                start = len(server.events)
                terminal = subprocess.Popen(["xterm", "-geometry", "80x25", "-T", "FenrirModifiersFixture", "-e", sys.executable, script, "--outer", str(root)], env=environment)
                processes.append(terminal)
                wait_for(lambda: (root / "started").exists(), "modifier second session launch")
                state = json.loads((root / "started").read_text())
                xdo("windowfocus", "--sync", state["window"])
                spoken("prompt", start)
                start = len(server.events)
                key("Super_L+i")
                spoken("prompt", start)
                start = len(server.events)
                key("Caps_Lock+z")
                spoken("script modifier works", start)
                key("a", "Shift_L+Caps_Lock", "b", "Shift_R+Caps_Lock", "c")
                wait_for(lambda: recorded() == b"aBc", "script Caps Lock preserves typing and Shift toggle")
                key("Super_L+q")
                wait_for(lambda: (root / "finished").exists(), "modifier second session quit")
                assert json.loads((root / "finished").read_text()) == {"status": 0, "restored": True, "flagsRestored": True}
                print("PASS: modifier checkbox announcements, rejected overlap without saving, passive grab conflict rollback, retry after held-key release, immediate key role changes, restarted Super review, Caps Lock script dispatch, Shift Caps toggle and ordinary typing")
                return

            if os.environ.get("FENRIR_LOCKS_TEST_ONLY") == "1":
                def lock_messages(start):
                    return [item for item in server.events[start:]
                            if item.startswith(("Caps Lock ", "Num Lock ", "Scroll Lock "))]

                for name, label in [("Caps_Lock", "Caps Lock"), ("Num_Lock", "Num Lock")]:
                    for enabled in ["on", "off"]:
                        start = len(server.events)
                        key(name)
                        spoken(label + " " + enabled, start)
                        time.sleep(0.05)
                        assert lock_messages(start) == [label + " " + enabled], server.events[start:]
                start = len(server.events)
                key("Scroll_Lock")
                time.sleep(0.1)
                assert not lock_messages(start), server.events[start:]
                subprocess.run(["xmodmap", "-e", "add mod3 = Scroll_Lock"], check=True)
                for enabled in ["on", "off"]:
                    start = len(server.events)
                    key("Scroll_Lock")
                    spoken("Scroll Lock " + enabled, start)
                    assert lock_messages(start) == ["Scroll Lock " + enabled], server.events[start:]

                # A later programmatic change must not hide a queued physical
                # transition or generate an announcement of its own.
                start = len(server.events)
                os.kill(state["pid"], signal.SIGSTOP)
                try:
                    wait_for(lambda: "State:\tT" in Path(f'/proc/{state["pid"]}/status').read_text(), "lock reader paused")
                    key("Caps_Lock")
                    keyboard.x11.XkbLockModifiers.argtypes = [ctypes.c_void_p, ctypes.c_uint, ctypes.c_uint, ctypes.c_uint]
                    assert keyboard.x11.XkbLockModifiers(keyboard.display, 0x100, 2, 0)
                    keyboard.x11.XSync(keyboard.display, 0)
                finally:
                    os.kill(state["pid"], signal.SIGCONT)
                spoken("Caps Lock on", start)
                time.sleep(0.1)
                assert lock_messages(start) == ["Caps Lock on"], server.events[start:]
                key("a")
                wait_for(lambda: recorded() == b"a", "typing after queued locks")
                assert not server.errors, server.errors
                key("Insert+q")
                wait_for(lambda: (root / "finished").exists(), "lock fixture quit")
                assert json.loads((root / "finished").read_text()) == {"status": 0, "restored": True, "flagsRestored": True}
                print("PASS: lock on/off announcements, unmapped Scroll Lock silence, mapped Scroll Lock, queued transitions and typing")
                return

            if os.environ.get("FENRIR_CAPS_TEST_ONLY") == "1":
                start = len(server.events)
                key("Caps_Lock+i")
                spoken("prompt", start)
                assert recorded() == b"", recorded()
                key("a")
                wait_for(lambda: recorded() == b"a", "Caps modifier leaves lowercase typing")
                key("Shift_L+Caps_Lock", "b")
                spoken("Caps Lock on")
                wait_for(lambda: recorded() == b"aB", "Shift Caps turns capitalization on")
                start = len(server.events)
                key("Caps_Lock+i")
                spoken("prompt", start)
                key("c")
                wait_for(lambda: recorded() == b"aBC", "reader chord preserves Caps on")
                key("Caps_Lock+Shift_R", "d")
                spoken("Caps Lock off")
                wait_for(lambda: recorded() == b"aBCd", "Caps then Shift turns capitalization off")
                start = len(server.events)
                key("Caps_Lock+Shift_L+u")
                spoken("Top", start)
                key("e")
                wait_for(lambda: recorded() == b"aBCde", "shifted reader command preserves capitalization")
                key("Super_L+z")
                wait_for(lambda: recorded() == b"aBCdez", "Super passes through laptop mode")
                start = len(server.events)
                key("Caps_Lock+f")
                spoken("Fenrir Menu", start)
                key("Right")
                spoken("Keyboard tab", start)
                key("Tab", "Tab", "Home")
                spoken("Layout combo box Desktop", start)
                key("Down")
                spoken("Laptop", start)
                save_menu()
                assert tomllib.loads((root / "settings.toml").read_text())["keyboard"]["layout"] == "laptop"
                start = len(server.events)
                key("Caps_Lock+f", "Right", "Tab", "Tab")
                spoken("Layout combo box Laptop", start)
                key("Home", "Escape", "f")
                assert tomllib.loads((root / "settings.toml").read_text())["keyboard"]["layout"] == "laptop"
                wait_for(lambda: recorded() == b"aBCdezf", "typing after modal capture")
                key("Caps_Lock+q")
                wait_for(lambda: (root / "finished").exists(), "caps fixture quit")
                assert json.loads((root / "finished").read_text()) == {"status": 0, "restored": True, "flagsRestored": True}
                print("PASS: laptop Caps Lock review, both Shift Caps orders, shifted commands, capitalization preservation, Super passthrough, layout combo save/cancel, modal capture and cleanup")
                return

            # A delayed reader-modifier press can predate a desktop client's
            # keyboard grab. Previously its old timestamp caused fatal EBUSY.
            start = len(server.events)
            key("KP_Enter")
            spoken("speech temporary disabled", start)
            os.kill(state["pid"], signal.SIGSTOP)
            try:
                wait_for(lambda: "State:\tT" in Path(f'/proc/{state["pid"]}/status').read_text(), "reader paused")
                keyboard.event("Insert", True)
                xdo("windowunmap", window)
                keyboard.advance_grab_time(window=keyboard.x11.XDefaultRootWindow(keyboard.display))
                xdo("windowmap", window)
                xdo("windowfocus", "--sync", window)
            finally:
                os.kill(state["pid"], signal.SIGCONT)
            time.sleep(0.1)
            keyboard.event("Insert", False)
            spoken("speech enabled", start)
            start = len(server.events)
            key("Insert+space")
            spoken("Speech Dispatcher module default", start)
            for expected in ["autoread disabled", "autoread enabled"]:
                start = len(server.events)
                key("Insert+KP_Enter")
                spoken(expected, start)
            assert not (root / "finished").exists(), "reader exited on delayed capture"
            assert recorded() == b"", recorded()
            assert (root / "timing.log").read_text().count('msg="reader starting"') == 1
            assert json.loads((root / "started").read_text())["pid"] == state["pid"]
            print("PASS: delayed modifier after a competing desktop grab keeps the reader and PTY alive")

            # A desktop client can still own its grab when queued review input
            # is processed. Refuse the command before dispatch, then recover.
            start = len(server.events)
            keyboard.grab_keyboard(keyboard.x11.XDefaultRootWindow(keyboard.display))
            try:
                keyboard.send_observed_key(window, "KP_Up", True)
                wait_for(lambda: 'msg="X11 keyboard capture refused" status=1' in
                         (root / "timing.log").read_text(), "competing-grab refusal")
                keyboard.send_observed_key(window, "KP_Up", False)
                assert server.events[start:] == [], server.events[start:]
                assert not (root / "finished").exists(), "competing grab ended reader"
            finally:
                keyboard.release_keyboard()
            start = len(server.events)
            key("Insert+space")
            spoken("Speech Dispatcher module default", start)
            assert recorded() == b"", recorded()
            print("PASS: active competing grab refuses queued review without dispatch or exit; next chord recovers")

            # If the refused key was Fenrir itself, do not reinterpret KPEnter
            # as bare temporary silence when the competitor releases mid-chord.
            start = len(server.events)
            refusalCount = (root / "timing.log").read_text().count('msg="X11 keyboard capture refused"')
            keyboard.grab_keyboard(keyboard.x11.XDefaultRootWindow(keyboard.display))
            try:
                keyboard.event("Insert", True)
                keyboard.send_observed_key(window, "Insert", True)
                wait_for(lambda: (root / "timing.log").read_text().count(
                    'msg="X11 keyboard capture refused"') > refusalCount, "refused held modifier")
            finally:
                keyboard.release_keyboard()
            try:
                key("KP_Enter")
                time.sleep(0.1)
                assert server.events[start:] == [], server.events[start:]
            finally:
                keyboard.event("Insert", False)
            start = len(server.events)
            key("Insert+space")
            spoken("Speech Dispatcher module default", start)
            assert recorded() == b"", recorded()
            print("PASS: refused modifier discards the remaining held chord without turning KPEnter into temporary silence")
            if os.environ.get("FENRIR_CAPTURE_TEST_ONLY") == "1":
                key("Insert+q")
                wait_for(lambda: (root / "finished").exists(), "capture fixture quit")
                assert json.loads((root / "finished").read_text())["status"] == 0
                return
            originalSettings = (root / "settings.toml").read_bytes()
            # Exercise default punctuation through the actual SSIP boundary,
            # then save none for the older text/protocol assertions below.
            def say_remote(text):
                with socket.socket(socket.AF_UNIX) as connection:
                    connection.settimeout(2)
                    connection.connect(str(root / "remote.sock"))
                    connection.sendall(("COMMAND SAY " + text + "\n").encode())
                    connection.shutdown(socket.SHUT_WR)
                    assert connection.recv(1024) == b""

            start = len(server.events)
            say_remote("a/b#c!")
            spoken("a slash b hash c!", start)
            assert "SET SELF PUNCTUATION NONE" in server.settings
            start = len(server.events)
            key("Insert+g")
            spoken("Fenrir Menu. Presentation tab", start)
            key("Right", "Right")
            spoken("Reading tab", start)
            key("Tab", "Tab", "Tab", "Tab", "Tab")
            spoken("Punctuation level combo box some", start)
            key("Home", "Tab")
            spoken("Raise pitch for capital letters checked", start)
            key("Tab")
            spoken("Beep for capital letters unchecked", start)
            key("Tab")
            spoken("Say “cap” before capital letters unchecked", start)
            save_menu()
            wait_for(lambda: tomllib.loads((root / "settings.toml").read_text()).get("reading", {}).get("punctuation_level") == "none", "punctuation level save")
            spoken("Fenrir Menu closed", start)
            time.sleep(0.1)
            start = len(server.events)
            say_remote("a/b#c!")
            spoken("a b c!", start)
            key("Insert+g")
            spoken("Fenrir Menu. Presentation tab", start)
            key("Right", "Right", "Tab", "Tab", "Tab", "Tab", "Tab", "Down", "Escape")
            start = len(server.events)
            say_remote("a/b#c!")
            spoken("a b c!", start)
            assert recorded() == b"", recorded()
            (root / "settings.toml").write_bytes(originalSettings + b'[reading]\npunctuation_level="none"\n')
            print("PASS: shipped default punctuation, shared preprocessing, backend punctuation disabled, live level save and cancelled level edit")
            start = len(server.events)
            key("Insert+t")
            spoken(time.strftime("%H hours and %M minutes"), start)
            key("Insert+t")
            spoken(time.strftime("%Y %m %d"), start)
            assert recorded() == b"", recorded()
            print("PASS: Fenrir+T time and double-press date through the shared router without PTY input")
            # Python Fenrir's desktop chord cycles once per press, with no
            # chord bytes reaching the PTY. Return to the default for review.
            for mode in ["table mode", "highlight tracking", "cursor tracking"]:
                start = len(server.events)
                key("Insert+KP_Multiply")
                spoken(mode, start)
            assert recorded() == b"", recorded()
            spoken("prompt")
            start = len(server.events)
            key("KP_Up")
            spoken("prompt", start)
            assert recorded() == b"", recorded()
            # A tab form must retain the active grab between physical chords.
            # Check speech, isolation, decimal steps, combo selections and release
            # draining using the same terminal that records ordinary input.
            settingsBefore = (root / "settings.toml").read_bytes()
            start = len(server.events)
            key("Insert+f")
            spoken("unbound", start)
            start = len(server.events)
            key("Insert+g")
            spoken("Fenrir Menu. Presentation tab", start)
            key("ctrl+c", "Insert+BackSpace", "KP_Up", "F1")
            start = len(server.events)
            key(*(["Tab"] * 5))
            spoken("Speech. Speech enabled checked", start)
            key("Tab")
            spoken("Driver combo box Speech Dispatcher", start)
            xdo("type", "--delay", "10", "invented-driver")
            key("Tab")
            spoken("Speech Dispatcher module combo box default", start)
            start = len(server.events)
            key("Down")
            wait_for(lambda: "fixture-module" in server.events[start:], "combo choice without label")
            assert not any("Speech Dispatcher module combo box" in item for item in server.events[start:]), server.events[start:]
            key("Tab", "Shift_L+Tab")
            spoken("Speech Dispatcher module combo box fixture-module", start)
            key("Home", "Tab")
            spoken("Speech language combo box default", start)
            key("Tab")
            spoken("Speech voice combo box default", start)
            key("Tab", "Right")
            spoken("Rate 81", start)
            key("Tab", "Tab")
            focus_menu("OK button")
            spoken("OK button", start)
            key("Tab")
            spoken("Cancel button", start)
            # A held key cannot start forwarding repeats after Cancel closes.
            keyboard.event("z", True)
            key("Return")
            spoken("Fenrir Menu closed", start)
            time.sleep(0.08)
            keyboard.event("z", False)
            assert (root / "settings.toml").read_bytes() == settingsBefore
            assert recorded() == b"", recorded()
            start = len(server.events)
            key("Insert+g")
            spoken("Fenrir Menu. Presentation tab", start)
            key("Tab", "Tab", "Left")
            spoken("Volume 0.6", start)
            save_menu()
            wait_for(lambda: b"volume = 0.6" in (root / "settings.toml").read_bytes(), "menu save")
            time.sleep(0.08)
            assert recorded() == b"", recorded()
            start = len(server.events)
            key("Insert+g")
            spoken("Fenrir Menu. Presentation tab", start)
            key("Tab", "Tab")
            spoken("Volume 0.6", start)
            key("Escape")
            spoken("Fenrir Menu closed", start)
            # Sound volume now applies on save. Restore the original file for
            # subsequent persistence checks (sound is disabled in this fixture).
            (root / "settings.toml").write_bytes(settingsBefore)
            # Quick settings stay in the shared command path, never enter the
            # PTY, and configure the speaking client before their feedback.
            for chord, expected in [
                ("Insert+space", "Speech Dispatcher module default"),
                ("Insert+Right", "speech language default"),
                ("Insert+Right", "speech voice default"),
                ("Insert+Right", "speech rate 80"),
                ("Insert+Up", "90"),
                ("Insert+Right", "speech pitch 0"),
                ("Insert+Up", "10"),
                ("Insert+Right", "speech volume 100"),
                ("Insert+Down", "90"),
                ("Insert+space", "speech volume 90"),
            ]:
                start = len(server.events)
                key(chord)
                spoken(expected, start)
            for setting in ["SET SELF RATE 90", "SET SELF PITCH 10", "SET SELF VOLUME 90"]:
                assert setting in server.settings, server.settings
            start = len(server.events)
            key("Insert+ctrl+s")
            spoken("Settings saved.", start)
            savedSpeech = tomllib.loads((root / "settings.toml").read_text())["presentation"]["speech"]
            assert (savedSpeech["rate"], savedSpeech["pitch"], savedSpeech["volume"]) == (90, 10, 90), savedSpeech
            # A later quick save retains the menu-saved sound volume.
            assert tomllib.loads((root / "settings.toml").read_text())["presentation"]["sound"]["volume"] == 0.6
            assert recorded() == b"", recorded()
            # Restore running values before the remaining established trials.
            key("Insert+Up", "Insert+Left", "Insert+Down", "Insert+Left", "Insert+Down")
            (root / "settings.toml").write_bytes(settingsBefore)
            start = len(server.events)
            key("KP_Home")
            spoken("charlie", start)
            assert recorded() == b"", recorded()
            # Bare keypad Enter must be grabbed before xterm forwards it.
            # Its release must leave speech silent until a fresh press.
            start = len(server.events)
            key("KP_Enter")
            spoken("speech temporary disabled", start)
            assert recorded() == b"", recorded()
            start = len(server.events)
            key("KP_Up")
            spoken("speech enabled", start)
            assert recorded() == b"", recorded()
            # Both modifier release orders must consume the complete chord.
            start = len(server.events)
            keyboard.event("Insert", True)
            keyboard.event("KP_Begin", True)
            keyboard.event("Insert", False)
            keyboard.event("KP_Begin", False)
            spoken("alpha\nbravo\ncharlie\nprompt", start)
            assert recorded() == b"", recorded()
            xdo("type", "--delay", "10", "typed")
            wait_for(lambda: recorded() == b"typed", "ordinary input once")
            # NumLock-on keypad entry is replayed to xterm.
            key("Num_Lock", "KP_8", "Num_Lock")
            wait_for(lambda: recorded() == b"typed8", "numeric keypad forwarding")
            key("Insert+BackSpace", "KP_Up")
            wait_for(lambda: recorded().endswith(b"\x1b[A"), "pass-next navigation")
            start = len(server.events)
            key("Insert+KP_Enter")
            spoken("autoread disabled", start)
            start = len(server.events)
            key("KP_Home")
            spoken("bravo", start)
            key("Insert+KP_Enter")
            key("Insert+F4")
            start = len(server.events)
            key("KP_Up")
            time.sleep(0.08)
            assert not [item for item in server.events[start:] if item != "CANCEL"], server.events[start:]
            key("Insert+F4")
            spoken("speech enabled", start)
            assert "bravo" not in server.events[start:], "muted review was replayed"
            # Alternate-screen programs still use the same review commands.
            key("ctrl+a")
            start = len(server.events)
            key("KP_Up")
            spoken("editor", start)
            key("ctrl+b")
            start = len(server.events)
            key("Insert+KP_Begin")
            spoken("alpha", start)
            # One outer-terminal query response, with no emulator duplicate.
            start = len(server.events)
            key("ctrl+e")
            wait_for(lambda: b"R" in recorded(), "cursor query response")
            time.sleep(0.1)
            assert recorded().count(b"R") == 1, recorded()
            assert server.events[start:].count("CANCEL") == 2, f"wrong user-key interruption count: {server.events[start:]}"
            # Resize propagates to the controlling PTY.
            xdo("windowsize", window, "900", "600")
            wait_for(lambda: (root / "size").read_text() != "25 80", "PTY resize")
            # Keys in another window must not dispatch or cancel reader speech.
            other = subprocess.Popen(["xterm", "-T", "OtherFixture", "-e", "sleep", "20"])
            processes.append(other)
            other_id = wait_for(lambda: subprocess.run(
                ["xdotool", "search", "--name", "^OtherFixture$"], capture_output=True, text=True
            ).stdout.strip(), "other window")
            start = len(server.events)
            key("Insert+g")
            spoken("Fenrir Menu.", start)
            keyboard.event("Insert", True)
            xdo("windowfocus", "--sync", other_id)
            time.sleep(0.15)
            keyboard.event("Insert", False)
            before = len(server.events)
            key("Insert+q", "KP_Up", "ctrl")
            time.sleep(0.15)
            assert len(server.events) == before, server.events[before:]
            assert not (root / "finished").exists(), "unfocused quit escaped terminal"
            keyboard.transient_focus(3000)
            assert not (root / "finished").exists(), "reader exited when another focused window disappeared"
            xdo("windowunmap", window)
            time.sleep(0.15)
            xdo("windowmap", window)
            xdo("windowfocus", "--sync", window)
            start = len(server.events)
            key("KP_Up")
            spoken("charlie", start)
            print("PASS: 3000 disappearing focus windows, hidden/restored xterm and review recovery without restarting the reader")
            key("ctrl+f")
            wait_for(lambda: (root / "flood-ready").exists(), "flood ready")
            # A stopped xterm cannot drain stdout. The reader must retain
            # partial output while continuing to process its own X11 commands.
            os.kill(terminal.pid, signal.SIGSTOP)
            try:
                (root / "flood-release").write_text("release")
                time.sleep(0.2)
                assert not (root / "flood-done").exists(), "output did not reach backpressure"
                start = len(server.events)
                key("Insert+space")
                spoken("speech rate 80", start)
                assert not (root / "finished").exists(), "reader exited with stdout full"
            finally:
                os.kill(terminal.pid, signal.SIGCONT)
            wait_for(lambda: (root / "flood-done").exists(), "sustained PTY output relay")
            assert not (root / "finished").exists(), "reader exited during sustained output"
            xdo("type", "--delay", "10", "after-flood")
            wait_for(lambda: recorded().endswith(b"after-flood"), "typing after output recovery")
            key("Insert+q")
            wait_for(lambda: (root / "finished").exists(), "reader quit")
            result = json.loads((root / "finished").read_text())
            assert result == {"status": 0, "restored": True, "flagsRestored": True}, result
            print("PASS: PTY typing, shared review, both release orders, NumLock, pass-next, autoread, mute admission, alternate screen, query relay without interruption, sustained output with a blocked xterm and responsive commands, resize, held-modifier focus isolation and terminal restoration")
            print("PASS: Fenrir Menu tab form, retained modal grab, checkbox presentation, integer and decimal adjustments, driver/module combo boxes, OK/Cancel buttons, save/reload, cancellation and held-key isolation")
            print("PASS: quick speech rate/pitch/volume, live SSIP parameters, explicit save, preserved next-launch settings and no chord bytes in PTY")

            def restart(mode):
                for name in ["started", "finished", "size", "input", "shell-pid"]:
                    (root / name).unlink(missing_ok=True)
                (root / "mode").write_text(mode)
                terminal = subprocess.Popen(["xterm", "-geometry", "80x25", "-T", "FenrirExtraFixture", "-e",
                                             sys.executable, script, "--outer", str(root)], env=environment)
                processes.append(terminal)
                wait_for(lambda: (root / "started").exists(), mode + " launch")
                state = json.loads((root / "started").read_text())
                xdo("windowfocus", "--sync", state["window"])
                return state

            def restored(status=0):
                wait_for(lambda: (root / "finished").exists(), "exit and terminal restoration")
                result = json.loads((root / "finished").read_text())
                assert result == {"status": status, "restored": True, "flagsRestored": True}, result

            for layoutMode in ["fixture", "laptop"]:
                (root / "settings.toml").write_bytes(originalSettings)
                start = len(server.events)
                restart(layoutMode)
                spoken("prompt", start)
                for chord, expected in [
                    ("Insert+space", "Speech Dispatcher module default"),
                    ("Insert+ctrl+Right", "Reading. Punctuation level some"),
                    ("Insert+Up", "most"),
                    ("Insert+Up", "all"),
                    ("Insert+Up", "none"),
                    ("Insert+Down", "all"),
                    ("Insert+Up", "none"),
                    ("Insert+ctrl+Right", "Keyboard. Character echo checked"),
                    ("Insert+Down", "unchecked"),
                    ("Insert+Right", "Word echo unchecked"),
                    ("Insert+Up", "checked"),
                    ("Insert+Right", "Echo on CapsLock unchecked"),
                    ("Insert+Up", "checked"),
                    ("Insert+Right", "Character echo unchecked"),
                    ("Insert+ctrl+Right", "Speech. Speech Dispatcher module default"),
                    ("Insert+ctrl+Left", "Keyboard. Character echo unchecked"),
                    ("Insert+Left", "Echo on CapsLock checked"),
                    ("Insert+ctrl+Left", "Reading. Punctuation level none"),
                ]:
                    start = len(server.events)
                    key(chord)
                    spoken(expected, start)
                # Unsaved controls appear in the form; Cancel keeps runtime
                # values while leaving the original file untouched.
                beforeCancel = (root / "settings.toml").read_bytes()
                start = len(server.events)
                key("Insert+g" if layoutMode == "fixture" else "Insert+f")
                spoken("Fenrir Menu. Presentation tab", start)
                key("Escape")
                spoken("Fenrir Menu closed", start)
                assert (root / "settings.toml").read_bytes() == beforeCancel
                start = len(server.events)
                key("Insert+space")
                spoken("Punctuation level none", start)
                key("Insert+ctrl+s")
                spoken("Settings saved.", start)
                saved = tomllib.loads((root / "settings.toml").read_text())
                assert saved["reading"]["punctuation_level"] == "none", saved
                assert saved["keyboard"]["character_echo"] is False, saved
                assert saved["keyboard"]["word_echo"] is True, saved
                assert saved["keyboard"]["echo_on_capslock"] is True, saved
                assert recorded() == b"", recorded()
                key("Insert+q")
                restored()
                start = len(server.events)
                restart(layoutMode)
                spoken("prompt", start)
                for chord, expected in [("Insert+space", "Speech Dispatcher module default"),
                                        ("Insert+ctrl+Left", "Keyboard. Character echo unchecked"),
                                        ("Insert+Right", "Word echo checked"),
                                        ("Insert+Right", "Echo on CapsLock checked"),
                                        ("Insert+ctrl+Left", "Reading. Punctuation level none")]:
                    start = len(server.events)
                    key(chord)
                    spoken(expected, start)
                assert recorded() == b"", recorded()
                key("Insert+q")
                restored()
            print("PASS: categorized quick settings in both layouts, punctuation wrapping, independent echo toggles, selection memory, cancel, explicit save/restart and no chord bytes in PTY")

            # The session automatic-reading toggle must not become the next
            # startup default when the quick-settings save shortcut is used.
            for layoutMode in ["fixture", "laptop"]:
                (root / "settings.toml").write_bytes(originalSettings)
                start = len(server.events)
                restart(layoutMode)
                spoken("prompt", start)
                start = len(server.events)
                key("Insert+KP_Enter" if layoutMode == "fixture" else "Insert+Shift_L+Return")
                spoken("autoread disabled", start)
                start = len(server.events)
                key("Insert+ctrl+s")
                spoken("Settings saved.", start)
                saved = tomllib.loads((root / "settings.toml").read_text())
                assert saved["reading"]["automatic"] is True, saved["reading"]
                assert saved["presentation"]["speech"]["enabled"] is True
                assert recorded() == b"", recorded()
                key("Insert+q")
                restored()
                start = len(server.events)
                restart(layoutMode)
                # No enable/review key is sent: incoming text must speak by itself.
                spoken("prompt", start)
                assert recorded() == b"", recorded()
                key("Insert+q")
                restored()
            (root / "settings.toml").write_bytes(settingsBefore)
            print("PASS: desktop/laptop automatic reading off, quick save and fresh-process restart preserve enabled startup reading and speech")

            start = len(server.events)
            restart("prompts")
            spoken("prompt", start)
            wait_for(lambda: (root / "shell-pid").exists(), "prompt fixture ready")

            def emit_output(data):
                (root / "prompt-output").write_bytes(data)
                os.kill(int((root / "shell-pid").read_text()), signal.SIGUSR1)

            for line in ["$", "Password:", "Worked for 19s • 7:46 PM", "Worked for 3m 35s • 8:05 PM"]:
                start = len(server.events)
                key("KP_Enter")
                spoken("speech temporary disabled", start)
                start = len(server.events)
                emit_output(b"\r\nquiet-output\r\nWorked for 19s")
                time.sleep(0.15)
                assert not [item for item in server.events[start:] if item != "CANCEL"], server.events[start:]
                emit_output(("\r\x1b[2K" + line).encode())
                spoken("Speech restored", start)
                # Normal punctuation processing can suppress a bare dollar
                # prompt and remove colons/bullets from the spoken line.
                if line != "$":
                    spoken("Password" if line == "Password:" else line.split(" •")[0], start)
                assert not any("quiet-output" in item for item in server.events[start:]), server.events[start:]
            assert recorded() == b"", recorded()
            key("Insert+q")
            restored()
            print("PASS: KPEnter automatically restores on shell/password prompts and both Worked-for completion formats without key input or backlog replay")

            # A non-default timeout must reach the shared router in each layout.
            (root / "settings.toml").write_bytes(originalSettings + b'[reading]\npunctuation_level="none"\n[keyboard]\nmulti_press_timeout_ms=700\n')
            for layoutMode in ["fixture", "laptop"]:
                start = len(server.events)
                restart(layoutMode)
                spoken("prompt", start)
                for expected in [time.strftime("%H hours and %M minutes"),
                                 time.strftime("%Y %m %d"), "Speech Dispatcher module default"]:
                    start = len(server.events)
                    key("Insert+F1")
                    spoken(expected, start)
                    # Longer than the default, shorter than the configured window.
                    time.sleep(0.3)
                # Triple completes the sequence; the next press starts with time.
                start = len(server.events)
                key("Insert+F1")
                spoken(time.strftime("%H hours and %M minutes"), start)
                time.sleep(0.75)
                start = len(server.events)
                key("Insert+F1")
                spoken(time.strftime("%H hours and %M minutes"), start)
                time.sleep(0.75)
                start = len(server.events)
                keyboard.event("Insert", True)
                keyboard.event("F1", True)
                spoken(time.strftime("%H hours and %M minutes"), start)
                start = len(server.events)
                time.sleep(0.75)
                assert not [item for item in server.events[start:] if item != "CANCEL"], server.events[start:]
                # Release Fenrir first while F1 is held; neither release may leak.
                keyboard.event("Insert", False)
                keyboard.event("F1", False)
                for chord in ["KP_Subtract", "KP_Divide", "Insert+bracketright"]:
                    start = len(server.events)
                    key(chord)
                    spoken("Speech Dispatcher module default", start)
                for expected in (["Progress monitoring only when speech is off", "Progress monitoring disabled", "Progress monitoring enabled"] if layoutMode == "fixture" else []):
                    # Ordinary bare KP+ must acquire the X11 grab itself.
                    start = len(server.events)
                    key("KP_Add")
                    spoken(expected, start)
                assert recorded() == b"", recorded()
                key("Num_Lock", "KP_Subtract", "KP_Divide", "KP_Add")
                wait_for(lambda: recorded() == b"-/+", "NumLock-on keypad operator typing")
                key("Num_Lock")

                start = len(server.events)
                emit_output("\x1b[2J\x1b[HA book!?É\x1b[1;3H".encode())
                spoken("A book!?É", start)
                wordKey, lineKey, charKey = (("KP_Begin", "KP_Up", "KP_Down") if layoutMode == "fixture"
                                            else ("Insert+k", "Insert+i", "Insert+comma"))
                for chord, sequences in [
                    (wordKey, [["book!?É"], ["b", "o", "o", "k", "bang", "question?", "É"],
                               ["bravo", "oscar", "oscar", "kilo", "bang", "question?", "É"]]),
                    (lineKey, [["A book!?É"], ["A", "space", "b", "o", "o", "k", "bang", "question?", "É"],
                               ["Alpha", "space", "bravo", "oscar", "oscar", "kilo", "bang", "question?", "É"]]),
                    (charKey, [["A"], ["Alpha"]]),
                ]:
                    for count, expected in enumerate(sequences):
                        start, settingsStart = len(server.events), len(server.settings)
                        key(chord)
                        speech_sequence(expected, start)
                        if count == len(sequences) - 1:
                            assert not any(item.startswith("SET SELF PITCH ") for item in server.settings[settingsStart:]), server.settings[settingsStart:]
                # The selected alphabet action and every release stay consumed.
                assert recorded() == b"-/+", recorded()

                # Inclusive screen ranges use detached review, preserve Unicode
                # cell positions and never send cursor movement to the child PTY.
                beforeKey, afterKey, previousLineKey, nextCharKey, followKey = (
                    ("Insert+KP_Up", "Insert+KP_Down", "KP_Home", "KP_Next", "Insert+KP_Delete")
                    if layoutMode == "fixture" else
                    ("Insert+Shift_L+i", "Insert+Shift_L+comma", "Insert+u", "Insert+period", "Insert+slash"))
                start = len(server.events)
                emit_output("\x1b[2J\x1b[Halpha\r\ncafé Ω!\r\nlast\x1b[2;6H".encode())
                spoken("café Ω!", start)
                key(followKey)
                for chord, expected in [(beforeKey, "alpha\ncafé Ω"), (afterKey, "Ω!\nlast")]:
                    start = len(server.events)
                    key(chord)
                    spoken(expected, start)
                # Review on row one, column one; the application stays at Ω.
                key(previousLineKey, "Insert+" + ("KP_Left" if layoutMode == "fixture" else "Shift_L+j"), nextCharKey)
                for chord, expected in [(beforeKey, "al"), (afterKey, "lpha\ncafé Ω!\nlast")]:
                    start = len(server.events)
                    key(chord)
                    spoken(expected, start)
                key(followKey)
                start = len(server.events)
                key(afterKey)
                spoken("Ω!\nlast", start)
                # Reading an all-whitespace range uses the blank alternative.
                start = len(server.events)
                emit_output(b"\x1b[2J\x1b[H")
                time.sleep(0.1)
                key(beforeKey, afterKey)
                spoken("blank", start)
                assert recorded() == b"-/+", recorded()

                # Vertical character review keeps its screen column through
                # short/blank rows, using each layout's Python chords.
                upKey, downKey, bottomKey, modeKey = (
                    ("Insert+Control_L+KP_Up", "Insert+Control_L+KP_Down", "Insert+KP_Prior", "Insert+KP_Multiply")
                    if layoutMode == "fixture" else
                    ("Insert+Control_L+i", "Insert+Control_L+comma", "Insert+Shift_L+o", "Insert+y"))
                start = len(server.events)
                emit_output("\x1b[2J\x1b[HabcdÉ!\r\nx\r\n\r\nwxyzΩ?\x1b[1;5H".encode())
                spoken("abcdÉ!", start)
                key(followKey)
                for chord, expected in [(downKey, "space"), (downKey, "space"), (downKey, "Ω"),
                                        (upKey, "space"), (upKey, "space"), (upKey, "É"),
                                        (upKey, "start of screen")]:
                    start = len(server.events)
                    key(chord)
                    spoken(expected, start)
                # Release Fenrir before Control and the action key.
                start = len(server.events)
                for name in ["Insert", "Control_L", "KP_Down" if layoutMode == "fixture" else "comma"]:
                    keyboard.event(name, True)
                spoken("space", start)
                for name in ["Insert", "Control_L", "KP_Down" if layoutMode == "fixture" else "comma"]:
                    keyboard.event(name, False)
                key(bottomKey)
                start = len(server.events)
                key(downKey)
                spoken("end of screen", start)

                # Cell boundaries must not substitute a neighbouring cell or
                # change the intended screen column when rows shift.
                start = len(server.events)
                emit_output(b"\x1b[2J\x1b[HName|Subject\r\nx|long word\r\nwide label|other\r\nonly\r\nx|\r\nName|Subject\x1b[1;6H")
                spoken("Name", start)
                key(followKey, modeKey)
                spoken("table mode", start)
                for expected in ["g", "no table data", "no table data", "blank", "S"]:
                    start = len(server.events)
                    key(downKey)
                    spoken(expected, start)
                key(modeKey, modeKey)
                spoken("cursor tracking", start)

                # Additional reports observe the active cursor; screen-character
                # navigation goes to physical corners, including terminal padding.
                rowKey, columnKey, lineToKey, lineFromKey, firstKey, lastKey = (
                    ("Insert+Control_L+KP_Home", "Insert+Control_L+KP_Prior",
                     "Insert+Control_L+KP_Left", "Insert+Control_L+KP_Right",
                     "Insert+Control_L+KP_End", "Insert+Control_L+KP_Next")
                    if layoutMode == "fixture" else
                    ("Insert+Control_L+Shift_L+u", "Insert+Control_L+Shift_L+o",
                     "Insert+Control_L+Shift_L+j", "Insert+Control_L+Shift_L+l",
                     "Insert+Control_L+m", "Insert+Control_L+period"))
                start = len(server.events)
                emit_output("\x1b[2J\x1b[HFirst ends Z\r\ncafé Ω!\x1b[2;6H".encode())
                spoken("café Ω!", start)
                key(followKey)
                for chord, expected in [(rowKey, ["2", " text cursor  line number"]),
                                        (columnKey, ["6", " text cursor  column number"]),
                                        (lineToKey, ["café", " text cursor "]),
                                        (lineFromKey, ["Ω!", " text cursor "])]:
                    start = len(server.events)
                    key(chord)
                    speech_sequence(expected, start)
                # Reports did not detach: passive application movement is followed.
                emit_output(b"\x1b[2;1H")
                time.sleep(0.1)
                start = len(server.events)
                key(lineToKey)
                speech_sequence(["blank", " text cursor "], start)
                key(modeKey)
                start = len(server.events)
                emit_output(b"\x1b[2J\x1b[HName|Subject\x1b[1;8H")
                time.sleep(0.1)
                key(followKey)
                start = len(server.events)
                key(lineToKey)
                speech_sequence(["Name Su", " text cursor "], start)
                start = len(server.events)
                key(firstKey)
                spoken("N first character in screen", start)
                # Detached row/column reports and both physical corners.
                for chord, expected in [(rowKey, ["1", " review cursor  line number"]),
                                        (columnKey, ["1", " review cursor  column number"]),
                                        (lastKey, ["space last character in screen"])]:
                    start = len(server.events)
                    key(chord)
                    speech_sequence(expected, start)
                start = len(server.events)
                key(lineFromKey)
                speech_sequence(["blank", " review cursor "], start)
                key(modeKey, modeKey, followKey)

                # Existing review now follows Python's row crossings, preceding
                # word selection and endpoint context in both bundled layouts.
                prevCharKey, nextWordKey, lineStartKey, lineEndKey, firstTextKey, lastTextKey = (
                    ("KP_End", "KP_Right", "Insert+KP_Left", "Insert+KP_Right", "Insert+KP_End", "Insert+KP_Next")
                    if layoutMode == "fixture" else
                    ("Insert+m", "Insert+l", "Insert+Shift_L+j", "Insert+Shift_L+l", "Insert+Control_L+j", "Insert+Control_L+l"))
                start = len(server.events)
                emit_output("\x1b[2J\x1b[H  Éx!\r\n\r\nlast word\x1b[1;4H".encode())
                spoken("  Éx!", start)
                key(followKey)
                for chord, expected in [
                    (wordKey, ["Éx!"]),
                    (lineEndKey, ["space", "end of line"]),
                    (nextCharKey, ["space", "line break"]),
                    (firstTextKey, ["line is empty"]),
                    (lastTextKey, ["line is empty"]),
                    (wordKey, ["Éx!", "line break"]),
                    (nextWordKey, ["last", "line break"]),
                    (firstTextKey, ["l", "first character in line indent 0"]),
                    (lastTextKey, ["d", "last character in line"]),
                    (lineKey, ["last word"]),
                    (columnKey, ["1", " review cursor  column number"]),
                    (firstKey, ["space first character in screen"]),
                    (prevCharKey, ["start of screen"]),
                    (lastKey, ["space last character in screen"]),
                    (nextCharKey, ["end of screen"]),
                ]:
                    start = len(server.events)
                    key(chord)
                    speech_sequence(expected, start)
                # Top and Bottom both reset the screen column.
                for chord in [bottomKey, "Insert+KP_Home" if layoutMode == "fixture" else "Insert+Shift_L+u"]:
                    key(chord)
                    start = len(server.events)
                    key(columnKey)
                    speech_sequence(["1", " review cursor  column number"], start)
                assert recorded() == b"-/+", recorded()
                key("Insert+q")
                restored()
            (root / "settings.toml").write_bytes(originalSettings + b'[reading]\npunctuation_level="none"\n')
            print("PASS: triple fresh presses, configured timeout and expiry, held F1, physical brace and bare keypad operators in both layouts; consumed chords stay out of PTY and NumLock-on operators type normally")
            print("PASS: bundled word/line spelling and phonetics, character phonetics, repeated letters, capitals, spaces, punctuation and Unicode in both layouts; phonetic output sends no capital pitch override or PTY input")
            print("PASS: inclusive screen ranges in both layouts, Unicode cursor cells, detached review, follow-cursor restoration, blank feedback and no leaked PTY input")
            print("PASS: vertical character review in both layouts, retained columns through short/blank rows, Unicode, screen and table boundaries, both modifier release orders and no leaked PTY input")
            print("PASS: row/column reports, exclusive/inclusive line ranges, active-cursor ownership, Unicode, blank feedback, whole table rows and physical screen corners in both layouts without PTY input")
            print("PASS: character/word row crossings, preceding words on blank rows, empty endpoints, line context, Top/Bottom columns and physical screen boundaries in both layouts without PTY input")

            for layoutMode in ["fixture", "laptop"]:
                start = len(server.events)
                restart(layoutMode)
                spoken("prompt", start)
                key("Insert+h")
                spoken("Entering tutorial mode.", start)
                for chord, expected in [
                    ("F12", "f12. unbound"),
                    ("Shift_R", "rightshift. unbound"),
                    ("Insert+q", "exits Fenrir"),
                    ("Insert+F4", "enables or disables speech"),
                    ("Insert+BackSpace", "sends the following keypress"),
                    ("Insert+g" if layoutMode == "fixture" else "Insert+f", "Fenrir Menu"),
                    ("Insert+F1", "presents the time"),
                    ("Multi_key+Shift_L+u", "musicplayer"),
                ]:
                    start = len(server.events)
                    key(chord)
                    spoken(expected, start)
                start = len(server.events)
                key("Right", "space")
                spoken("Unbound actions", start)
                start = len(server.events)
                key("Down")
                spoken("Unbound actions", start)  # This layout binds every command.
                start = len(server.events)
                key("Right", "Down")
                spoken("Plugins", start)
                spoken("Shortcuts compose", start)
                start = len(server.events)
                key("Left", "Left", "Down", "space")
                spoken("Active actions", start)
                spoken("Shortcuts", start)
                # Closing must consume even keys held across Escape.
                keyboard.event("z", True)
                start = len(server.events)
                key("Escape")
                spoken("Exiting tutorial mode.", start)
                time.sleep(0.8)
                keyboard.event("z", False)
                assert recorded() == b"", recorded()
                key("a")
                wait_for(lambda: recorded() == b"a", "typing after tutorial")
                start = len(server.events)
                key("Insert+h", "Insert+h")
                spoken("Exiting tutorial mode.", start)
                key("Insert+q")
                restored()
            print("PASS: tutorial key identification, custom F1/menu bindings, section browsing, script descriptions without execution, action suppression, held-key cleanup, Escape/toggle exit and restored typing in both layouts")

            start = len(server.events)
            restart("laptop")
            spoken("prompt", start)
            for mode in ["table mode", "highlight tracking", "cursor tracking"]:
                start = len(server.events)
                key("Insert+y")
                spoken(mode, start)
            assert recorded() == b"", recorded()
            start = len(server.events)
            key("Insert+i")
            spoken("prompt", start)
            key("Insert+u")
            spoken("charlie", start)
            key("Insert+Shift_L+u")
            spoken("Top", start)
            start = len(server.events)
            key("Insert+i")
            spoken("alpha", start)
            key("Insert+f")
            spoken("Fenrir Menu.", start)
            key("Escape")
            assert recorded() == b"", recorded()
            xdo("type", "--delay", "10", "laptop")
            wait_for(lambda: recorded() == b"laptop", "laptop ordinary typing")
            key("Insert+q")
            restored()
            print("PASS: runtime custom layout rebinding, separate laptop layout, modified review chords, modal capture and ordinary typing")

            start = len(server.events)
            restart("table")
            spoken("Name   Subject", start)
            key("Insert+KP_Multiply")
            spoken("table mode", start)
            key("KP_Begin", "Insert+x")
            spoken("header row set", start)
            key("KP_Prior", "KP_Begin")
            spoken("Sender Name", start)
            key("KP_Right")
            spoken("Hello world Subject", start)
            for expected in [["Hello world Subject"], list("Hello") + ["space"] + list("world"),
                             ["Hotel", "echo", "lima", "lima", "oscar", "space", "whiskey", "oscar", "romeo", "lima", "delta"]]:
                start = len(server.events)
                key("KP_Begin")
                speech_sequence(expected, start)
            key("Insert+KP_End")
            spoken("H first character in cell Subject", start)
            key("Insert+KP_Next")
            spoken("d last character in cell Subject", start)
            key("KP_Next")
            spoken("end of cell", start)
            key("Insert+KP_Multiply", "Insert+KP_Multiply")
            spoken("cursor tracking", start)
            start = len(server.events)
            key("KP_Begin")
            spoken("world", start)
            assert recorded() == b"", recorded()
            key("Insert+q")
            restored()
            print("PASS: Python desktop/laptop mode cycle, table headers via shared mark dispatch, column review, cell character boundaries and return to ordinary review without PTY input")

            for echoMode, character, word, caps in [
                ("echo-off", False, False, False),
                ("echo-word", False, True, False),
                ("echo-both", True, True, False),
                ("echo-caps", False, False, True),
            ]:
                (root / "settings.toml").write_bytes(settingsBefore + (
                    f"[keyboard]\ncharacter_echo={str(character).lower()}\n"
                    f"word_echo={str(word).lower()}\necho_on_capslock={str(caps).lower()}\n"
                ).encode())
                start = len(server.events)
                restart(echoMode)
                spoken("prompt", start)
                time.sleep(0.1)
                start = len(server.events)
                if echoMode == "echo-caps":
                    key("Shift_L+a")
                    wait_for(lambda: recorded() == b"A", "shifted uppercase input")
                    time.sleep(0.1)
                    assert not [item for item in server.events[start:] if item != "CANCEL"], server.events[start:]
                    key("Caps_Lock", "b")
                    spoken("B", start)
                    start = len(server.events)
                    key("Shift_L+c")
                    spoken("c", start)  # Actual CapsLock state, even for lowercase.
                    key("Caps_Lock")
                    time.sleep(0.1)
                    start = len(server.events)
                    key("d")
                    wait_for(lambda: recorded() == b"ABcd", "CapsLock input forwarding")
                    time.sleep(0.1)
                    assert not [item for item in server.events[start:] if item != "CANCEL"], server.events[start:]
                else:
                    xdo("type", "--delay", "80", "hi ")
                    wait_for(lambda: recorded() == b"hi ", "echo trial typing")
                    if word:
                        spoken("hi", start)
                    time.sleep(0.1)
                    expected = ["h", "i", "hi"] if character else ["hi"] if word else []
                    assert [item for item in server.events[start:] if item != "CANCEL"] == expected, server.events[start:]
                # Disabling typing echo must not silence application output.
                start = len(server.events)
                key("ctrl+g")
                spoken("program-output", start)
                if echoMode == "echo-word":
                    start = len(server.events)
                    key("Insert+g")
                    spoken("Fenrir Menu. Presentation tab", start)
                    # Reading precedes the appended Keyboard table in this file.
                    key("Right", "Right", "Tab", "Tab", "Tab")
                    spoken("Character echo unchecked", start)
                    key("space", "Tab", "space", "Tab", "space")
                    save_menu()
                    wait_for(lambda: tomllib.loads((root / "settings.toml").read_text())["keyboard"]["character_echo"], "echo settings save")
                    saved = tomllib.loads((root / "settings.toml").read_text())["keyboard"]
                    assert saved["character_echo"] and not saved["word_echo"] and saved["echo_on_capslock"], saved
                key("Insert+q")
                restored()
            (root / "settings.toml").write_bytes(settingsBefore)
            print("PASS: typing echo off, word-only, character-plus-word, actual CapsLock-only echo, independent application output and checkbox save")

            (root / "settings.toml").write_bytes(originalSettings + b'[reading]\npunctuation_level="none"\n')
            start = len(server.events)
            restart("capitals")
            spoken("prompt", start)
            pitchStart = len(server.settings)
            start = len(server.events)
            key("Shift_L+a")
            spoken("A", start)
            wait_for(lambda: server.settings[pitchStart:][-2:] == ["SET SELF PITCH 60", "SET SELF PITCH 0"], "capital pitch restoration")
            key("Insert+g")
            spoken("Fenrir Menu. Presentation tab", start)
            key("Right")
            spoken("Reading tab", start)
            key(*(["Tab"] * 6))
            spoken("Raise pitch for capital letters checked", start)
            key("space", "Tab", "space", "Tab", "space")
            save_menu()
            spoken("Fenrir Menu closed", start)
            saved = tomllib.loads((root / "settings.toml").read_text())["reading"]
            assert not saved["raise_pitch_for_capitals"] and saved["beep_for_capitals"] and saved["say_cap_for_capitals"], saved
            pitchStart = len(server.settings)
            start = len(server.events)
            key("Shift_L+b")
            spoken("cap B", start)
            assert not [item for item in server.settings[pitchStart:] if item.startswith("SET SELF PITCH")], server.settings[pitchStart:]
            # Cancel retains both the running choices and the saved file.
            start = len(server.events)
            savedBytes = (root / "settings.toml").read_bytes()
            key("Insert+g")
            spoken("Fenrir Menu. Presentation tab", start)
            key("Right", *(["Tab"] * 6), "space", "Escape")
            spoken("Fenrir Menu closed", start)
            start = len(server.events)
            key("Shift_L+c")
            spoken("cap C", start)
            assert (root / "settings.toml").read_bytes() == savedBytes
            assert not [item for item in server.settings[pitchStart:] if item.startswith("SET SELF PITCH")], server.settings[pitchStart:]
            start = len(server.events)
            key("Insert+g")
            spoken("Fenrir Menu. Presentation tab", start)
            key("Right", *(["Tab"] * 7), "space", "Tab", "space")
            save_menu()
            spoken("Fenrir Menu closed", start)
            start = len(server.events)
            key("Shift_L+d")
            spoken("D", start)
            assert "cap D" not in server.events[start:]
            assert recorded() == b"ABCD", recorded()
            key("Insert+q")
            restored()
            (root / "settings.toml").write_bytes(settingsBefore)
            print("PASS: default capital pitch and restoration, independent capital checkbox persistence, immediate spoken-cap change with sounds disabled, Cancel and all indicators off")

            for modifier in ["Multi_key", "F12"]:
                scriptSettings = settingsBefore
                if modifier == "F12":
                    scriptSettings = scriptSettings.replace(b'[general]\n', b'[general]\nscript_keys=["KEY_F12"]\n')
                (root / "settings.toml").write_bytes(scriptSettings + b'[scripts]\ntimeout_seconds=1\n')
                start = len(server.events)
                restart("scripts")
                spoken("prompt", start)
                start = len(server.events)
                key(modifier + "+Shift_L+u")
                spoken("Username", start)
                start = len(server.events)
                key(modifier + "+x")
                spoken("Username", start)
                assert recorded() == b"", recorded()
                if modifier == "Multi_key":
                    start = len(server.events)
                    key(modifier + "+v")
                    spoken("legacy-self-voice", start)
                    start = len(server.events)
                    key(modifier + "+h")
                    key("KP_Home")
                    spoken("charlie", start)
                    spoken("Script failed", start)
                    start = len(server.events)
                    key(modifier + "+x")
                    spoken("Username", start)

                    def remote(command):
                        with socket.socket(socket.AF_UNIX) as connection:
                            connection.settimeout(2)
                            connection.connect(str(root / "remote.sock"))
                            connection.sendall((command + "\n").encode())
                            connection.shutdown(socket.SHUT_WR)
                            return connection.recv(1024)

                    start = len(server.events)
                    # Speech choices share the form/quick/remote catalog and
                    # prepare a silent candidate before changing the active voice.
                    assert remote("SETTING SET speech#voice=Base Voice+Variant;speech#language=en-US;speech#module=fixture-module") == b""
                    assert "SET SELF SYNTHESIS_VOICE Base Voice+Variant" in server.settings
                    beforeFailed = len(server.settings)
                    assert remote("SETTING SET speech#voice=Missing;speech#rate=0.1") != b""
                    assert "SET SELF RATE -80" not in server.settings[beforeFailed:]
                    assert remote("COMMAND SAY voice-recovery") == b""
                    spoken("voice-recovery", start)
                    assert remote("SETTING RESET") == b""
                    # Navigate all three new quick choices, then reset again.
                    for chord, expected in [
                        ("Insert+space", "Speech Dispatcher module default"),
                        ("Insert+Up", "fixture-module"),
                        ("Insert+Right", "speech language default"),
                        ("Insert+Up", "en-US"),
                        ("Insert+Right", "speech voice default"),
                        ("Insert+Up", "Base Voice"),
                        ("Insert+Up", "Base Voice Variant"),
                    ]:
                        beforeChoice = len(server.events)
                        key(chord)
                        spoken(expected, beforeChoice)
                    assert remote("SETTING RESET") == b""
                    key("Insert+Right")
                    assert recorded() == b"", recorded()
                    # Linux VT policy must not capture/silence an X11 session
                    # whose synthetic terminal number is also 1.
                    assert remote("SETTING SET screen#ignore_screen=1,7,8,10") == b""
                    assert remote("SETTING SET screen#ignore_screen=1,64") != b""
                    assert remote("COMMAND SAY vt-policy-independent") == b""
                    spoken("vt-policy-independent", start)
                    assert remote("SETTING SET screen#ignore_screen=") == b""
                    settingsStart = len(server.settings)
                    assert remote("SETTING SET speech#rate=0.75;speech#pitch=0.25;speech#volume=0.8;sound#volume=0.3;general#punctuation_level=all") == b""
                    for setting in ["SET SELF RATE 50", "SET SELF PITCH -50", "SET SELF VOLUME 60"]:
                        wait_for(lambda: setting in server.settings[settingsStart:], setting)
                    start = len(server.events)
                    assert remote("COMMAND SAY x#y!") == b""
                    spoken("x hash y bang", start)
                    # Atomic validation must reject the whole batch, including
                    # mute and otherwise valid values preceding a bad field.
                    for invalid in ["speech#rate=NaN", "speech#pitch=1.1", "speech#volume=-1", "sound#volume=Inf", "general#punctuation_level=bad"]:
                        assert remote("SETTING SET speech#enabled=False;speech#rate=0.1;" + invalid) != b""
                    start = len(server.events)
                    assert remote("COMMAND SAY rollback#ok!") == b""
                    spoken("rollback hash ok bang", start)
                    start = len(server.events)
                    key("Insert+ctrl+s")
                    spoken("Settings space saved dot", start)
                    saved = tomllib.loads((root / "settings.toml").read_text())
                    assert saved["presentation"]["speech"]["rate"] == 50, saved
                    assert saved["presentation"]["speech"]["pitch"] == -50, saved
                    assert saved["presentation"]["speech"]["volume"] == 60, saved
                    assert saved["presentation"]["sound"]["volume"] == 0.3, saved
                    assert saved["reading"]["punctuation_level"] == "all", saved
                    assert remote("SETTING SET speech#rate=0.9;speech#pitch=0.5;speech#volume=1;sound#volume=0.7;general#punctuation_level=none") == b""
                    assert remote("SETTING SET speech#enabled=False") == b""
                    assert remote("COMMAND SAY must-not-replay") == b""
                    assert remote("SETTING SET speech#enabled=True") == b""
                    assert remote("COMMAND SAY after-unmute") == b""
                    spoken("after-unmute", start)
                    assert "must-not-replay" not in server.events[start:]
                    # Restore bare-keypad-Enter silence without injecting a
                    # keypress or waiting for a prompt.
                    assert remote("COMMAND TEMPDISABLESPEECH") == b""
                    start = len(server.events)
                    assert remote("COMMAND SAY temporary-discarded") == b""
                    assert remote("SETTING SET speech#enabled=True;reading#mode=bad") != b""
                    assert remote("COMMAND SAY still-discarded") == b""
                    assert remote("SETTING SET speech#enabled=True") == b""
                    spoken("speech enabled", start)
                    assert remote("COMMAND SAY remotely-restored") == b""
                    spoken("remotely-restored", start)
                    assert "temporary-discarded" not in server.events[start:]
                    assert "still-discarded" not in server.events[start:]
                    for selection, nextMode in [
                        ("reading#mode=highlight", "cursor tracking"),
                        ("focus#cursor=False;focus#highlight=True", "cursor tracking"),
                        ("focus#highlight=False;focus#cursor=True", "table mode"),
                        ("reading#mode=table", "highlight tracking"),
                    ]:
                        assert remote("SETTING SET " + selection) == b""
                        start = len(server.events)
                        key("Insert+KP_Multiply")
                        spoken(nextMode, start)
                    assert remote("SETTING SET reading#mode=cursor") == b""
                key("Insert+q")
                restored()
            (root / "settings.toml").write_bytes(settingsBefore)
            print("PASS: legacy Compose/custom F12 scripts, socket self-voice, normalized remote speech parameters, punctuation, atomic rollback, explicit save, remote temporary-silence restoration and tracking selection, hung-script recovery, mute admission and no script chord bytes in PTY")

            for layoutMode in ["fixture", "laptop"]:
                (root / "settings.toml").write_bytes(originalSettings +
                    b'[reading]\npunctuation_level="none"\nspellcheck=false\n')
                defaultSettings = (root / "settings.toml").read_bytes()
                start = len(server.events)
                restart(layoutMode)
                spoken("prompt", start)
                assert remote("SETTING SET speech#rate=0.2;sound#volume=0.3;speech#module=fixture-module;speech#language=en-US;speech#voice=Base Voice+Variant") == b""
                exportPath = root / (layoutMode + " exported settings.toml")
                assert remote("SETTING SAVEAS " + str(exportPath)) == b""
                exported = exportPath.read_bytes()
                assert tomllib.loads(exported.decode())["presentation"]["speech"]["rate"] == -60
                assert tomllib.loads(exported.decode())["presentation"]["speech"]["voice"] == "Base Voice+Variant"
                assert exportPath.stat().st_mode & 0o777 == 0o600
                assert (root / "settings.toml").read_bytes() == defaultSettings, "SAVEAS changed the default file"
                assert remote("SETTING SET speech#rate=0.8;sound#volume=0.8;speech#language=de;speech#voice=German") == b""
                assert remote("SETTING RESET") == b""
                start = len(server.events)
                select_quick("speech rate")
                spoken("speech rate -60", start)
                for request in ["SETTING RESET extra", "SETTING SAVE extra", "SETTING SAVEAS", "SETTING SAVEAS " + str(root)]:
                    assert remote(request) != b"", request
                assert remote("SETTING SET speech#rate=0.9") == b""
                assert remote("SETTING SAVE") == b""
                saved = tomllib.loads((root / "settings.toml").read_text())
                assert saved["presentation"]["speech"]["rate"] == 80, saved
                assert saved["presentation"]["sound"]["volume"] == 0.3, saved
                assert exportPath.read_bytes() == exported
                assert remote("SETTING SET speech#rate=0.1") == b""
                assert remote("SETTING RESET") == b""
                start = len(server.events)
                select_quick("speech rate")
                spoken("speech rate 80", start)
                assert recorded() == b"", recorded()
                key("Insert+q")
                restored()
                # A fresh reader must load the file saved through the socket.
                start = len(server.events)
                restart(layoutMode)
                spoken("prompt", start)
                start = len(server.events)
                select_quick("speech rate")
                spoken("speech rate 80", start)
                key("Insert+q")
                restored()
                # A missing saved module recovers to the server default but
                # ordinary saves must retain that unavailable saved choice.
                unavailable = (root / "settings.toml").read_text()
                assert tomllib.loads(unavailable)["presentation"]["speech"]["module"] == "fixture-module", unavailable
                unavailable = unavailable.replace("fixture-module", "missing-module")
                assert tomllib.loads(unavailable)["presentation"]["speech"]["module"] == "missing-module"
                (root / "settings.toml").write_text(unavailable)
                start = len(server.events)
                restart(layoutMode)
                spoken("prompt", start)
                select_quick("speech rate")
                start = len(server.events)
                key("Insert+Up", "Insert+ctrl+s")
                spoken("Settings saved.", start)
                savedUnavailable = tomllib.loads((root / "settings.toml").read_text())
                assert savedUnavailable["presentation"]["speech"]["module"] == "missing-module", savedUnavailable
                assert remote("SETTING SET speech#module=fixture-module;speech#language=en-US;speech#voice=Base Voice") == b""
                assert remote("SETTING SAVE") == b""
                key("Insert+q")
                restored()
            (root / "settings.toml").write_bytes(settingsBefore)
            print("PASS: desktop/laptop remote SAVE/SAVEAS/RESET, actual disk replies, paths with spaces, private permissions, retained default destination, failed writes, reset to saved values, voice reload, missing-choice recovery and saved-choice preservation without PTY leakage")

            commandDir = root / "commands"
            commandDir.mkdir()
            commandPath = commandDir / "fixturecmd"
            commandPath.write_text('#!/bin/sh\necho unexpected > "' + str(root / "command-executed") + '"\n')
            commandPath.chmod(0o700)
            environment["PATH"] = str(commandDir) + os.pathsep + environment["PATH"]
            exceptionsPath = root / "home/.local/share/stormux/fenrirscreenreader/spelling/exceptions.json"
            for layout in ["custom", "laptop"]:
                spellMode = "spellcheck-laptop" if layout == "laptop" else "spellcheck"
                spellSettings = originalSettings + f'[keyboard]\nlayout="{keyboardDir / (layout + ".toml")}"\n[reading]\nspellcheck=true\n'.encode()
                (root / "settings.toml").write_bytes(spellSettings)
                start = len(server.events)
                restart(spellMode)
                spoken("prompt", start)
                start = len(server.events)
                xdo("type", "--delay", "60", "helo ")
                spoken("misspelled", start)
                start = len(server.events)
                xdo("type", "--delay", "60", "tac fixturecmd cd ")
                wait_for(lambda: recorded() == b"helo tac fixturecmd cd ", "spellcheck command typing")
                time.sleep(0.2)
                assert "misspelled" not in server.events[start:], server.events[start:]
                assert not (root / "command-executed").exists()
                key("Insert+q")
                restored()

                start = len(server.events)
                restart(spellMode)
                spoken("prompt", start)
                key("KP_Home" if layout == "custom" else "Insert+u")
                start = len(server.events)
                key("Insert+s")
                spoken("Spellcheck Menu", start)
                spoken("misspelled", start)
                key("Tab", "Tab")
                xdo("type", "--delay", "30", "hell")
                spoken("hello. row", start)
                key("Return")
                spoken("Added hello to clipboard", start)
                assert recorded() == b"", recorded()

                start = len(server.events)
                key("Insert+s")
                spoken("misspelled", start)
                key("Right", "Tab", "ctrl+a")
                xdo("type", "--delay", "30", "fenrir")
                key("Return")
                spoken("fenrir added to dictionary", start)
                wait_for(lambda: exceptionsPath.exists() and json.loads(exceptionsPath.read_text()) == ["fenrir"], "persisted exception")
                key("Tab", "Tab")
                xdo("type", "--delay", "30", "fen")
                key("Delete")
                wait_for(lambda: json.loads(exceptionsPath.read_text()) == [], "exception removed")
                key("Tab", "Return")
                wait_for(lambda: json.loads(exceptionsPath.read_text()) == ["fenrir"], "exception undo")
                start = len(server.events)
                key("Shift_L+Tab", "Return")
                spoken("Added fenrir to clipboard", start)
                assert recorded() == b"", recorded()

                start = len(server.events)
                key("Insert+f" if layout == "laptop" else "Insert+g")
                spoken("Fenrir Menu.", start)
                for _ in range(8):
                    before = len(server.events)
                    key("Right")
                    text = wait_for(lambda: next((item for item in reversed(server.events[before:]) if item != "CANCEL"), None), "settings tab")
                    if text == "Reading tab":
                        break
                else:
                    raise AssertionError("Reading tab not found")
                for _ in range(32):
                    before = len(server.events)
                    key("Tab")
                    text = wait_for(lambda: next((item for item in reversed(server.events[before:]) if item != "CANCEL"), None), "Reading control")
                    if text == "Automatic spell checking checked":
                        break
                else:
                    raise AssertionError("Spellcheck checkbox not found")
                key("space")
                save_menu()
                assert tomllib.loads((root / "settings.toml").read_text())["reading"]["spellcheck"] is False
                key("Insert+q")
                restored()
                start = len(server.events)
                restart(spellMode)
                spoken("prompt", start)
                start = len(server.events)
                xdo("type", "--delay", "50", "helo ")
                wait_for(lambda: recorded() == b"helo ", "saved spellcheck off typing")
                time.sleep(0.2)
                assert "misspelled" not in server.events[start:], server.events[start:]
                # Manual checking and the shared exception list remain available.
                start = len(server.events)
                key("Insert+s")
                spoken("misspelled", start)
                key("Right", "Tab", "Tab", "Tab")
                xdo("type", "--delay", "30", "fen")
                key("Delete")
                wait_for(lambda: json.loads(exceptionsPath.read_text()) == [], "persisted exception review/removal after restart")
                key("Escape", "Insert+q")
                restored()
            (root / "settings.toml").write_bytes(originalSettings)
            start = len(server.events)
            restart("spellcheck-missing")
            spoken("prompt", start)
            key("Insert+s")
            spoken("dictionary for zz line ZZ is unavailable", start)
            key("Escape", "Insert+q")
            restored()
            print("PASS: spellcheck in both layouts, real Enchant suggestions/filter/copy, review source, automatic feedback, PATH/builtins without execution, add/delete/undo/copy, exception persistence, saved disabled startup, manual menu while disabled and missing dictionary")

            # Simulate an absent library at the actual dlopen boundary, without
            # changing the host installation or injecting a fake Go dictionary.
            dependencyInfo = subprocess.check_output(["readelf", "-d", os.environ.get("FENRIR_TEST_BINARY", str(Path(script).parents[1] / "fenrir"))])
            assert b"libenchant" not in dependencyInfo, dependencyInfo
            subprocess.run(["cc", "-shared", "-fPIC", "-o", str(root / "no-enchant.so"),
                            str(Path(script).with_name("enchant_unavailable.c")), "-ldl"], check=True)
            subprocess.run(["cc", "-shared", "-fPIC", "-x", "c", "-", "-o", str(root / "incomplete-enchant.so")],
                           input="int fixtureStub;\n", text=True, check=True)
            for unavailableMode in ["spellcheck-no-enchant", "spellcheck-no-enchant-laptop", "spellcheck-no-enchant-incomplete"]:
                (root / "settings.toml").write_bytes(originalSettings)
                start = len(server.events)
                state = restart(unavailableMode)
                spoken("prompt", start)  # Reader and child shell actually started.
                start = len(server.events)
                xdo("type", "--delay", "50", "helo ")
                wait_for(lambda: recorded() == b"helo ", "typing without Enchant")
                time.sleep(0.2)
                assert "misspelled" not in server.events[start:], server.events[start:]
                start = len(server.events)
                key("Insert+s")
                reason = "has an incompatible interface" if unavailableMode.endswith("incomplete") else "could not be loaded"
                spoken("Spell checking is unavailable: Enchant 2 " + reason, start)
                key("Right", "Tab", "Return")
                spoken("helo added to dictionary", start)
                wait_for(lambda: json.loads(exceptionsPath.read_text()) == ["helo"], "exceptions usable without Enchant")
                key("Tab", "Tab", "Return")
                spoken("Added helo to clipboard", start)
                start = len(server.events)
                key("Insert+s")
                spoken("Spell checking is unavailable: Enchant 2 " + reason, start)
                key("Right", "Tab", "Tab", "Tab", "Delete")
                wait_for(lambda: json.loads(exceptionsPath.read_text()) == [], "remove exception without Enchant")
                key("Escape")
                assert recorded() == b"helo ", recorded()
                start = len(server.events)
                key("Insert+i" if unavailableMode.endswith("laptop") else "KP_Up")
                spoken("prompt", start)
                assert json.loads((root / "started").read_text())["pid"] == state["pid"]
                key("Insert+q")
                restored()
            print("PASS: missing Enchant in both layouts and incompatible Enchant ABI preserve startup, typing/review, unavailable announcement, exception add/copy/remove, capture cleanup and terminal restoration")

            for layout in ["custom", "laptop"]:
                indentationMode = "indentation-laptop" if layout == "laptop" else "indentation"
                indentationSettings = originalSettings + f'[keyboard]\nlayout="{keyboardDir / (layout + ".toml")}"\n'.encode()
                (root / "settings.toml").write_bytes(indentationSettings)
                start = len(server.events)
                restart(indentationMode)
                spoken("root", start)
                for chord, expected in [
                    ("Insert+ctrl+Right", "Reading. Punctuation level some"),
                    ("Insert+Right", "Indentation none"),
                    ("Insert+Up", "speech"),
                ]:
                    start = len(server.events)
                    key(chord)
                    spoken(expected, start)
                nextLine = "KP_Prior" if layout == "custom" else "Insert+o"
                currentLine = "KP_Up" if layout == "custom" else "Insert+i"
                for expected, indent in [("child", "indented 4"), ("peer", None), ("blank", None), ("deeper", "indented 8"), ("root again", "indented 0")]:
                    start = len(server.events)
                    key(nextLine)
                    spoken(expected, start)
                    if indent:
                        spoken(indent, start)
                    else:
                        assert not [item for item in server.events[start:] if item.startswith("indented ")], server.events[start:]
                start = len(server.events)
                key(currentLine)
                spoken("root again", start)
                assert not [item for item in server.events[start:] if item.startswith("indented ")]
                # With sound disabled in the fixture, beeps fall back to speech.
                for chord, expected in [("Insert+Up", "beeps"), ("Insert+Up", "speech and beeps"), ("Insert+Up", "none"), ("Insert+Down", "speech and beeps")]:
                    start = len(server.events)
                    key(chord)
                    spoken(expected, start)
                start = len(server.events)
                key("Insert+ctrl+s")
                spoken("Settings saved.", start)
                assert tomllib.loads((root / "settings.toml").read_text())["reading"]["indentation"] == "both"
                assert recorded() == b"", recorded()
                key("Insert+q")
                restored()
                start = len(server.events)
                restart(indentationMode)
                spoken("root", start)
                start = len(server.events)
                key(nextLine)
                spoken("indented 4", start)
                spoken("child", start)
                assert recorded() == b"", recorded()
                key("Insert+q")
                restored()
            (root / "settings.toml").write_bytes(settingsBefore)
            print("PASS: desktop/laptop indentation quick modes, review increases/dedents, blank and same-level suppression, sound-disabled fallback, save/restart and no PTY chord bytes")

            for layoutMode in ["fixture", "laptop"]:
                (root / "settings.toml").write_bytes(originalSettings)
                start = len(server.events)
                restart(layoutMode)
                spoken("prompt", start)

                def processed_speech(expected, start):
                    wait_for(lambda: any(" ".join(item.split()) == expected for item in server.events[start:]),
                             f"processed speech {expected!r}; recent={server.events[-8:]}")

                def open_reading():
                    start = len(server.events)
                    key("Insert+f" if layoutMode == "laptop" else "Insert+g")
                    spoken("Fenrir Menu.", start)
                    for _ in range(8):
                        before = len(server.events)
                        key("Right")
                        text = wait_for(lambda: next((item for item in reversed(server.events[before:])
                                                     if item != "CANCEL"), None), "settings tab")
                        if text == "Reading tab":
                            return
                    raise AssertionError("Reading tab not found")

                def focus_control(expected):
                    for _ in range(48):
                        before = len(server.events)
                        key("Tab")
                        text = wait_for(lambda: next((item for item in reversed(server.events[before:])
                                                     if item != "CANCEL"), None), "text processing control")
                        if text == expected:
                            return
                    raise AssertionError("Control not found: " + expected)

                start = len(server.events)
                say_remote(":) :) #####")
                processed_speech("smile smile hash hash hash hash hash", start)
                open_reading()
                focus_control("Repeated symbols unchecked")
                key("space")
                save_menu()
                start = len(server.events)
                say_remote(":) :) #####")
                processed_speech("smile smile 5 number", start)
                start = len(server.events)
                emit_output(b"\x1b[2J\x1b[H:) :) #####\x1b[1;1H")
                processed_speech("smile smile 5 number", start)
                start = len(server.events)
                key("Insert+i" if layoutMode == "laptop" else "KP_Up")
                processed_speech("smile smile 5 number", start)
                open_reading()
                focus_control("Emoticons checked")
                key("space", "Escape")
                start = len(server.events)
                say_remote(":) :) #####")
                processed_speech("smile smile 5 number", start)
                open_reading()
                focus_control("Emoticons checked")
                key("space")
                focus_control("Repeated symbols minimum length 4")
                key("Up")
                save_menu()
                saved = tomllib.loads((root / "settings.toml").read_text())["reading"]
                assert saved["emoticons"] is False and saved["repeated_symbols"] is True and saved["repeated_symbols_min"] == 5, saved
                start = len(server.events)
                say_remote(":) :) #####")
                processed_speech(": : 5 number", start)
                assert recorded() == b"", recorded()
                key("Insert+q")
                restored()
                start = len(server.events)
                restart(layoutMode)
                spoken("prompt", start)
                start = len(server.events)
                say_remote(":) :) ##### ####")
                processed_speech(": : 5 number hash hash hash hash", start)
                key("Insert+q")
                restored()
            (root / "settings.toml").write_bytes(settingsBefore)
            print("PASS: desktop/laptop emoticon adjacency, optional repeated-symbol summaries, automatic output, review, self-voice, form Cancel/OK, minimum length, save/restart and no PTY chord bytes")

            for layout in ["custom", "laptop"]:
                layoutPath = keyboardDir / (layout + ".toml")
                # End the earlier remapping trial and restore the new desktop
                # command; laptop retains its bundled Fenrir+A binding.
                layoutPath.write_text(layoutPath.read_text().replace(
                    'keys=["KPMINUS"]\ncommand="current_quick_menu_value"',
                    'keys=["KPMINUS"]\ncommand="attribute_cursor"'))
                attributeMode = "attributes-laptop" if layout == "laptop" else "attributes"
                (root / "settings.toml").write_bytes(originalSettings + (
                    '[reading]\npunctuation_level="none"\n'
                    'attribute_format="fenrirFGColor,fenrirBGColor,fenrirBold,fenrirUnderline,fenrirBlink"\n'
                    f'[keyboard]\nlayout="{layoutPath}"\n').encode())
                start = len(server.events)
                restart(attributeMode)
                spoken("root", start)
                toggleKey = "Insert+KP_Subtract"
                nextLine = "KP_Prior" if layout == "custom" else "Insert+o"
                attributeKey = "KP_Subtract" if layout == "custom" else "Insert+Shift_L+a"
                followKey = "Insert+KP_Delete" if layout == "custom" else "Insert+slash"
                start = len(server.events)
                key(toggleKey)
                spoken("announcement of attributes enabled", start)
                start = len(server.events)
                key(nextLine)
                spoken("has attribute", start)
                start = len(server.events)
                key("Insert+ctrl+s")
                spoken("Settings saved.", start)
                assert tomllib.loads((root / "settings.toml").read_text())["reading"]["attributes"] == "none"
                assert recorded() == b"", recorded()
                key("Insert+q")
                restored()
                start = len(server.events)
                restart(attributeMode)
                spoken("root", start)
                start = len(server.events)
                key(nextLine)
                spoken("styled", start)
                assert not [item for item in server.events[start:] if "has attribute" in item or "red,blue" in item]
                start = len(server.events)
                key(attributeKey)
                spoken("red,blue,bold,underline,blink", start)
                start = len(server.events)
                key(followKey)
                spoken("Exiting Review Mode", start)
                for chord, expected in [("Insert+ctrl+Right", "Reading. Punctuation level none"),
                                        ("Insert+Right", "Indentation none"), ("Insert+Right", "Attributes none")]:
                    start = len(server.events)
                    key(chord)
                    spoken(expected, start)
                start = len(server.events)
                key("Insert+Up")
                spoken("speech", start)
                nextLine = "KP_Prior" if layout == "custom" else "Insert+o"
                currentLine = "KP_Up" if layout == "custom" else "Insert+i"
                attributeKey = "KP_Subtract" if layout == "custom" else "Insert+Shift_L+a"
                followKey = "Insert+KP_Delete" if layout == "custom" else "Insert+slash"
                start = len(server.events)
                key(nextLine)
                spoken("red,blue,bold,underline,blink", start)
                spoken("styled", start)
                for chord, expected in [(currentLine, "styled"), (nextLine, "peer")]:
                    start = len(server.events)
                    key(chord)
                    spoken(expected, start)
                    assert not [item for item in server.events[start:] if "red,blue" in item], server.events[start:]
                for _ in range(2):
                    start = len(server.events)
                    key(attributeKey)
                    spoken("red,blue,bold,underline,blink", start)
                start = len(server.events)
                key(followKey)
                spoken("Exiting Review Mode", start)
                # Redraw the same text under a stationary application cursor.
                (root / "prompt-output").write_bytes(b"\x1b[H\x1b[1;4;5;31;44mroot\x1b[0m\x1b[H")
                start = len(server.events)
                os.kill(int((root / "shell-pid").read_text()), signal.SIGUSR1)
                spoken("red,blue,bold,underline,blink", start)
                # Beeps use the presence announcement when sound is disabled.
                start = len(server.events)
                key("Insert+Up")
                spoken("beeps", start)
                key(nextLine)  # Same style: no repeated attribute feedback.
                start = len(server.events)
                key(nextLine)
                spoken("peer", start)
                assert not [item for item in server.events[start:] if "has attribute" in item]
                key(nextLine)  # Defaults: no misleading presence sound.
                previousLine = "KP_Home" if layout == "custom" else "Insert+u"
                start = len(server.events)
                key(previousLine)
                spoken("has attribute", start)
                start = len(server.events)
                key("Insert+Up")
                spoken("speech and beeps", start)
                start = len(server.events)
                key(toggleKey)
                spoken("announcement of attributes disabled", start)
                start = len(server.events)
                key("Insert+space")
                spoken("Attributes speech and beeps", start)
                key(nextLine)
                start = len(server.events)
                key(previousLine)
                spoken("peer", start)
                assert not [item for item in server.events[start:] if "red,blue" in item or "has attribute" in item]
                start = len(server.events)
                key("Insert+ctrl+s")
                spoken("Settings saved.", start)
                savedReading = tomllib.loads((root / "settings.toml").read_text())["reading"]
                assert savedReading["attributes"] == "both", savedReading
                assert savedReading["attribute_format"].startswith("fenrirFGColor,"), savedReading
                assert recorded() == b"", recorded()
                key("Insert+q")
                restored()
                start = len(server.events)
                restart(attributeMode)
                spoken("root", start)
                start = len(server.events)
                key(nextLine)
                spoken("red,blue,bold,underline,blink", start)
                assert recorded() == b"", recorded()
                key("Insert+q")
                restored()
            (root / "settings.toml").write_bytes(settingsBefore)
            print("PASS: desktop/laptop attribute report, temporary toggle on/off, saved off/on defaults, unrelated quick activity, style-only changes, same-style suppression, quick modes, sound fallback, save/restart and no chord bytes in PTY")

            regionSettingsBefore = (root / "settings.toml").read_bytes()
            for layout in ["custom", "laptop"]:
                (root / "settings.toml").write_bytes(originalSettings +
                    b'[keyboard]\ncharacter_echo=true\nword_echo=false\n[reading]\npunctuation_level="none"\nspellcheck=false\n')
                start = len(server.events)
                restart("regions-laptop" if layout == "laptop" else "regions")
                spoken("compose", start)
                wait_for(lambda: (root / "shell-pid").exists(), "region shell ready")
                start = len(server.events)
                key("Insert+Shift_L+v")
                spoken("Fenrir screen reader version " + cliVersion, start)
                assert recorded() == b"", recorded()
                nextLine = "KP_Prior" if layout == "custom" else "Insert+o"
                lineStart = "Insert+KP_Left" if layout == "custom" else "Insert+Shift_L+j"
                followCursor = "Insert+KP_Delete" if layout == "custom" else "Insert+slash"
                readScreen = "Insert+KP_Begin" if layout == "custom" else "Insert+Shift_L+k"
                windowKey = "Insert+KP_Divide" if layout == "custom" else "Insert+ctrl+8"
                start = len(server.events)
                key("Insert+1")
                spoken("Live region 1 not set", start)
                key(nextLine, lineStart, "Insert+x")
                start = len(server.events)
                key("Insert+b")
                spoken("Live region 1 set", start)
                start = len(server.events)
                key("Insert+Shift_L+b")
                spoken("Live region 1", start)
                spoken("end of line", start)
                key(followCursor)
                start = len(server.events)
                key("x")
                wait_for(lambda: recorded() == b"x", "typing with ruler")
                spoken("x", start)
                time.sleep(0.2)
                assert [item for item in server.events[start:] if item != "CANCEL"] == ["x"], server.events[start:]
                start = len(server.events)
                emit_output(b"\x1b7\x1b[2;1H\x1b[2Kruler ten\x1b8")
                time.sleep(0.2)
                assert not [item for item in server.events[start:] if item != "CANCEL"], server.events[start:]
                key("Insert+1")
                spoken("ruler ten", start)
                start = len(server.events)
                key(readScreen)
                spoken("ruler ten", start)
                start = len(server.events)
                key("Insert+Shift_L+1")
                spoken("Live region 1 cleared", start)
                start = len(server.events)
                key("Insert+1")
                spoken("Live region 1 not set", start)
                start = len(server.events)
                emit_output(b"\x1b7\x1b[2;1H\x1b[2Kruler eleven\x1b8")
                spoken("eleven", start)
                # Window marks are detached from the unchanged application
                # cursor. Top-left to the final character of the first row.
                key("Insert+KP_Home" if layout == "custom" else "Insert+Shift_L+u", lineStart, "Insert+x")
                key("Insert+KP_Right" if layout == "custom" else "Insert+Shift_L+l", "Insert+x")
                start = len(server.events)
                key(windowKey)
                spoken("Window Mode on for terminal", start)
                start = len(server.events)
                emit_output(b"\x1b7\x1b[2;1H\x1b[2Kruler twelve\x1b8")
                time.sleep(0.2)
                assert not [item for item in server.events[start:] if item != "CANCEL"], server.events[start:]
                start = len(server.events)
                key(readScreen)
                spoken("ruler twelve", start)
                start = len(server.events)
                key(windowKey, windowKey)
                spoken("Window Mode off for terminal", start)
                start = len(server.events)
                key("Insert+ctrl+Shift_L+b")
                spoken("Reading regions cleared", start)
                assert recorded() == b"x", recorded()
                key("Insert+q")
                restored()
            (root / "settings.toml").write_bytes(regionSettingsBefore)
            print("PASS: desktop/laptop live-region ruler filtering preserves concurrent typing, latest reads, unrestricted review, listing, individual clearing, reading windows, double-press clear, clear-all and no shortcut bytes in PTY")

            restart("shell")
            spoken("fixture")
            # A real interactive shell exercises controlling-terminal job
            # control, rather than only a raw byte fixture.
            xdo("type", "--delay", "1", "sleep 5")
            key("Return")
            time.sleep(0.1)
            key("ctrl+c")
            xdo("type", "--delay", "1", f"echo shell-ok > {root}/shell-result")
            key("Return")
            wait_for(lambda: (root / "shell-result").exists(), "shell after Ctrl+C", timeout=2)
            assert (root / "shell-result").read_text().strip() == "shell-ok"
            xdo("type", "--delay", "1", "exit")
            key("Return")
            restored()
            print("PASS: real interactive shell, child Ctrl+C, subsequent command and normal shell exit")

            restart("failure")
            restored(1)
            assert "start PTY shell" in (root / "reader-errors").read_text()
            print("PASS: partial startup failure restores terminal attributes and flags")

            state = restart("signal")
            wait_for(lambda: (root / "size").exists(), "signal fixture ready")
            keyboard.event("Insert", True)
            os.kill(state["pid"], signal.SIGTERM)
            restored()
            keyboard.event("Insert", False)
            timing = (root / "timing.log").read_text()
            assert 'msg="reader starting"' in timing, timing[-1000:]
            assert 'msg="reader received signal" signal=terminated' in timing, timing[-1000:]
            assert 'msg="reader stopped" pid=' in timing, timing[-1000:]
            print("PASS: SIGTERM with a held reader modifier releases input and restores terminal")
            assert not server.errors, server.errors
        except BaseException:
            print("SSIP events:", server.events[-20:], file=sys.stderr)
            if "window" in locals():
                print(subprocess.run(["xwininfo", "-id", window, "-tree", "-events"], capture_output=True, text=True).stdout, file=sys.stderr)
                print("focus:", subprocess.run(["xdotool", "getwindowfocus"], capture_output=True, text=True).stdout, file=sys.stderr)
            for name in ["started", "finished", "size", "reader-errors", "timing.log"]:
                if (root / name).exists():
                    print(name + ":", (root / name).read_text()[-6000:], file=sys.stderr)
            raise
        finally:
            for process in reversed(processes):
                if process.poll() is None:
                    process.terminate()
                try:
                    process.wait(timeout=2)
                except subprocess.TimeoutExpired:
                    process.kill()
                    process.wait()
            server.close()
            keyboard.close()


if __name__ == "__main__":
    if len(sys.argv) > 1 and sys.argv[1] == "--fixture-shell":
        fixture_shell()
    elif len(sys.argv) > 1 and sys.argv[1] == "--outer":
        outer_terminal()
    else:
        main()
