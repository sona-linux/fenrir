import os
import select
import termios
import time
from unittest.mock import ANY
from unittest.mock import Mock

import pytest

from fenrirscreenreader.speechDriver import dectalkDriver
from fenrirscreenreader.speechDriver import doubletalkDriver
from fenrirscreenreader.speechDriver import litetalkDriver
from fenrirscreenreader.speechDriver import tripletalkDriver


def build_environment(device):
    settings_manager = Mock()
    settings_manager.get_setting.side_effect = (
        lambda section, setting: device
        if (section, setting) == ("speech", "hardware_device")
        else ""
    )
    settings_manager.get_setting_as_int.side_effect = (
        lambda section, setting: 9600
        if (section, setting) == ("speech", "hardware_baud_rate")
        else 0
    )
    return {
        "runtime": {
            "SettingsManager": settings_manager,
            "DebugManager": Mock(),
        }
    }


def read_available(fd, expected_length, timeout=1.0):
    deadline = time.monotonic() + timeout
    data = b""
    while len(data) < expected_length and time.monotonic() < deadline:
        readable, _, _ = select.select([fd], [], [], 0.05)
        if readable:
            data += os.read(fd, 1024)
    return data


@pytest.fixture
def serial_pair():
    master_fd, slave_fd = os.openpty()
    try:
        yield master_fd, os.ttyname(slave_fd)
    finally:
        os.close(master_fd)
        os.close(slave_fd)


def initialized_driver(driver_class, serial_pair):
    master_fd, slave_name = serial_pair
    speech_driver = driver_class.driver()
    speech_driver.initialize(build_environment(slave_name))
    assert speech_driver._is_initialized
    return speech_driver, master_fd


def test_dectalk_driver_speaks_printable_text(serial_pair):
    speech_driver, master_fd = initialized_driver(dectalkDriver, serial_pair)
    try:
        speech_driver.speak("Hello\nworld ☃")
        assert read_available(master_fd, 13) == b"Hello world  \x01"
    finally:
        speech_driver.shutdown()


def test_dectalk_driver_writes_settings_and_cancel(serial_pair):
    speech_driver, master_fd = initialized_driver(dectalkDriver, serial_pair)
    try:
        speech_driver.set_rate(1.0)
        speech_driver.set_pitch(0.0)
        speech_driver.set_volume(0.5)
        speech_driver.cancel()
        assert read_available(master_fd, 33) == (
            b"[:ra 650][:dv ap 50][:vo 50]\x18"
        )
    finally:
        speech_driver.shutdown()


def test_litetalk_driver_speaks_printable_text(serial_pair):
    speech_driver, master_fd = initialized_driver(litetalkDriver, serial_pair)
    try:
        speech_driver.speak("Ready")
        assert read_available(master_fd, 6) == b"Ready\r"
    finally:
        speech_driver.shutdown()


def test_litetalk_driver_writes_settings_and_cancel(serial_pair):
    speech_driver, master_fd = initialized_driver(litetalkDriver, serial_pair)
    try:
        speech_driver.set_rate(1.0)
        speech_driver.set_pitch(0.0)
        speech_driver.set_volume(0.5)
        speech_driver.cancel()
        assert read_available(master_fd, 9) == b"\x019S\x010P\x014V\x18"
    finally:
        speech_driver.shutdown()


def test_configured_device_supports_classic_serial(
    monkeypatch, serial_pair
):
    master_fd, slave_name = serial_pair

    def fake_glob(pattern):
        if pattern == "/dev/ttyS*":
            return [slave_name]
        return []

    monkeypatch.setattr(
        "fenrirscreenreader.speechDriver.hardwareSerialDriver.glob.glob",
        fake_glob,
    )
    speech_driver = litetalkDriver.driver()
    speech_driver.initialize(build_environment(slave_name))
    try:
        assert speech_driver.device == slave_name
        speech_driver.speak("Serial")
        assert read_available(master_fd, 7) == b"Serial\r"
    finally:
        speech_driver.shutdown()


def test_configured_device_strips_inline_comment(serial_pair):
    master_fd, slave_name = serial_pair
    device_setting = f"{slave_name} # built-in serial port"
    speech_driver = litetalkDriver.driver()
    speech_driver.initialize(build_environment(device_setting))
    try:
        assert speech_driver.device == slave_name
        speech_driver.speak("Specific")
        assert read_available(master_fd, 9) == b"Specific\r"
    finally:
        speech_driver.shutdown()


def test_auto_device_detection_prefers_probe_response(monkeypatch):
    opened_ports = []
    closed_ports = []
    writes = {}

    monkeypatch.setattr(
        "fenrirscreenreader.speechDriver.hardwareSerialDriver.glob.glob",
        lambda pattern: ["/dev/ttyUSB0", "/dev/ttyUSB1"]
        if pattern == "/dev/ttyUSB*"
        else [],
    )

    def fake_open(device, flags):
        port = 100 + len(opened_ports)
        opened_ports.append((device, port))
        return port

    def fake_write(port, data):
        writes.setdefault(port, b"")
        writes[port] += data
        return len(data)

    def fake_select(readable, writable, exceptional, timeout):
        port = readable[0]
        if timeout == 0:
            return [], writable, exceptional
        assert timeout == 3.5
        if port == 101 and writes.get(port) == b"\x01I":
            return readable, writable, exceptional
        return [], writable, exceptional

    def fake_read(port, size):
        if port == 101:
            return b"RPItalk 1.3\r"
        return b""

    monkeypatch.setattr(
        "fenrirscreenreader.speechDriver.hardwareSerialDriver.os.open",
        fake_open,
    )
    monkeypatch.setattr(
        "fenrirscreenreader.speechDriver.hardwareSerialDriver.os.close",
        lambda port: closed_ports.append(port),
    )
    monkeypatch.setattr(
        "fenrirscreenreader.speechDriver.hardwareSerialDriver.os.write",
        fake_write,
    )
    monkeypatch.setattr(
        "fenrirscreenreader.speechDriver.hardwareSerialDriver.os.read",
        fake_read,
    )
    monkeypatch.setattr(
        "fenrirscreenreader.speechDriver.hardwareSerialDriver.select.select",
        fake_select,
    )
    monkeypatch.setattr(
        "fenrirscreenreader.speechDriver.hardwareSerialDriver.termios.tcgetattr",
        lambda port: [0, 0, 0, 0, 0, 0, [0] * 32],
    )
    monkeypatch.setattr(
        "fenrirscreenreader.speechDriver.hardwareSerialDriver.termios.tcsetattr",
        lambda port, when, attrs: None,
    )
    monkeypatch.setattr(
        "fenrirscreenreader.speechDriver.hardwareSerialDriver.tty.setraw",
        lambda port: None,
    )

    speech_driver = litetalkDriver.driver()
    speech_driver.initialize(build_environment("auto"))
    try:
        assert opened_ports == [("/dev/ttyUSB0", 100), ("/dev/ttyUSB1", 101)]
        assert writes == {100: b"\x01I", 101: b"\x01I"}
        assert closed_ports == [100]
        assert speech_driver.device == "/dev/ttyUSB1"
    finally:
        speech_driver.shutdown()


def test_auto_device_detection_fails_without_probe_response(
    monkeypatch
):
    opened_ports = []
    closed_ports = []

    monkeypatch.setattr(
        "fenrirscreenreader.speechDriver.hardwareSerialDriver.glob.glob",
        lambda pattern: ["/dev/ttyUSB0", "/dev/ttyUSB1"]
        if pattern == "/dev/ttyUSB*"
        else [],
    )
    monkeypatch.setattr(
        "fenrirscreenreader.speechDriver.hardwareSerialDriver.os.open",
        lambda device, flags: opened_ports.append(device) or len(opened_ports),
    )
    monkeypatch.setattr(
        "fenrirscreenreader.speechDriver.hardwareSerialDriver.os.close",
        lambda port: closed_ports.append(port),
    )
    monkeypatch.setattr(
        "fenrirscreenreader.speechDriver.hardwareSerialDriver.os.write",
        lambda port, data: len(data),
    )
    monkeypatch.setattr(
        "fenrirscreenreader.speechDriver.hardwareSerialDriver.select.select",
        lambda readable, writable, exceptional, timeout: (
            [],
            writable,
            exceptional,
        ),
    )
    monkeypatch.setattr(
        "fenrirscreenreader.speechDriver.hardwareSerialDriver.termios.tcgetattr",
        lambda port: [0, 0, 0, 0, 0, 0, [0] * 32],
    )
    monkeypatch.setattr(
        "fenrirscreenreader.speechDriver.hardwareSerialDriver.termios.tcsetattr",
        lambda port, when, attrs: None,
    )
    monkeypatch.setattr(
        "fenrirscreenreader.speechDriver.hardwareSerialDriver.tty.setraw",
        lambda port: None,
    )

    speech_driver = litetalkDriver.driver()
    with pytest.raises(RuntimeError, match="hardware speech device"):
        speech_driver.initialize(build_environment("auto"))

    assert opened_ports == ["/dev/ttyUSB0", "/dev/ttyUSB1"]
    assert closed_ports == [1, 2]
    assert speech_driver.device == "auto"


def test_auto_device_detection_deduplicates_serial_by_id(monkeypatch):
    opened_devices = []

    def fake_glob(pattern):
        if pattern == "/dev/serial/by-id/*":
            return ["/dev/serial/by-id/modem0"]
        if pattern == "/dev/ttyUSB*":
            return ["/dev/ttyUSB0"]
        return []

    def fake_realpath(path):
        if path in ("/dev/serial/by-id/modem0", "/dev/ttyUSB0"):
            return "/dev/ttyUSB0"
        return path

    monkeypatch.setattr(
        "fenrirscreenreader.speechDriver.hardwareSerialDriver.glob.glob",
        fake_glob,
    )
    monkeypatch.setattr(
        "fenrirscreenreader.speechDriver.hardwareSerialDriver.os.path.realpath",
        fake_realpath,
    )
    monkeypatch.setattr(
        "fenrirscreenreader.speechDriver.hardwareSerialDriver.os.open",
        lambda device, flags: opened_devices.append(device)
        or len(opened_devices),
    )
    monkeypatch.setattr(
        "fenrirscreenreader.speechDriver.hardwareSerialDriver.os.close",
        lambda port: None,
    )
    monkeypatch.setattr(
        "fenrirscreenreader.speechDriver.hardwareSerialDriver.os.write",
        lambda port, data: len(data),
    )
    monkeypatch.setattr(
        "fenrirscreenreader.speechDriver.hardwareSerialDriver.select.select",
        lambda readable, writable, exceptional, timeout: (
            [],
            writable,
            exceptional,
        ),
    )
    monkeypatch.setattr(
        "fenrirscreenreader.speechDriver.hardwareSerialDriver.termios.tcgetattr",
        lambda port: [0, 0, 0, 0, 0, 0, [0] * 32],
    )
    monkeypatch.setattr(
        "fenrirscreenreader.speechDriver.hardwareSerialDriver.termios.tcsetattr",
        lambda port, when, attrs: None,
    )
    monkeypatch.setattr(
        "fenrirscreenreader.speechDriver.hardwareSerialDriver.tty.setraw",
        lambda port: None,
    )

    speech_driver = litetalkDriver.driver()
    with pytest.raises(RuntimeError, match="hardware speech device"):
        speech_driver.initialize(build_environment("auto"))

    assert opened_devices == ["/dev/serial/by-id/modem0"]


def test_auto_device_detection_skips_termios_failures(monkeypatch):
    opened_ports = []
    closed_ports = []

    monkeypatch.setattr(
        "fenrirscreenreader.speechDriver.hardwareSerialDriver.glob.glob",
        lambda pattern: ["/dev/ttyUSB0", "/dev/ttyUSB1"]
        if pattern == "/dev/ttyUSB*"
        else [],
    )

    def fake_open(device, flags):
        port = 100 + len(opened_ports)
        opened_ports.append((device, port))
        return port

    def fake_tcgetattr(port):
        if port == 100:
            raise termios.error(5, "Input/output error")
        return [0, 0, 0, 0, 0, 0, [0] * 32]

    monkeypatch.setattr(
        "fenrirscreenreader.speechDriver.hardwareSerialDriver.os.open",
        fake_open,
    )
    monkeypatch.setattr(
        "fenrirscreenreader.speechDriver.hardwareSerialDriver.os.close",
        lambda port: closed_ports.append(port),
    )
    monkeypatch.setattr(
        "fenrirscreenreader.speechDriver.hardwareSerialDriver.os.write",
        lambda port, data: len(data),
    )
    monkeypatch.setattr(
        "fenrirscreenreader.speechDriver.hardwareSerialDriver.select.select",
        lambda readable, writable, exceptional, timeout: (
            [],
            writable,
            exceptional,
        ),
    )
    monkeypatch.setattr(
        "fenrirscreenreader.speechDriver.hardwareSerialDriver.termios.tcgetattr",
        fake_tcgetattr,
    )
    monkeypatch.setattr(
        "fenrirscreenreader.speechDriver.hardwareSerialDriver.termios.tcsetattr",
        lambda port, when, attrs: None,
    )
    monkeypatch.setattr(
        "fenrirscreenreader.speechDriver.hardwareSerialDriver.tty.setraw",
        lambda port: None,
    )

    speech_driver = litetalkDriver.driver()
    with pytest.raises(RuntimeError, match="hardware speech device"):
        speech_driver.initialize(build_environment("auto"))

    assert opened_ports == [("/dev/ttyUSB0", 100), ("/dev/ttyUSB1", 101)]
    assert closed_ports == [100, 101]
    assert speech_driver.device == "auto"


def test_auto_device_detection_fails_when_no_serial_device(monkeypatch):
    monkeypatch.setattr(
        "fenrirscreenreader.speechDriver.hardwareSerialDriver.glob.glob",
        lambda pattern: [],
    )
    speech_driver = litetalkDriver.driver()

    with pytest.raises(RuntimeError, match="hardware speech device"):
        speech_driver.initialize(build_environment("auto"))

    debug_manager = speech_driver.env["runtime"]["DebugManager"]
    debug_manager.write_debug_out.assert_called_with(
        "Hardware speech device not found",
        ANY,
        on_any_level=True,
    )


def test_hardware_driver_retries_partial_serial_writes(monkeypatch):
    speech_driver = litetalkDriver.driver()
    speech_driver.env = build_environment("/dev/ttyUSB0")
    speech_driver.serial_port = 12
    written_chunks = []

    def fake_write(port, data):
        assert port == 12
        chunk = data[:2]
        written_chunks.append(chunk)
        return len(chunk)

    monkeypatch.setattr(
        "fenrirscreenreader.speechDriver.hardwareSerialDriver.os.write",
        fake_write,
    )

    speech_driver._write_bytes(b"abcdef", "speech")

    assert written_chunks == [b"ab", b"cd", b"ef"]


@pytest.mark.parametrize("driver_class", [doubletalkDriver, tripletalkDriver])
def test_litetalk_compatible_alias_drivers(driver_class, serial_pair):
    speech_driver, master_fd = initialized_driver(driver_class, serial_pair)
    try:
        speech_driver.speak("Alias")
        speech_driver.set_rate(1.0)
        assert read_available(master_fd, 10) == b"\x019SAlias\r"
    finally:
        speech_driver.shutdown()


def test_hardware_driver_ignores_empty_and_non_string_text(serial_pair):
    speech_driver, master_fd = initialized_driver(dectalkDriver, serial_pair)
    try:
        speech_driver.speak("")
        speech_driver.speak(None)
        assert read_available(master_fd, 1, timeout=0.2) == b""
    finally:
        speech_driver.shutdown()
