#!/usr/bin/env python3
# -*- coding: utf-8 -*-

# Fenrir TTY screen reader
# By Chrys, Storm Dragon, and contributers.

from fenrirscreenreader.commands.vmenu_navigation.vmenu_search_base import VMenuSearchCommand

class command(VMenuSearchCommand):
    def __init__(self):
        super().__init__('a')
