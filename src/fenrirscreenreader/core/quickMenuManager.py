#!/usr/bin/env python3
# -*- coding: utf-8 -*-

# Fenrir TTY screen reader
# By Chrys, Storm Dragon, and contributors.

from fenrirscreenreader.core import debug
from fenrirscreenreader.core.i18n import _
from fenrirscreenreader.core.settingsData import settings_data


class QuickMenuManager:

    def __init__(self):
        self.position = 0
        self.quickMenu = []
        self.settings = settings_data
        self._module_request_pending = False
        self._voice_requests_pending = set()

    def _select_default_voice(self, voices):
        """Select a sensible default voice from list, preferring user's
        language.

        Args:
            voices (list): List of available voice names

        Returns:
            str: Selected default voice (matches user language if possible)
        """
        if not voices:
            return ""

        # Get current voice to preserve language preference
        current_voice = self.env["runtime"]["SettingsManager"].get_setting(
            "speech", "voice"
        )

        # Get configured language from settings
        configured_lang = self.env["runtime"]["SettingsManager"].get_setting(
            "speech", "language"
        )

        # Extract language code from current voice if available
        current_lang = None
        if current_voice:
            # Extract language code (e.g., 'en-gb' from 'en-gb+male')
            current_lang = current_voice.split('+')[0].lower()

        # Build preference list: current language, configured language, English
        preferences = []
        if current_lang:
            preferences.append(current_lang)
        if configured_lang:
            preferences.append(configured_lang.lower())
        preferences.extend(['en-gb', 'en-us', 'en'])

        # Remove duplicates while preserving order
        seen = set()
        preferences = [x for x in preferences
                       if not (x in seen or seen.add(x))]

        # Try exact matches for preferred languages
        for pref in preferences:
            for voice in voices:
                # Extract language if voice is in "name|lang" format
                voice_to_check = voice
                if "|" in voice:
                    _, voice_lang = voice.split("|", 1)
                    voice_to_check = voice_lang
                if voice_to_check.lower() == pref:
                    return voice

        # Try voices starting with preferred language codes
        for pref in preferences:
            for voice in voices:
                # Extract language if voice is in "name|lang" format
                voice_to_check = voice
                if "|" in voice:
                    _, voice_lang = voice.split("|", 1)
                    voice_to_check = voice_lang
                if voice_to_check.lower().startswith(pref):
                    return voice

        # Fall back to first available voice
        return voices[0]

    def invalidate_speech_cache(self):
        self.env["runtime"]["SpeechDiscoveryManager"].invalidate_cache()

    def initialize(self, environment):
        self.env = environment

        # Load base menu from config
        menu_string = self.env["runtime"]["SettingsManager"].get_setting(
            "menu", "quick_menu"
        )

        # Dynamically add speech-dispatcher specific items
        if self._is_speechd_driver_active():
            menu_string = self._add_speechd_menu_items(menu_string)

        self.load_menu(menu_string)

    def shutdown(self):
        pass

    def _is_speechd_driver_active(self):
        """Check if speechdDriver is currently active.

        Returns:
            bool: True if speech driver is speechdDriver
        """
        try:
            driver = self.env["runtime"]["SettingsManager"].get_setting(
                "speech", "driver"
            )
            return driver == "speechdDriver"
        except Exception as e:
            self.env["runtime"]["DebugManager"].write_debug_out(
                (f"QuickMenuManager _is_speechd_driver_active: "
                 f"Error checking driver: {e}"),
                debug.DebugLevel.ERROR
            )
            return False

    def _add_speechd_menu_items(self, menu_string):
        """Add speech-dispatcher module and voice to quick menu.

        Args:
            menu_string (str): Existing menu string from config

        Returns:
            str: Updated menu string with module and voice added
        """
        if not menu_string:
            return "speech#module;speech#voice"

        # Check if already present (user manually added)
        if "speech#module" in menu_string or "speech#voice" in menu_string:
            return menu_string

        # Add module and voice after existing items
        return f"{menu_string};speech#module;speech#voice"

    def load_menu(self, menuString):
        self.position = 0
        self.quickMenu = []
        if menuString == "":
            return
        entrys = menuString.split(";")
        for e in entrys:
            entry = e.split("#")
            if len(entry) != 2:
                continue
            try:
                t = self.settings[entry[0]][entry[1]]
            except Exception as e:
                self.env["runtime"]["DebugManager"].write_debug_out(
                    "QuickMenuManager load_menu: Setting not found "
                    + str(entry)
                    + ": "
                    + str(e),
                    debug.DebugLevel.ERROR,
                )
                print(entry[0], entry[1], "not found")
                continue
            self.quickMenu.append({"section": entry[0], "setting": entry[1]})

    def next_entry(self):
        if len(self.quickMenu) == 0:
            return False
        self.position += 1
        if self.position >= len(self.quickMenu):
            self.position = 0
        return True

    def prev_entry(self):
        if len(self.quickMenu) == 0:
            return False
        self.position -= 1
        if self.position < 0:
            self.position = len(self.quickMenu) - 1
        return True

    def next_value(self):
        if len(self.quickMenu) == 0:
            return False
        section = self.quickMenu[self.position]["section"]
        setting = self.quickMenu[self.position]["setting"]
        value_string = ""
        try:
            value_string = self.env["runtime"]["SettingsManager"].get_setting(
                section, setting
            )
        except Exception as e:
            self.env["runtime"]["DebugManager"].write_debug_out(
                "QuickMenuManager next_value: Error getting setting value: "
                + str(e),
                debug.DebugLevel.ERROR,
            )
            return False

        try:
            if isinstance(self.settings[section][setting], str):
                # Check for special string cycling cases
                if section == "speech" and setting == "module":
                    return self.cycle_speech_module("next")
                elif section == "speech" and setting == "voice":
                    return self.cycle_speech_voice("next")
                else:
                    # Generic strings not supported for cycling
                    value = str(value_string)
                    return False
            elif isinstance(self.settings[section][setting], bool):
                if value_string not in ["True", "False"]:
                    return False
                value = not value
                self.env["runtime"]["SettingsManager"].set_setting(
                    section, setting, str(value)
                )
            elif isinstance(self.settings[section][setting], int):
                value = int(value_string)
                value += 1
                self.env["runtime"]["SettingsManager"].set_setting(
                    section, setting, str(value)
                )
            elif isinstance(self.settings[section][setting], float):
                value = float(value_string)
                value += 0.05
                if value > 1.0:
                    value = 1.0
                self.env["runtime"]["SettingsManager"].set_setting(
                    section, setting, str(value)[:4]
                )
        except Exception as e:
            return False
        return True

    def prev_value(self):
        if len(self.quickMenu) == 0:
            return False
        section = self.quickMenu[self.position]["section"]
        setting = self.quickMenu[self.position]["setting"]
        value_string = ""
        try:
            value_string = self.env["runtime"]["SettingsManager"].get_setting(
                section, setting
            )
        except Exception as e:
            self.env["runtime"]["DebugManager"].write_debug_out(
                "QuickMenuManager prev_value: Error getting setting value: "
                + str(e),
                debug.DebugLevel.ERROR,
            )
            return False
        try:
            if isinstance(self.settings[section][setting], str):
                # Check for special string cycling cases
                if section == "speech" and setting == "module":
                    return self.cycle_speech_module("prev")
                elif section == "speech" and setting == "voice":
                    return self.cycle_speech_voice("prev")
                else:
                    # Generic strings not supported for cycling
                    value = str(value_string)
                    return False
            elif isinstance(self.settings[section][setting], bool):
                if value_string not in ["True", "False"]:
                    return False
                value = not value
                self.env["runtime"]["SettingsManager"].set_setting(
                    section, setting, str(value)
                )
            elif isinstance(self.settings[section][setting], int):
                value = int(value_string)
                value -= 1
                if value < 0:
                    value = 0
                self.env["runtime"]["SettingsManager"].set_setting(
                    section, setting, str(value)
                )
            elif isinstance(self.settings[section][setting], float):
                value = float(value_string)
                value -= 0.05
                if value < 0.0:
                    value = 0.0
                self.env["runtime"]["SettingsManager"].set_setting(
                    section, setting, str(value)[:4]
                )
        except Exception as e:
            return False
        return True

    def cycle_speech_module(self, direction):
        if self._module_request_pending:
            return False
        discovery = self.env["runtime"]["SpeechDiscoveryManager"]
        modules = discovery.get_cached_modules()
        if modules is not None:
            return self._continue_module_cycle(direction, modules, False)

        self._module_request_pending = True
        self.env["runtime"]["OutputManager"].present_text(
            _("Loading speech modules"), interrupt=True
        )
        discovery.request_modules(
            lambda found, error: self._continue_module_cycle(
                direction, found, True, error
            )
        )
        return False

    def _continue_module_cycle(
        self, direction, modules, announce_result, error=""
    ):
        if error:
            self._module_request_pending = False
            self._report_discovery_error("module", error)
            return False
        if not modules:
            self._module_request_pending = False
            self.env["runtime"]["OutputManager"].present_text(
                _("No modules available"), interrupt=True
            )
            return False

        try:
            current_module = self.env["runtime"]["SettingsManager"].get_setting(
                "speech", "module"
            )
            try:
                current_index = (
                    modules.index(current_module) if current_module else 0
                )
            except ValueError:
                current_index = 0
            if direction == "next":
                new_index = (current_index + 1) % len(modules)
            else:
                new_index = (current_index - 1) % len(modules)
            new_module = modules[new_index]
            discovery = self.env["runtime"]["SpeechDiscoveryManager"]
            voices = discovery.get_cached_voices(new_module)
            if voices is not None:
                self._module_request_pending = False
                return self._apply_module(
                    new_module, voices, announce_result
                )

            self._module_request_pending = True
            discovery.request_voices(
                new_module,
                lambda _module, found, voice_error: self._finish_module_cycle(
                    new_module, found, voice_error
                ),
            )
            return False
        except Exception as error:
            self._module_request_pending = False
            self.env["runtime"]["DebugManager"].write_debug_out(
                f"QuickMenuManager cycle_speech_module: Error: {error}",
                debug.DebugLevel.ERROR,
            )
            return False

    def _finish_module_cycle(self, module, voices, error):
        self._module_request_pending = False
        if error:
            self.env["runtime"]["DebugManager"].write_debug_out(
                f"QuickMenuManager voice discovery failed: {error}",
                debug.DebugLevel.ERROR,
            )
            self._apply_module(module, voices, False)
            self.env["runtime"]["OutputManager"].present_text(
                _("{0}; voice discovery failed").format(module), interrupt=True
            )
            return
        self._apply_module(module, voices, True)

    def _apply_module(self, module, voices, announce_result):
        settings_manager = self.env["runtime"]["SettingsManager"]
        settings_manager.set_setting("speech", "module", module)
        speech_driver = self.env["runtime"].get("SpeechDriver")
        if speech_driver:
            speech_driver.set_module(module)

        if voices:
            default_voice = self._select_default_voice(voices)
            voice_name, voice_language = self._split_voice(default_voice)
            settings_manager.set_setting("speech", "voice", voice_name)
            if speech_driver:
                if voice_language:
                    speech_driver.set_language(voice_language)
                speech_driver.set_voice(voice_name)

        if announce_result:
            self.env["runtime"]["OutputManager"].present_text(
                module, interrupt=True
            )
        return True

    def cycle_speech_voice(self, direction):
        try:
            current_module = self.env["runtime"]["SettingsManager"].get_setting(
                "speech", "module"
            )
            if not current_module:
                self.env["runtime"]["OutputManager"].present_text(
                    _("No module selected"), interrupt=True
                )
                return False
            discovery = self.env["runtime"]["SpeechDiscoveryManager"]
            voices = discovery.get_cached_voices(current_module)
            if voices is not None:
                return self._apply_voice(direction, voices, False)
            if current_module in self._voice_requests_pending:
                return False

            self._voice_requests_pending.add(current_module)
            self.env["runtime"]["OutputManager"].present_text(
                _("Loading voices for {0}").format(current_module), interrupt=True
            )
            discovery.request_voices(
                current_module,
                lambda module, found, error: self._finish_voice_cycle(
                    direction, module, found, error
                ),
            )
            return False
        except Exception as error:
            self.env["runtime"]["DebugManager"].write_debug_out(
                f"QuickMenuManager cycle_speech_voice: Error: {error}",
                debug.DebugLevel.ERROR,
            )
            return False

    def _finish_voice_cycle(self, direction, module, voices, error):
        self._voice_requests_pending.discard(module)
        if error:
            self._report_discovery_error("voice", error)
            return
        self._apply_voice(direction, voices, True)

    def _apply_voice(self, direction, voices, announce_result):
        if not voices:
            self.env["runtime"]["OutputManager"].present_text(
                _("No voices available"), interrupt=True
            )
            return False

        settings_manager = self.env["runtime"]["SettingsManager"]
        current_voice = settings_manager.get_setting("speech", "voice")
        current_index = 0
        for voice_index, voice in enumerate(voices):
            voice_name, _language = self._split_voice(voice)
            if voice == current_voice or voice_name == current_voice:
                current_index = voice_index
                break
        if direction == "next":
            new_index = (current_index + 1) % len(voices)
        else:
            new_index = (current_index - 1) % len(voices)

        voice_name, voice_language = self._split_voice(voices[new_index])
        settings_manager.set_setting("speech", "voice", voice_name)
        speech_driver = self.env["runtime"].get("SpeechDriver")
        if speech_driver:
            if voice_language:
                speech_driver.set_language(voice_language)
            speech_driver.set_voice(voice_name)
        if announce_result:
            self.env["runtime"]["OutputManager"].present_text(
                voice_name, interrupt=True
            )
        return True

    @staticmethod
    def _split_voice(voice):
        if "|" in voice:
            return tuple(voice.split("|", 1))
        return voice, None

    def _report_discovery_error(self, kind, error):
        self.env["runtime"]["DebugManager"].write_debug_out(
            f"QuickMenuManager {kind} discovery failed: {error}",
            debug.DebugLevel.ERROR,
        )
        message = (
            _("Module discovery failed") if kind == "module"
            else _("Voice discovery failed")
        )
        self.env["runtime"]["OutputManager"].present_text(message, interrupt=True)

    def get_current_entry(self):
        if len(self.quickMenu) == 0:
            return ""
        try:
            labels = {
                ("speech", "rate"): _("speech rate"),
                ("speech", "pitch"): _("speech pitch"),
                ("speech", "volume"): _("speech volume"),
                ("speech", "module"): _("speech module"),
                ("speech", "voice"): _("speech voice"),
                ("sound", "volume"): _("sound volume"),
            }
            entry = self.quickMenu[self.position]
            key = (entry["section"], entry["setting"])
            return labels.get(key, " ".join(key))
        except Exception as e:
            self.env["runtime"]["DebugManager"].write_debug_out(
                "QuickMenuManager get_current_entry: Error formatting entry: "
                + str(e),
                debug.DebugLevel.ERROR,
            )
            return _("setting invalid")

    def get_current_value(self):
        if len(self.quickMenu) == 0:
            return ""
        try:
            return self.env["runtime"]["SettingsManager"].get_setting(
                self.quickMenu[self.position]["section"],
                self.quickMenu[self.position]["setting"],
            )
        except Exception as e:
            self.env["runtime"]["DebugManager"].write_debug_out(
                "QuickMenuManager get_current_value: Error getting setting value: "
                + str(e),
                debug.DebugLevel.ERROR,
            )
            return _("setting value invalid")
