#!/usr/bin/env python3

from fenrirscreenreader.core.i18n import _

import os
import importlib.util

# Load base configuration class
_base_path = os.path.join(os.path.dirname(__file__), '..', 'config_base.py')
_spec = importlib.util.spec_from_file_location("config_base", _base_path)
_module = importlib.util.module_from_spec(_spec)
_spec.loader.exec_module(_module)
ConfigCommand = _module.ConfigCommand


class command(ConfigCommand):
    def __init__(self):
        super().__init__()

    def getDescription(self):
        return "Create backup of current configuration"

    def run(self):
        self.presentText("Creating configuration backup...")

        success, message = self.backupConfig(announce=False)

        if success:
            # Force the message to be queued and spoken
            self.env['runtime']['outputManager'].presentText(
                "Configuration backup created successfully", interrupt=False, flush=False)
        else:
            self.env['runtime']['outputManager'].presentText(
                "Failed to create configuration backup", interrupt=False, flush=False)
