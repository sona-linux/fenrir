#!/usr/bin/env python3
# -*- coding: utf-8 -*-

# Fenrir TTY screen reader
# By Chrys, Storm Dragon, and contributors.

import os
import sys
import time

from fenrirscreenreader.core import debug
from fenrirscreenreader.core.eventData import FenrirEventType
from fenrirscreenreader.core.inputDriver import InputDriver as inputDriver

try:
    from Xlib import X
    from Xlib import XK
    from Xlib import display
    from Xlib.error import BadAccess
    from Xlib.error import BadWindow
except Exception as x_error:
    X = None
    XK = None
    display = None
    BadAccess = Exception
    BadWindow = Exception
    _x_error = x_error
else:
    _x_error = None


def build_keysym_name_map():
    if XK is None:
        return {}
    names = {}
    for attr_name in dir(XK):
        if not attr_name.startswith("XK_"):
            continue
        value = getattr(XK, attr_name)
        if not isinstance(value, int):
            continue
        names.setdefault(value, attr_name[3:])
    return names


KEYSYM_NAME_MAP = build_keysym_name_map()


class X11DriverError(RuntimeError):
    pass


class driver(inputDriver):
    """X11 terminal-scoped keyboard input driver."""

    key_name_overrides = {
        "BackSpace": "KEY_BACKSPACE",
        "Return": "KEY_ENTER",
        "ISO_Enter": "KEY_ENTER",
        "Tab": "KEY_TAB",
        "Escape": "KEY_ESC",
        "space": "KEY_SPACE",
        "minus": "KEY_MINUS",
        "-": "KEY_MINUS",
        "underscore": "KEY_MINUS",
        "_": "KEY_MINUS",
        "equal": "KEY_EQUAL",
        "=": "KEY_EQUAL",
        "plus": "KEY_EQUAL",
        "+": "KEY_EQUAL",
        "bracketleft": "KEY_LEFTBRACE",
        "[": "KEY_LEFTBRACE",
        "bracketright": "KEY_RIGHTBRACE",
        "]": "KEY_RIGHTBRACE",
        "backslash": "KEY_BACKSLASH",
        "\\": "KEY_BACKSLASH",
        "semicolon": "KEY_SEMICOLON",
        ";": "KEY_SEMICOLON",
        "apostrophe": "KEY_APOSTROPHE",
        "'": "KEY_APOSTROPHE",
        "grave": "KEY_GRAVE",
        "`": "KEY_GRAVE",
        "comma": "KEY_COMMA",
        ",": "KEY_COMMA",
        "period": "KEY_DOT",
        ".": "KEY_DOT",
        "slash": "KEY_SLASH",
        "/": "KEY_SLASH",
        "Shift_L": "KEY_LEFTSHIFT",
        "Shift_R": "KEY_RIGHTSHIFT",
        "Control_L": "KEY_LEFTCTRL",
        "Control_R": "KEY_RIGHTCTRL",
        "Alt_L": "KEY_LEFTALT",
        "Alt_R": "KEY_RIGHTALT",
        "Meta_L": "KEY_LEFTMETA",
        "Meta_R": "KEY_RIGHTMETA",
        "Super_L": "KEY_LEFTMETA",
        "Super_R": "KEY_RIGHTMETA",
        "Multi_key": "KEY_COMPOSE",
        "Caps_Lock": "KEY_CAPSLOCK",
        "Num_Lock": "KEY_NUMLOCK",
        "Scroll_Lock": "KEY_SCROLLLOCK",
        "Insert": "KEY_INSERT",
        "Delete": "KEY_DELETE",
        "Home": "KEY_HOME",
        "End": "KEY_END",
        "Prior": "KEY_PAGEUP",
        "Next": "KEY_PAGEDOWN",
        "Page_Up": "KEY_PAGEUP",
        "Page_Down": "KEY_PAGEDOWN",
        "Up": "KEY_UP",
        "Down": "KEY_DOWN",
        "Left": "KEY_LEFT",
        "Right": "KEY_RIGHT",
        "KP_0": "KEY_KP0",
        "KP_Insert": "KEY_KP0",
        "KP_1": "KEY_KP1",
        "KP_End": "KEY_KP1",
        "KP_2": "KEY_KP2",
        "KP_Down": "KEY_KP2",
        "KP_3": "KEY_KP3",
        "KP_Page_Down": "KEY_KP3",
        "KP_4": "KEY_KP4",
        "KP_Left": "KEY_KP4",
        "KP_5": "KEY_KP5",
        "KP_Begin": "KEY_KP5",
        "KP_6": "KEY_KP6",
        "KP_Right": "KEY_KP6",
        "KP_7": "KEY_KP7",
        "KP_Home": "KEY_KP7",
        "KP_8": "KEY_KP8",
        "KP_Up": "KEY_KP8",
        "KP_9": "KEY_KP9",
        "KP_Page_Up": "KEY_KP9",
        "KP_Decimal": "KEY_KPDOT",
        "KP_Delete": "KEY_KPDOT",
        "KP_Add": "KEY_KPPLUS",
        "KP_Subtract": "KEY_KPMINUS",
        "KP_Multiply": "KEY_KPASTERISK",
        "KP_Divide": "KEY_KPSLASH",
        "KP_Enter": "KEY_KPENTER",
        "KP_Equal": "KEY_KPEQUAL",
    }

    modifier_masks = {
        "KEY_SHIFT": X.ShiftMask if X else 1,
        "KEY_LEFTSHIFT": X.ShiftMask if X else 1,
        "KEY_RIGHTSHIFT": X.ShiftMask if X else 1,
        "KEY_CTRL": X.ControlMask if X else 4,
        "KEY_LEFTCTRL": X.ControlMask if X else 4,
        "KEY_RIGHTCTRL": X.ControlMask if X else 4,
        "KEY_ALT": X.Mod1Mask if X else 8,
        "KEY_LEFTALT": X.Mod1Mask if X else 8,
        "KEY_RIGHTALT": X.Mod1Mask if X else 8,
        "KEY_META": X.Mod4Mask if X else 64,
        "KEY_LEFTMETA": X.Mod4Mask if X else 64,
        "KEY_RIGHTMETA": X.Mod4Mask if X else 64,
    }

    modifier_key_names = set(modifier_masks.keys())

    canonical_modifier_masks = (
        ("KEY_SHIFT", X.ShiftMask if X else 1),
        ("KEY_CTRL", X.ControlMask if X else 4),
        ("KEY_ALT", X.Mod1Mask if X else 8),
        ("KEY_META", X.Mod4Mask if X else 64),
    )

    def __init__(self):
        inputDriver.__init__(self)
        self.display = None
        self.root = None
        self.window = None
        self.window_id = None
        self.active = True
        self.num_lock_mask = 0
        self.grabbed = set()
        self.grab_signature = None
        self.interesting_keys = set()
        self.fenrir_keys = set()
        self.failed_grabs = 0
        self.modifier_state = 0
        self.modifier_interrupt_state = 0
        self.command_key_active = False
        self.chord_modifiers = set()
        self.chord_keys = set()
        self.help_keyboard_grabbed = False

    def initialize(self, environment):
        self.env = environment
        if display is None:
            self.fail_startup("python-xlib is not available: " + str(_x_error))
        self.display = display.Display()
        self.root = self.display.screen().root
        self.window_id = self.resolve_window_id()
        if self.window_id is None:
            self.fail_startup(
                "No X11 target window found. Use --x11-window-id or launch from an X11 terminal."
            )
        self.write_debug(
            "x11Driver target window "
            + self.format_window_id(self.window_id)
            + ", active window "
            + self.format_window_id(self.get_active_window_id())
            + ", WINDOWID="
            + os.environ.get("WINDOWID", ""),
            debug.DebugLevel.INFO,
        )
        self.window = self.display.create_resource_object("window", self.window_id)
        self.window.change_attributes(
            event_mask=(
                X.KeyPressMask
                | X.KeyReleaseMask
                | X.FocusChangeMask
                | X.StructureNotifyMask
            )
        )
        self.num_lock_mask = self.find_num_lock_mask()
        self.refresh_modifier_state()
        self.modifier_interrupt_state = self.modifier_state
        self.refresh_interesting_keys()
        self.refresh_grabs(force=True)
        self.env["runtime"]["ProcessManager"].add_custom_event_thread(
            self.input_watchdog
        )
        self._initialized = True

    def shutdown(self):
        self.set_help_capture(False)
        self.ungrab_all_devices()
        try:
            if self.display:
                self.display.close()
        except Exception:
            pass
        self._initialized = False

    def fail_startup(self, message):
        print("Fenrir X11 driver error: " + message, file=sys.stderr)
        raise SystemExit(1)

    def resolve_window_id(self):
        configured_window = self.env["runtime"]["SettingsManager"].get_setting(
            "keyboard", "x11_window_id"
        )
        for candidate in [configured_window, os.environ.get("WINDOWID", "")]:
            window_id = self.parse_window_id(candidate)
            if window_id is not None:
                return window_id
        return self.get_active_window_id()

    def parse_window_id(self, value):
        if value is None:
            return None
        value = str(value).strip()
        if value == "":
            return None
        try:
            return int(value, 0)
        except ValueError:
            raise X11DriverError("Invalid X11 window id: " + value)

    def get_active_window_id(self):
        atom = self.display.intern_atom("_NET_ACTIVE_WINDOW")
        prop = self.root.get_full_property(atom, X.AnyPropertyType)
        if prop is None or len(prop.value) == 0:
            return None
        return int(prop.value[0])

    def is_active(self):
        return self.active

    def format_window_id(self, window_id):
        if window_id is None:
            return "None"
        return hex(int(window_id))

    def find_num_lock_mask(self):
        num_lock_keysym = XK.string_to_keysym("Num_Lock")
        if not num_lock_keysym:
            return 0
        num_lock_keycode = self.display.keysym_to_keycode(num_lock_keysym)
        if not num_lock_keycode:
            return 0
        modifier_map = self.display.get_modifier_mapping()
        masks = [
            X.ShiftMask,
            X.LockMask,
            X.ControlMask,
            X.Mod1Mask,
            X.Mod2Mask,
            X.Mod3Mask,
            X.Mod4Mask,
            X.Mod5Mask,
        ]
        for index, keycodes in enumerate(modifier_map):
            if num_lock_keycode in keycodes:
                return masks[index]
        return 0

    def input_watchdog(self, active, event_queue):
        while active.value:
            try:
                self.refresh_grabs()
                self.poll_modifier_interrupt_keys()
                if not self.display.pending_events():
                    time.sleep(0.01)
                    continue
                event = self.display.next_event()
                self.handle_x_event(event, event_queue)
            except BadWindow:
                self.env["runtime"]["DebugManager"].write_debug_out(
                    "x11Driver target window disappeared",
                    debug.DebugLevel.ERROR,
                )
                break
            except Exception as e:
                self.env["runtime"]["DebugManager"].write_debug_out(
                    "x11Driver input watchdog error: " + str(e),
                    debug.DebugLevel.ERROR,
                )
                time.sleep(0.1)

    def handle_x_event(self, event, event_queue):
        event_type = getattr(event, "type", None)
        if event_type in [X.FocusIn, X.FocusOut] and getattr(
            event, "mode", X.NotifyNormal
        ) in [X.NotifyGrab, X.NotifyUngrab]:
            return
        if event_type == X.FocusIn:
            self.active = True
            self.clear_event_buffer()
            return
        if event_type == X.FocusOut:
            self.active = False
            self.reset_input_state()
            output_manager = self.env["runtime"].get("OutputManager")
            if output_manager:
                output_manager.interrupt_output_async()
            return
        if event_type not in [X.KeyPress, X.KeyRelease]:
            return
        if not self.active and not self.event_is_in_target_tree(event):
            return
        input_event = self.map_event(event)
        if input_event is None:
            return
        key_name = input_event["event_name"]
        if not self.should_emit_key(key_name):
            return
        self.update_modifier_state_from_event(input_event)
        is_command_key = self.is_command_key(key_name)
        if is_command_key and input_event["event_state"] == 1:
            self.start_command_chord(input_event, event_queue)
        elif self.command_key_active and not is_command_key:
            self.track_chord_key(input_event)
            self.track_chord_modifier(input_event)
        self.write_debug(
            "x11Driver key event "
            + key_name
            + " state "
            + str(input_event["event_state"])
            + " raw state "
            + str(getattr(event, "state", 0)),
            debug.DebugLevel.INFO,
        )
        self.env["input"]["event_buffer"].append(input_event.copy())
        event_queue.put(
            {
                "Type": FenrirEventType.keyboard_input,
                "data": input_event,
            }
        )
        if is_command_key and input_event["event_state"] == 0:
            self.finish_command_chord(input_event, event_queue)

    def is_command_key(self, key_name):
        if key_name in self.fenrir_keys or key_name in self.env["input"].get(
            "script_key", []
        ):
            return True
        converted_name = self.env["runtime"][
            "InputManager"
        ].convert_event_name(key_name)
        return converted_name in {"KEY_FENRIR", "KEY_SCRIPT"}

    def start_command_chord(self, input_event, event_queue):
        self.command_key_active = True
        self.chord_keys.clear()
        raw_state = input_event.get("event_raw_state", 0)
        current_input = self.env["input"]["curr_input"]
        for key_name, modifier_mask in self.canonical_modifier_masks:
            if not raw_state & modifier_mask:
                continue
            self.chord_modifiers.add(key_name)
            if key_name not in current_input:
                self.queue_synthetic_key(
                    key_name, 1, input_event, event_queue
                )

    def track_chord_modifier(self, input_event):
        key_name = self.canonical_modifier_name(input_event["event_name"])
        if key_name is None:
            return
        if input_event["event_state"] == 1:
            self.chord_modifiers.add(key_name)
        elif input_event["event_state"] == 0:
            self.chord_modifiers.discard(key_name)

    def track_chord_key(self, input_event):
        key_name = input_event["event_name"]
        if key_name in self.modifier_key_names:
            return
        if input_event["event_state"] == 1:
            self.chord_keys.add(key_name)
        elif input_event["event_state"] == 0:
            self.chord_keys.discard(key_name)

    def canonical_modifier_name(self, key_name):
        modifier_mask = self.modifier_masks.get(key_name, 0)
        for canonical_name, canonical_mask in self.canonical_modifier_masks:
            if modifier_mask == canonical_mask:
                return canonical_name
        return None

    def finish_command_chord(self, input_event, event_queue):
        for key_name in sorted(self.chord_keys):
            self.queue_synthetic_key(key_name, 0, input_event, event_queue)
        self.chord_keys.clear()
        for key_name in sorted(self.chord_modifiers):
            self.queue_synthetic_key(key_name, 0, input_event, event_queue)
        self.chord_modifiers.clear()
        self.command_key_active = False

    def queue_synthetic_key(
        self, key_name, event_state, source_event, event_queue
    ):
        synthetic_event = {
            "event_name": key_name,
            "event_value": 0,
            "event_sec": source_event["event_sec"],
            "event_usec": source_event["event_usec"],
            "event_state": event_state,
            "event_type": 0,
            "event_raw_state": source_event.get("event_raw_state", 0),
            "event_x_time": source_event.get("event_x_time", X.CurrentTime),
        }
        event_queue.put(
            {
                "Type": FenrirEventType.keyboard_input,
                "data": synthetic_event,
            }
        )

    def event_is_in_target_tree(self, event):
        event_window = getattr(event, "event", None)
        if event_window is None:
            return False
        window_id = getattr(event_window, "id", None)
        if window_id is None:
            return False
        return window_id == self.window_id or self.window_has_ancestor(
            window_id, self.window_id
        )

    def window_has_ancestor(self, window_id, ancestor_id):
        try:
            window = self.display.create_resource_object("window", window_id)
            while window.id != self.root.id:
                if window.id == ancestor_id:
                    return True
                parent = window.query_tree().parent
                if parent is None or parent.id == window.id:
                    return False
                window = parent
        except Exception:
            return False
        return False

    def map_event(self, event):
        key_name = self.keycode_to_key_name(event.detail, event.state)
        if key_name is None:
            return None
        event_time = time.time()
        return {
            "event_name": key_name,
            "event_value": event.detail,
            "event_sec": int(event_time),
            "event_usec": int((event_time % 1) * 1000000),
            "event_state": 1 if event.type == X.KeyPress else 0,
            "event_type": event.type,
            "event_raw_state": getattr(event, "state", 0),
            "event_x_time": getattr(event, "time", X.CurrentTime),
        }

    def poll_modifier_interrupt_keys(self):
        if not self.active or not self.should_poll_modifier_interrupt_keys():
            return
        try:
            pointer = self.root.query_pointer()
            current_state = getattr(pointer, "mask", 0)
        except Exception:
            return
        previous_state = self.modifier_interrupt_state
        self.modifier_interrupt_state = current_state
        self.modifier_state = current_state
        for key_name, modifier_mask in self.interrupt_modifier_masks():
            if current_state & modifier_mask and not previous_state & modifier_mask:
                self.interrupt_output_on_modifier_key(key_name)

    def should_poll_modifier_interrupt_keys(self):
        try:
            settings_manager = self.env["runtime"]["SettingsManager"]
        except Exception:
            return False
        if not settings_manager.get_setting_as_bool(
            "keyboard", "interrupt_on_key_press"
        ):
            return False
        return (
            settings_manager.get_setting(
                "keyboard", "interrupt_on_key_press_filter"
            ).strip()
            == ""
        )

    def interrupt_modifier_masks(self):
        return [
            ("KEY_CTRL", X.ControlMask),
            ("KEY_SHIFT", X.ShiftMask),
            ("KEY_ALT", X.Mod1Mask),
        ]

    def interrupt_output_on_modifier_key(self, key_name):
        try:
            self.env["runtime"]["OutputManager"].interrupt_output_async()
        except Exception as e:
            self.env["runtime"]["DebugManager"].write_debug_out(
                "x11Driver modifier interrupt failed for "
                + key_name
                + ": "
                + str(e),
                debug.DebugLevel.ERROR,
            )

    def refresh_modifier_state(self):
        try:
            pointer = self.root.query_pointer()
            self.modifier_state = getattr(pointer, "mask", 0)
        except Exception:
            self.modifier_state = 0

    def update_modifier_state_from_event(self, input_event):
        key_name = input_event["event_name"]
        event_state = input_event["event_state"]
        raw_state = input_event.get("event_raw_state", self.modifier_state)
        self.modifier_state = raw_state
        if key_name == "KEY_NUMLOCK":
            self.update_lock_modifier_state(self.num_lock_mask, event_state)
        elif key_name == "KEY_CAPSLOCK":
            self.update_lock_modifier_state(X.LockMask, event_state)
        else:
            modifier_mask = self.modifier_masks.get(key_name, 0)
            if modifier_mask:
                if event_state == 1:
                    self.modifier_state |= modifier_mask
                elif event_state == 0:
                    self.modifier_state &= ~modifier_mask

    def update_lock_modifier_state(self, modifier_mask, event_state):
        if not modifier_mask or event_state != 1:
            return
        if self.modifier_state & modifier_mask:
            self.modifier_state &= ~modifier_mask
        else:
            self.modifier_state |= modifier_mask

    def keycode_to_key_name(self, keycode, state=0):
        key_names = []
        for keysym_name in self.keycode_to_keysym_names(keycode):
            key_name = self.keysym_name_to_key_name(keysym_name)
            if key_name is None or key_name in key_names:
                continue
            key_names.append(key_name)
        for key_name in key_names:
            if key_name.startswith("KEY_KP"):
                return key_name
        if key_names:
            return key_names[0]
        return None

    def keycode_to_keysym_names(self, keycode):
        names = []
        for column in range(8):
            keysym = self.display.keycode_to_keysym(keycode, column)
            keysym_name = self.keysym_to_name(keysym)
            if keysym_name and keysym_name not in names:
                names.append(keysym_name)
        return names

    def keysym_to_name(self, keysym):
        keysym_name = KEYSYM_NAME_MAP.get(keysym)
        if keysym_name and keysym >= 0xFF00:
            return keysym_name
        keysym_string = XK.keysym_to_string(keysym)
        if keysym_string:
            return keysym_string
        return keysym_name

    def keysym_name_to_key_name(self, keysym_name):
        if not keysym_name:
            return None
        if keysym_name in self.key_name_overrides:
            return self.key_name_overrides[keysym_name]
        if len(keysym_name) == 1:
            if keysym_name.isalpha():
                return "KEY_" + keysym_name.upper()
            if keysym_name.isdigit():
                return "KEY_" + keysym_name
        if keysym_name.startswith("F") and keysym_name[1:].isdigit():
            return "KEY_" + keysym_name
        return None

    def should_emit_key(self, key_name):
        return key_name is not None

    def refresh_interesting_keys(self):
        input_manager = self.env["runtime"]["InputManager"]
        self.fenrir_keys = set(self.env["input"]["fenrir_key"])
        interesting = set(self.fenrir_keys)
        interesting.update(self.env["input"]["script_key"])
        interesting.update(self.modifier_key_names)
        for shortcut in self.env.get("rawBindings", {}).values():
            for key_name in shortcut[1]:
                if key_name == "KEY_FENRIR":
                    interesting.update(self.fenrir_keys)
                elif key_name == "KEY_SCRIPT":
                    interesting.update(self.env["input"]["script_key"])
                else:
                    interesting.add(input_manager.convert_event_name(key_name))
                    interesting.add(key_name)
        self.interesting_keys = interesting

    def refresh_grabs(self, force=False):
        signature = (
            tuple(sorted(self.env.get("rawBindings", {}).keys())),
            tuple(sorted(self.env["input"]["fenrir_key"])),
            tuple(sorted(self.env["input"]["script_key"])),
        )
        if not force and signature == self.grab_signature:
            return
        self.ungrab_all_devices()
        self.refresh_interesting_keys()
        passive_grabs = self.build_passive_grabs()
        failed_before = self.failed_grabs
        for key_name, modifier_mask, include_num_lock in passive_grabs:
            self.grab_key_name(key_name, modifier_mask, include_num_lock)
        self.display.flush()
        self.grab_signature = signature
        self.write_debug(
            "x11Driver passive grabs planned "
            + str(len(passive_grabs))
            + ", installed "
            + str(len(self.grabbed))
            + ", failed "
            + str(self.failed_grabs - failed_before),
            debug.DebugLevel.INFO,
        )

    def build_passive_grabs(self):
        grabs = set()
        for fenrir_key in self.env["input"]["fenrir_key"]:
            grabs.add((fenrir_key, 0, True))
        for script_key in self.env["input"]["script_key"]:
            grabs.add((script_key, 0, True))
        grabs.add(("KEY_NUMLOCK", 0, True))
        for shortcut in self.env.get("rawBindings", {}).values():
            keys = shortcut[1]
            expanded_keys = self.expand_special_keys(keys)
            modifier_mask = self.shortcut_modifier_mask(expanded_keys)
            non_modifier_keys = [
                key for key in expanded_keys
                if key not in self.modifier_key_names
            ]
            if not non_modifier_keys:
                continue
            final_key = non_modifier_keys[-1]
            if "KEY_FENRIR" in keys:
                for fenrir_key in self.env["input"]["fenrir_key"]:
                    grabs.add((fenrir_key, modifier_mask, True))
                    fenrir_modifier_mask = self.modifier_masks.get(
                        fenrir_key, 0
                    )
                    if fenrir_modifier_mask:
                        grabs.add(
                            (
                                final_key,
                                modifier_mask | fenrir_modifier_mask,
                                not final_key.startswith("KEY_KP"),
                            )
                        )
            elif "KEY_SCRIPT" in keys:
                for script_key in self.env["input"]["script_key"]:
                    grabs.add((script_key, modifier_mask, True))
                    script_modifier_mask = self.modifier_masks.get(
                        script_key, 0
                    )
                    if script_modifier_mask:
                        grabs.add(
                            (
                                final_key,
                                modifier_mask | script_modifier_mask,
                                not final_key.startswith("KEY_KP"),
                            )
                        )
            else:
                grabs.add(
                    (
                        final_key,
                        modifier_mask,
                        not final_key.startswith("KEY_KP"),
                    )
                )
        return grabs

    def expand_special_keys(self, keys):
        expanded = []
        for key_name in keys:
            if key_name == "KEY_FENRIR":
                expanded.extend(self.env["input"]["fenrir_key"])
            elif key_name == "KEY_SCRIPT":
                expanded.extend(self.env["input"]["script_key"])
            else:
                expanded.append(key_name)
        return expanded

    def shortcut_modifier_mask(self, keys):
        modifier_mask = 0
        for key_name in keys:
            modifier_mask |= self.modifier_masks.get(key_name, 0)
        return modifier_mask

    def grab_key_name(
        self, key_name, modifier_mask=0, include_num_lock=True
    ):
        keysym_names = self.key_name_to_keysym_names(key_name)
        for keysym_name in keysym_names:
            keysym = XK.string_to_keysym(keysym_name)
            if not keysym:
                continue
            keycode = self.display.keysym_to_keycode(keysym)
            if not keycode:
                continue
            for effective_mask in self.optional_modifier_masks(
                modifier_mask, include_num_lock
            ):
                try:
                    self.window.grab_key(
                        keycode,
                        effective_mask,
                        False,
                        X.GrabModeAsync,
                        X.GrabModeAsync,
                    )
                    self.grabbed.add((keycode, effective_mask))
                except BadAccess:
                    self.failed_grabs += 1
                    self.env["runtime"]["DebugManager"].write_debug_out(
                        "x11Driver could not grab "
                        + key_name
                        + " with modifier mask "
                        + str(effective_mask),
                        debug.DebugLevel.WARNING,
                    )

    def optional_modifier_masks(self, modifier_mask, include_num_lock=True):
        optional_masks = [0, X.LockMask]
        if include_num_lock and self.num_lock_mask:
            optional_masks += [self.num_lock_mask, self.num_lock_mask | X.LockMask]
        return {modifier_mask | optional for optional in optional_masks}

    def key_name_to_keysym_names(self, key_name):
        reverse_map = {
            value: key for key, value in self.key_name_overrides.items()
        }
        aliases = {
            "KEY_META": ["Super_L", "Super_R", "Meta_L", "Meta_R"],
            "KEY_LEFTMETA": ["Super_L", "Meta_L"],
            "KEY_RIGHTMETA": ["Super_R", "Meta_R"],
            "KEY_COMPOSE": ["Multi_key"],
            "KEY_PAGEUP": ["Page_Up", "Prior"],
            "KEY_PAGEDOWN": ["Page_Down", "Next"],
            "KEY_MINUS": ["minus", "underscore"],
            "KEY_EQUAL": ["equal", "plus"],
            "KEY_KP0": ["KP_0", "KP_Insert"],
            "KEY_KP1": ["KP_1", "KP_End"],
            "KEY_KP2": ["KP_2", "KP_Down"],
            "KEY_KP3": ["KP_3", "KP_Page_Down"],
            "KEY_KP4": ["KP_4", "KP_Left"],
            "KEY_KP5": ["KP_5", "KP_Begin"],
            "KEY_KP6": ["KP_6", "KP_Right"],
            "KEY_KP7": ["KP_7", "KP_Home"],
            "KEY_KP8": ["KP_8", "KP_Up"],
            "KEY_KP9": ["KP_9", "KP_Page_Up"],
            "KEY_KPDOT": ["KP_Decimal", "KP_Delete"],
        }
        if key_name in aliases:
            return aliases[key_name]
        if key_name in reverse_map:
            return [reverse_map[key_name]]
        if key_name.startswith("KEY_F") and key_name[5:].isdigit():
            return [key_name[4:]]
        if key_name.startswith("KEY_") and len(key_name) == 5:
            return [key_name[4:].lower()]
        if key_name.startswith("KEY_") and key_name[4:].isdigit():
            return [key_name[4:]]
        return []

    def reset_input_state(self):
        self.command_key_active = False
        self.chord_modifiers.clear()
        self.chord_keys.clear()
        try:
            self.env["runtime"]["InputManager"].reset_input_state()
        except Exception:
            self.clear_event_buffer()

    def write_event_buffer(self):
        if self.display:
            for event in self.env["input"]["event_buffer"]:
                self.replay_key_event(event)
        self.clear_event_buffer()

    def replay_key_event(self, event):
        if not isinstance(event, dict):
            return
        if event.get("event_type") != X.KeyPress:
            return
        try:
            self.display.allow_events(
                X.ReplayKeyboard,
                event.get("event_x_time", X.CurrentTime),
            )
            self.display.flush()
        except Exception as e:
            self.write_debug(
                "x11Driver replay key event failed: " + str(e),
                debug.DebugLevel.ERROR,
            )

    def clear_event_buffer(self):
        if not self._initialized:
            return
        del self.env["input"]["event_buffer"][:]

    def write_debug(self, message, level):
        try:
            self.env["runtime"]["DebugManager"].write_debug_out(message, level)
        except Exception:
            pass

    def update_input_devices(self, new_devices=None, init=False):
        return

    def grab_all_devices(self):
        return True

    def ungrab_all_devices(self):
        if not self.display or not self.window:
            return True
        for keycode, modifier_mask in list(self.grabbed):
            try:
                self.window.ungrab_key(keycode, modifier_mask)
            except Exception:
                pass
        self.grabbed.clear()
        try:
            self.display.flush()
        except Exception:
            pass
        return True

    def set_help_capture(self, enabled):
        if not self._initialized or not self.display or not self.window:
            return not enabled
        if enabled:
            if self.help_keyboard_grabbed:
                return True
            try:
                grab_status = self.window.grab_keyboard(
                    False,
                    X.GrabModeAsync,
                    X.GrabModeAsync,
                    X.CurrentTime,
                )
                self.display.flush()
                self.help_keyboard_grabbed = grab_status == X.GrabSuccess
                if not self.help_keyboard_grabbed:
                    self.write_debug(
                        "x11Driver help keyboard grab failed with status "
                        + str(grab_status),
                        debug.DebugLevel.WARNING,
                    )
                return self.help_keyboard_grabbed
            except Exception as error:
                self.help_keyboard_grabbed = False
                self.write_debug(
                    "x11Driver help keyboard grab failed: " + str(error),
                    debug.DebugLevel.ERROR,
                )
                return False
        if self.help_keyboard_grabbed:
            for attempt in range(1, 4):
                try:
                    self.display.ungrab_keyboard(X.CurrentTime)
                    self.display.sync()
                    break
                except Exception as error:
                    self.write_debug(
                        "x11Driver help keyboard ungrab attempt "
                        + str(attempt)
                        + " failed: "
                        + str(error),
                        debug.DebugLevel.ERROR,
                    )
            else:
                return False
        self.help_keyboard_grabbed = False
        return True

    def remove_all_devices(self):
        self.ungrab_all_devices()

    def get_led_state(self, led=0):
        if led == 0:
            return bool(
                self.num_lock_mask
                and self.modifier_state & self.num_lock_mask
            )
        if led == 1:
            return bool(self.modifier_state & X.LockMask)
        return False

    def set_led_state(self, led_dict):
        return False
