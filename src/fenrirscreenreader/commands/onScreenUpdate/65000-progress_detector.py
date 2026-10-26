#!/usr/bin/env python3
# -*- coding: utf-8 -*-

# Fenrir TTY screen reader
# By Chrys, Storm Dragon, and contributors.

from fenrirscreenreader.core import debug
from fenrirscreenreader.core.i18n import _


class command:
    def __init__(self):
        pass

    def initialize(self, environment):
        self.env = environment

    def shutdown(self):
        pass

    def get_description(self):
        return _("Detects progress patterns for progress bar monitoring")

    def run(self):
        # Only run if progress monitoring is enabled
        try:
            if (
                "progress_monitoring" in self.env["commandBuffer"]
                and self.env["commandBuffer"]["progress_monitoring"]
            ):
                # Check if current line is a prompt - if so, reset progress
                # state
                if self.is_current_line_prompt():
                    self.reset_progress_state()
                # Only check new incoming text (new_delta), but filter out
                # screen changes
                elif (
                    self.env["screen"]["new_delta"]
                    and not self.env["screen"].get("new_delta_is_typing", False)
                    and self.is_real_progress_update()
                ):
                    self.detect_progress(self.env["screen"]["new_delta"])
        except Exception as e:
            # Log errors for debugging instead of silently ignoring
            self.env["runtime"]["DebugManager"].write_debug_out(
                "Progress detector error: " + str(e),
                debug.DebugLevel.ERROR,
            )

    def is_real_progress_update(self):
        """Check if this is a real progress update vs screen change/window switch"""
        # If the screen/application changed, it's not a progress update
        if self.env["runtime"]["ScreenManager"].is_screen_change():
            self.env["runtime"]["DebugManager"].write_debug_out(
                "Progress filter: screen change detected", debug.DebugLevel.INFO
            )
            return False

        # If there was a large cursor movement, it's likely navigation, not
        # progress
        if self.env["runtime"]["CursorManager"].is_cursor_vertical_move():
            x_move = abs(
                self.env["screen"]["new_cursor"]["x"]
                - self.env["screen"]["old_cursor"]["x"]
            )
            y_move = abs(
                self.env["screen"]["new_cursor"]["y"]
                - self.env["screen"]["old_cursor"]["y"]
            )
            # Large movements suggest navigation, not progress output
            if y_move > 2 or x_move > 20:
                self.env["runtime"]["DebugManager"].write_debug_out(
                    f"Progress filter: large cursor move y={y_move} x={x_move}",
                    debug.DebugLevel.INFO,
                )
                return False

        # Check if delta is too large (screen change) vs small incremental
        # updates
        delta_text = self.env["screen"]["new_delta"]
        delta_length = len(delta_text)
        explicit_progress_lines = self.get_explicit_progress_lines(delta_text)
        if (
            delta_length > 200
        ):  # Allow longer progress lines such as terminal status output
            if not explicit_progress_lines:
                self.env["runtime"]["DebugManager"].write_debug_out(
                    f"Progress filter: delta too long ({delta_length})",
                    debug.DebugLevel.INFO,
                )
                return False

        # If delta contains newlines and is substantial, let incoming handler
        # deal with it to avoid interfering with multi-line text output
        if (
            "\n" in delta_text
            and delta_length > 50
            and not explicit_progress_lines
        ):
            self.env["runtime"]["DebugManager"].write_debug_out(
                f"Progress filter: multiline delta ({delta_length} chars)",
                debug.DebugLevel.INFO,
            )
            return False

        # Check if current line looks like a prompt - progress unlikely during
        # prompts
        if self.is_current_line_prompt():
            self.env["runtime"]["DebugManager"].write_debug_out(
                "Progress filter: prompt detected", debug.DebugLevel.INFO
            )
            return False

        return True

    def get_curl_classic_percentage(self, text):
        """Return progress from a structurally valid curl classic row."""
        import re

        size_field = r"\d+(?:\.\d+)?(?:[kKmMgGtT](?:i?[bB])?)?"
        time_field = r"(?:(?:\d+:)?\d{2}:\d{2}|--:--:--)"
        curl_classic_match = re.match(
            rf"^\s*(\d+)\s+{size_field}\s+"
            rf"(\d+)\s+{size_field}\s+"
            rf"(\d+)\s+{size_field}\s+"
            rf"{size_field}\s+{size_field}\s+"
            rf"{time_field}\s+{time_field}\s+{time_field}\s+"
            rf"{size_field}(?=\s|$)",
            text,
        )
        if not curl_classic_match:
            return None

        total_percentage = int(curl_classic_match.group(1))
        received_percentage = int(curl_classic_match.group(2))
        uploaded_percentage = int(curl_classic_match.group(3))
        if not all(
            0 <= percentage <= 100
            for percentage in (
                total_percentage,
                received_percentage,
                uploaded_percentage,
            )
        ):
            return None
        if total_percentage != received_percentage:
            return None
        return float(total_percentage)

    def is_explicit_progress_delta(self, text):
        """Allow long single-line deltas that still look like progress output."""
        import re

        if "\n" in text or self.contains_url(text):
            return False

        if self.get_curl_classic_percentage(text) is not None:
            return True

        has_percentage = re.search(r"(^|\s)\d+(?:\.\d+)?\s*%", text)
        if not has_percentage:
            return self.has_progress_status_fields(text)

        bracketed_bar = re.search(
            r"\[(?=[#=*>█▉▊▋▌▍▎▏▒▓░.\s-]{2,}\])"
            r"(?=[^\]]*[#=*>█▉▊▋▌▍▎▏▒▓░])"
            r"[#=*>█▉▊▋▌▍▎▏▒▓░.\s-]+\]",
            text,
        )
        pipe_bar = re.search(
            r"\|(?=[#=*>█▉▊▋▌▍▎▏▒▓░.\s-]{2,}\|)"
            r"(?=[^|]*[#=*>█▉▊▋▌▍▎▏▒▓░])"
            r"[#=*>█▉▊▋▌▍▎▏▒▓░.\s-]+\|",
            text,
        )
        transfer_rate = re.search(
            r"\b\d+(?:\.\d+)?\s*[kKmMgGtT](?:i?B)?/s\b",
            text,
        )
        return bool(
            bracketed_bar
            or pipe_bar
            or transfer_rate
        )

    def get_explicit_progress_lines(self, text):
        """Return structurally explicit progress rows from a screen delta."""
        return [
            line
            for line in text.splitlines()
            if self.is_explicit_progress_delta(line)
        ]

    def reset_progress_state(self):
        """Reset progress state when a prompt is detected, allowing new progress operations to start fresh"""
        self.env["runtime"]["DebugManager"].write_debug_out(
            "Resetting progress state due to prompt detection",
            debug.DebugLevel.INFO,
        )
        self.env["commandBuffer"]["lastProgressValue"] = -1
        self.env["commandBuffer"]["lastProgressTime"] = 0

    def detect_progress(self, text):
        import re
        import time

        if "\n" in text:
            explicit_progress_lines = self.get_explicit_progress_lines(text)
            if not explicit_progress_lines:
                return
            # Parallel transfer tools commonly repaint several package rows,
            # followed by an aggregate row. One tone per update is enough, and
            # the final explicit row is normally that aggregate.
            text = explicit_progress_lines[-1]

        current_time = time.time()

        # Debug: Print what we're checking
        self.env["runtime"]["DebugManager"].write_debug_out(
            "Progress detector checking: '" + text + "'", debug.DebugLevel.INFO
        )

        # Filter out URLs to prevent false positives
        if self.contains_url(text):
            self.env["runtime"]["DebugManager"].write_debug_out(
                "Skipping progress detection - text contains URL", debug.DebugLevel.INFO
            )
            return

        # Note: Auto-disable on 100% completion removed to respect user
        # settings

        # Pattern 1: Percentage (50%, 25.5%, etc.)
        # Filter out common non-progress percentages (weather, system stats,
        # etc.)
        percent_match = re.search(r"(\d+(?:\.\d+)?)\s*%", text)
        if percent_match:
            percentage = float(percent_match.group(1))
            # Only trigger on realistic progress percentages (0-100%)
            if 0 <= percentage <= 100:
                # Filter out weather/system stats that contain percentages
                if not re.search(
                    r"\b(?:humidity|cpu|memory|disk|usage|temp|weather|forecast)\b",
                    text,
                    re.IGNORECASE,
                ):
                    self.env["runtime"]["DebugManager"].write_debug_out(
                        "found percentage: " + str(percentage),
                        debug.DebugLevel.INFO,
                    )
                    if (
                        percentage
                        != self.env["commandBuffer"]["lastProgressValue"]
                    ):
                        self.env["runtime"]["DebugManager"].write_debug_out(
                            "Playing tone for: " + str(percentage),
                            debug.DebugLevel.INFO,
                        )
                        self.play_progress_tone(percentage)
                        self.env["commandBuffer"][
                            "lastProgressValue"
                        ] = percentage
                        self.env["commandBuffer"][
                            "lastProgressTime"
                        ] = current_time
                    return

        # Pattern 1a2: Curl classic progress format (percentage without % symbol)
        percentage = self.get_curl_classic_percentage(text)
        if percentage is not None:
            self.env["runtime"]["DebugManager"].write_debug_out(
                "found curl classic percentage: " + str(percentage),
                debug.DebugLevel.INFO,
            )
            if percentage != self.env["commandBuffer"]["lastProgressValue"]:
                self.env["runtime"]["DebugManager"].write_debug_out(
                    "Playing tone for curl: " + str(percentage),
                    debug.DebugLevel.INFO,
                )
                self.play_progress_tone(percentage)
                self.env["commandBuffer"]["lastProgressValue"] = percentage
                self.env["commandBuffer"]["lastProgressTime"] = current_time
            return

        # Pattern 1b: Time/token activity (not percentage-based, so use single
        # beep)
        time_match = re.search(r"(?:(?:remaining|elapsed|left|ETA|eta)[:;\s]*(\d+)s|(\d+)s\s+(?:remaining|elapsed|left))", text, re.IGNORECASE)
        token_match = re.search(r"(?:processing|generating|used|consumed)\s+(\d+)\s+tokens", text, re.IGNORECASE)
        # Pattern 1c: dd command output (bytes copied with transfer rate)
        dd_match = re.search(r"\d+\s+bytes.*copied.*\d+\s+s.*[kMGT]?B/s", text)
        # Pattern 1d: Curl-style transfer data (bytes, speed indicators - legacy)
        curl_match = re.search(
            r"(\d+\s+\d+\s+\d+\s+\d+.*?(?:k|M|G)?.*?--:--:--|Speed)", text
        )
        # Pattern 1e: General transfer progress (size, rate, time patterns)
        transfer_match = re.search(
            r"\d+\s+\d+[kMGT]?\s+\d+\s+\d+[kMGT]?.*?\d+\.\d+[kMGT].*?\d+:\d+:\d+", text
        )
        # Pattern 1f: Pacman-style transfer progress (flexible size/speed/time)
        pacman_match = re.search(
            r"\d+(?:\.\d+)?\s+[kKmMgGtT]iB\s+\d+(?:\.\d+)?\s+[kKmMgGtT]iB/s\s+\d+:\d+", text
        )
        # Pattern 1g: Key/value status lines from ffmpeg-like terminal tools.
        # These do not expose a percentage in the status line, so treat them as
        # activity rather than guessing progress from elapsed time.
        status_fields_match = self.has_progress_status_fields(text)

        if (
            time_match
            or token_match
            or dd_match
            or curl_match
            or transfer_match
            or pacman_match
            or status_fields_match
        ):
            # For non-percentage progress, use a single activity beep every 2
            # seconds
            if (
                current_time - self.env["commandBuffer"]["lastProgressTime"]
                >= 2.0
            ):
                self.env["runtime"]["DebugManager"].write_debug_out(
                    "Playing activity beep for transfer progress",
                    debug.DebugLevel.INFO,
                )
                self.play_activity_beep()
                self.env["commandBuffer"]["lastProgressTime"] = current_time
            return

        # Pattern 2: Fraction (15/100, 3 of 10, etc.)
        fraction_match = re.search(r"(\d+)\s*(?:of|/)\s*(\d+)", text)
        if fraction_match:
            current = int(fraction_match.group(1))
            total = int(fraction_match.group(2))
            # Filter out dates, page numbers, and other non-progress fractions
            if (total > 0 and total <= 1000 and current <= total and 
                not re.search(r"\b(?:page|chapter|section|line|row|column|year|month|day)\b", text, re.IGNORECASE) and
                not re.search(r"\d{1,2}/\d{1,2}/\d{2,4}", text)):  # Date pattern
                percentage = (current / total) * 100
                if (
                    percentage
                    != self.env["commandBuffer"]["lastProgressValue"]
                ):
                    self.play_progress_tone(percentage)
                    self.env["commandBuffer"]["lastProgressValue"] = percentage
                    self.env["commandBuffer"][
                        "lastProgressTime"
                    ] = current_time
                return

        # Pattern 3: Progress bars ([####    ], [====>   ], etc.)
        # Improved pattern to avoid matching IRC channels like [#channel]
        bar_match = re.search(r"\[([#=\*]+)([\s\.\-]*)\]", text)
        if bar_match:
            filled = len(bar_match.group(1))
            unfilled = len(bar_match.group(2))
            total = filled + unfilled
            # Require at least 2 progress chars total and unfilled portion must
            # be spaces/dots
            if total >= 2 and (
                not bar_match.group(2)
                or re.match(r"^[\s\.]*$", bar_match.group(2))
            ):
                percentage = (filled / total) * 100
                if (
                    percentage
                    != self.env["commandBuffer"]["lastProgressValue"]
                ):
                    self.play_progress_tone(percentage)
                    self.env["commandBuffer"]["lastProgressValue"] = percentage
                    self.env["commandBuffer"][
                        "lastProgressTime"
                    ] = current_time
                return

        # Pattern 4: Generic activity indicators (Loading..., Working..., etc.)
        activity_pattern = re.search(
            r"(loading|processing|working|installing|downloading|compiling|building).*\.{2,}",
            text,
            re.IGNORECASE,
        )
        if activity_pattern:
            # Play a steady beep every 2 seconds for ongoing activity
            if (
                current_time - self.env["commandBuffer"]["lastProgressTime"]
                >= 2.0
            ):
                self.play_activity_beep()
                self.env["commandBuffer"]["lastProgressTime"] = current_time
            return

        # Pattern 5: Braille spinner indicators
        braille_match = re.search(r'[⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏⡿⣟⣯⣷⣾⣽⣻⢿]', text)
        if braille_match:
            if current_time - self.env["commandBuffer"]["lastProgressTime"] >= 1.0:
                self.play_activity_beep()
                self.env["commandBuffer"]["lastProgressTime"] = current_time
            return

        # Pattern 6: Interruptible terminal activity indicators
        # Matches any: [symbol] [Task description][…] (... to interrupt ...)
        # Symbols include: * ✢ ✽ ✶ ✻ · • ◦ ○ ● ◆ and similar decorative characters
        # Keep this structural rather than adding application-specific formats,
        # which change too frequently to support reliably.
        interruptible_activity_match = re.search(
            r'[*✢✽✶✻·•◦○●◆]\s+\w+.*?(?:…\s*)?\(.*(?:esc|ctrl\+c) to interrupt.*\)',
            text,
            re.IGNORECASE,
        )
        if not interruptible_activity_match:
            interruptible_activity_match = re.search(
                (
                    r'^\s*(?:thinking|working|processing|analyzing|searching|'
                    r'reading|writing|planning|running|executing|updating|'
                    r'building|installing|compiling|downloading|reviewing|'
                    r'generating|responding|applying|fixing|editing|creating|'
                    r'preparing|checking|opening|loading|fetching|retrieving|'
                    r'scanning|indexing|summarizing)\b.*'
                    r'\([^)]*(?:esc|ctrl\+c) to interrupt[^)]*\)\s*$'
                ),
                text,
                re.IGNORECASE,
            )
        if interruptible_activity_match:
            if current_time - self.env["commandBuffer"]["lastProgressTime"] >= 1.0:
                self.env["runtime"]["DebugManager"].write_debug_out(
                    "Playing interruptible activity beep",
                    debug.DebugLevel.INFO,
                )
                self.play_activity_beep()
                self.env["commandBuffer"]["lastProgressTime"] = current_time
            return

        # Pattern 6b: Bullet/white bullet activity lines (•/◦ ...)
        bullet_activity_match = re.search(
            (
                r'^\s*[•◦]\s+.*(?:…|\.{3,}|\b(?:thinking|working|processing|'
                r'analyzing|searching|reading|writing|planning|running|'
                r'executing|updating|building|installing|compiling|downloading|'
                r'reviewing|generating|responding|applying|fixing|editing|'
                r'creating|preparing|checking|opening|loading|fetching|'
                r'retrieving|scanning|indexing|summarizing)\b)'
            ),
            text,
            re.IGNORECASE,
        )
        if bullet_activity_match:
            if current_time - self.env["commandBuffer"]["lastProgressTime"] >= 1.0:
                self.env["runtime"]["DebugManager"].write_debug_out(
                    "Playing bullet activity beep",
                    debug.DebugLevel.INFO,
                )
                self.play_activity_beep()
                self.env["commandBuffer"]["lastProgressTime"] = current_time
            return

        # Pattern 7: Moon phase spinner indicators
        moon_match = re.search(r'[🌑🌒🌓🌔🌕🌖🌗🌘]', text)
        if moon_match:
            if current_time - self.env["commandBuffer"]["lastProgressTime"] >= 1.0:
                self.play_activity_beep()
                self.env["commandBuffer"]["lastProgressTime"] = current_time
            return

        # Pattern 8: Thinking/processing with timing (🔄 Thinking... 23s)
        thinking_match = re.search(r'🔄[^\w]*(?:thinking|processing|working|analyzing)[^\d]*(\d+)s?\b', text, re.IGNORECASE)
        if thinking_match:
            # Extract timing value for activity beep frequency adjustment
            seconds = int(thinking_match.group(1))
            # Use slightly longer interval for thinking patterns to avoid spam
            thinking_interval = 1.5 if seconds < 10 else 2.0
            if (
                current_time - self.env["commandBuffer"]["lastProgressTime"]
                >= thinking_interval
            ):
                self.env["runtime"]["DebugManager"].write_debug_out(
                    f"Playing thinking activity beep (timing: {seconds}s)",
                    debug.DebugLevel.INFO,
                )
                self.play_activity_beep()
                self.env["commandBuffer"]["lastProgressTime"] = current_time
            return

        # Pattern 9: Half-circle/circle progress indicators (◐ ◓ ◒ ◑)
        circle_match = re.search(r'[◐◓◒◑]', text)
        if circle_match:
            if current_time - self.env["commandBuffer"]["lastProgressTime"] >= 1.0:
                self.play_activity_beep()
                self.env["commandBuffer"]["lastProgressTime"] = current_time
            return

        # Pattern 10: Task status indicators (● Task Output, ○ Task Running, etc.)
        # Matches bullet points with task-related status text
        task_status_match = re.search(
            r'[●○◉]\s+(?:Task\s+)?(?:Output|Running|Pending|Working|Processing)\s+[a-zA-Z0-9]+',
            text,
            re.IGNORECASE,
        )
        if task_status_match:
            if current_time - self.env["commandBuffer"]["lastProgressTime"] >= 1.5:
                self.env["runtime"]["DebugManager"].write_debug_out(
                    "Playing task status activity beep",
                    debug.DebugLevel.INFO,
                )
                self.play_activity_beep()
                self.env["commandBuffer"]["lastProgressTime"] = current_time
            return

    def play_progress_tone(self, percentage):
        # Map 0-100% to 400-1200Hz frequency range
        frequency = 400 + (percentage * 8)
        frequency = max(400, min(1200, frequency))  # Clamp to safe range

        # Use Sox directly for clean quiet tones like: play -qn synth .1 tri
        # 400 gain -8
        self.play_quiet_tone(frequency, 0.1)

    def play_activity_beep(self):
        # Single tone for generic activity
        self.play_quiet_tone(800, 0.08)

    def play_quiet_tone(self, frequency, duration):
        """Play a quiet tone using Sox directly with flood protection"""
        import shlex
        import subprocess
        import time

        # Flood protection: prevent beeps closer than 0.1 seconds apart
        current_time = time.time()
        if not hasattr(self, '_last_beep_time'):
            self._last_beep_time = 0
        
        if current_time - self._last_beep_time < 0.1:
            # Skip this beep to prevent audio crackling on low-resource systems
            return
        
        self._last_beep_time = current_time

        # Build the Sox command: play -qn synth <duration> tri <frequency> gain
        # -8
        command = f"play -qn synth {duration} tri {frequency} gain -8"

        try:
            # Only play if sound is enabled
            if self.env["runtime"]["SettingsManager"].get_setting_as_bool(
                "sound", "enabled"
            ):
                subprocess.Popen(
                    shlex.split(command),
                    stdin=None,
                    stdout=None,
                    stderr=None,
                    shell=False,
                )
        except Exception as e:
            self.env["runtime"]["DebugManager"].write_debug_out(
                "Sox tone error: " + str(e), debug.DebugLevel.ERROR
            )

    def is_current_line_prompt(self):
        """Check if the current line looks like a standalone prompt (not command with progress)"""
        import re

        try:
            # Get the current screen content
            if not self.env["screen"]["new_content_text"]:
                return False

            lines = self.env["screen"]["new_content_text"].split("\n")
            if not lines:
                return False

            # Check the last line (most common) and current cursor line for
            # prompt patterns
            lines_to_check = []

            # Add last line (most common for prompts)
            if lines:
                lines_to_check.append(lines[-1])

            # Add current cursor line if different from last line
            if (
                self.env["screen"]["new_cursor"]["y"] < len(lines)
                and self.env["screen"]["new_cursor"]["y"] != len(lines) - 1
            ):
                lines_to_check.append(
                    lines[self.env["screen"]["new_cursor"]["y"]]
                )

            # Standalone prompt patterns (no commands mixed in)
            standalone_prompt_patterns = [
                r"^\s*\$\s*$",  # Just $ (with whitespace)
                r"^\s*#\s*$",  # Just # (with whitespace)
                r"^\s*>\s*$",  # Just > (with whitespace)
                r"^\[.*\]\s*[\\\$#>]\s*$",  # [path]$ without commands
                r"^[a-zA-Z0-9._-]+[\\\$#>]\s*$",  # bash-5.1$ without commands
                # Interactive prompt patterns (these ARE standalone)
                r".*\?\s*\[[YyNn]/[YyNn]\]\s*$",  # ? [Y/n] or ? [y/N] style
                r".*\?\s*\[[Yy]es/[Nn]o\]\s*$",  # ? [Yes/No] style
                # "continue? [Y/n]" style
                r".*continue\?\s*\[[YyNn]/[YyNn]\].*$",
                r"^::.*\?\s*\[[YyNn]/[YyNn]\].*$",  # pacman style prompts
                # Authentication prompts (these ARE standalone)
                r"^\[[Ss]udo\]\s*[Pp]assword\s*for\s+.*:\s*$",  # [sudo] password
                r"^[Pp]assword\s*:\s*$",  # Password:
                r".*[Pp]assword\s*:\s*$",  # general password prompts
                # Continuation prompts (these ARE standalone)
                r"^[Pp]ress\s+any\s+key\s+to\s+continue.*$",  # Press any key
                r"^[Aa]re\s+you\s+sure\?\s*.*$",  # Are you sure?
            ]

            for line in lines_to_check:
                line = line.strip()
                if not line:
                    continue

                # Check if this line contains both a prompt AND other content (like commands)
                # If so, don't treat it as a standalone prompt
                has_prompt_marker = bool(
                    re.search(r".*@.*[\\\$#>]", line)
                    or re.search(r"^\[.*\]\s*[\\\$#>]", line)
                )
                if has_prompt_marker:
                    # If line has prompt marker but also has significant content after it,
                    # it's a command line, not a standalone prompt
                    prompt_end = max(
                        line.rfind("$"),
                        line.rfind("#"),
                        line.rfind(">"),
                        line.rfind("\\"),
                    )
                    if (
                        prompt_end >= 0 and prompt_end < len(line) - 5
                    ):  # More than just whitespace after prompt
                        continue  # This is a command line, not a standalone prompt

                for pattern in standalone_prompt_patterns:
                    try:
                        if re.search(pattern, line):
                            return True
                    except re.error:
                        continue

            return False

        except Exception:
            # If anything fails, assume it's not a prompt to be safe
            return False

    def contains_url(self, text):
        """Check if text contains URLs that might cause false progress detection"""
        import re
        
        # Specific URL patterns - only match actual URLs, not filenames
        url_patterns = [
            r"\S+://\S+\.\S{2,}",         # Any protocol:// with domain.ext
            r"www\.[^\s]+\.[a-zA-Z]{2,}",  # www.domain.ext patterns
        ]
        
        for pattern in url_patterns:
            if re.search(pattern, text, re.IGNORECASE):
                return True
        return False

    def has_progress_status_fields(self, text):
        """Recognize dense key=value status lines from terminal tools."""
        import re

        if "\n" in text or self.contains_url(text):
            return False

        fields = re.findall(r"\b([a-zA-Z][a-zA-Z0-9_-]*)=\s*\S+", text)
        if len(fields) < 3:
            return False

        field_names = {field.lower() for field in fields}
        progress_fields = {
            "frame",
            "fps",
            "size",
            "time",
            "bitrate",
            "speed",
            "elapsed",
            "dup",
            "drop",
        }
        if len(field_names & progress_fields) < 3:
            return False

        has_time_field = bool(
            re.search(
                r"\b(?:time|elapsed|eta)=\s*\d+(?::\d{2}){1,2}(?:\.\d+)?\b",
                text,
                re.IGNORECASE,
            )
        )
        has_rate_field = bool(
            re.search(
                r"\b(?:speed|fps|bitrate)=\s*[\d.]+[a-zA-Z/]*\b",
                text,
                re.IGNORECASE,
            )
        )

        return has_time_field and has_rate_field

    def set_callback(self, callback):
        pass
