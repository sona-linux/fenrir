#!/usr/bin/env python3
# -*- coding: utf-8 -*-

# Fenrir TTY screen reader
# By Chrys, Storm Dragon, and contributors.


from fenrirscreenreader.core.i18n import _


class command:
    def __init__(self):
        pass

    def initialize(self, environment):
        self.env = environment

    def shutdown(self):
        pass

    def get_description(self):
        return _("enter or leave tutorial mode")

    def run(self):
        help_manager = self.env["runtime"]["HelpManager"]
        was_active = help_manager.is_tutorial_mode()
        help_manager.toggle_tutorial_mode()
        is_active = help_manager.is_tutorial_mode()
        if was_active and is_active:
            self.env["runtime"]["OutputManager"].present_text(
                _(
                    "Unable to exit tutorial mode because exclusive keyboard "
                    "capture could not be released. Press Fenrir+F1 or Escape "
                    "to try again."
                ),
                interrupt=True,
            )
        elif is_active:
            self.env["runtime"]["OutputManager"].present_text(
                _(
                    "Entering tutorial mode. In this mode commands are "
                    "described but not executed. Use up and down to browse "
                    "actions and left and right to switch between Active "
                    "actions, Unbound actions, and Plugins. Press Space to "
                    "repeat the current item. To exit tutorial mode press "
                    "Fenrir+F1 or Escape. Active actions."
                ),
                interrupt=True,
            )
            if self.env["runtime"]["HelpManager"].is_capture_degraded():
                self.env["runtime"]["OutputManager"].present_text(
                    _(
                        "Warning: full keyboard capture is unavailable. "
                        "Unbound keys may reach the active application."
                    ),
                    interrupt=False,
                )
        else:
            self.env["runtime"]["OutputManager"].present_text(
                _(
                    "Exiting tutorial mode. To enter tutorial mode again "
                    "press Fenrir+F1"
                ),
                interrupt=True,
            )

    def set_callback(self, callback):
        pass
