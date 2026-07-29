#!/usr/bin/env python3
# -*- coding: utf-8 -*-

# Fenrir TTY screen reader
# By Chrys, Storm Dragon, and contributors.


def parse_synthesis_voice_line(voice_line):
    """Parse one column-aligned spd-say synthesis voice row."""
    fields = voice_line.rsplit(maxsplit=2)
    if len(fields) != 3:
        return None

    name, language, variant = (field.strip() for field in fields)
    if not name:
        return None
    return name, language, variant


def get_synthesis_voice_name(module, voice_line):
    """Return the value Speech Dispatcher expects for voice selection."""
    voice_data = parse_synthesis_voice_line(voice_line)
    if voice_data is None:
        return None

    name, language, variant = voice_data
    if module.lower() != "espeak-ng":
        return name

    language = language.lower()
    variant = variant.lower()
    if not language:
        return None
    if variant and variant != "none":
        return f"{language}+{variant}"
    return language
