#!/usr/bin/env python3
# -*- coding: utf-8 -*-

# Fenrir TTY screen reader
# By Chrys, Storm Dragon, and contributers.

from fenrirscreenreader.core import debug
import re

class command():
    def __init__(self):
        pass
        
    def initialize(self, environment):
        self.env = environment
        # Use commandBuffer like other commands
        if 'silenceUntilPrompt' not in self.env['commandBuffer']:
            self.env['commandBuffer']['silenceUntilPrompt'] = False
        
    def shutdown(self):
        pass
        
    def getDescription(self):
        return _('Toggle speech silence until shell prompt returns')
        
    def run(self):
        if self.env['commandBuffer']['silenceUntilPrompt']:
            self.disableSilence()
        else:
            self.enableSilence()
            
    def enableSilence(self):
        self.env['commandBuffer']['silenceUntilPrompt'] = True
        self.env['runtime']['outputManager'].presentText(_("Speech silenced until prompt returns"), soundIcon='SpeechOff', interrupt=True)
        # Disable speech but don't use the normal temp disable that reactivates on keypress
        self.env['runtime']['settingsManager'].setSetting('speech', 'enabled', 'False')
        
    def disableSilence(self):
        self.env['commandBuffer']['silenceUntilPrompt'] = False
        # Re-enable speech
        self.env['runtime']['settingsManager'].setSetting('speech', 'enabled', 'True')
        self.env['runtime']['outputManager'].presentText(_("Speech restored"), soundIcon='SpeechOn', interrupt=True)
        
    def checkForPrompt(self, text):
        """Check if the current line contains a shell prompt pattern"""
        if not self.env['commandBuffer']['silenceUntilPrompt']:
            return False
            
        # First check for exact matches from settings (with backward compatibility)
        try:
            exactMatches = self.env['runtime']['settingsManager'].getSetting('prompt', 'exactMatches')
            if exactMatches:
                exactList = [match.strip() for match in exactMatches.split(',') if match.strip()]
                for exactMatch in exactList:
                    if text.strip() == exactMatch:
                        self.env['runtime']['debug'].writeDebugOut("Found exact prompt match: " + exactMatch, debug.debugLevel.INFO)
                        self.disableSilence()
                        return True
        except:
            # Prompt section doesn't exist in settings, skip custom exact matches
            pass
        
        # Get custom patterns from settings (with backward compatibility)
        promptPatterns = []
        try:
            customPatterns = self.env['runtime']['settingsManager'].getSetting('prompt', 'customPatterns')
            # Add custom patterns from settings if they exist
            if customPatterns:
                customList = [pattern.strip() for pattern in customPatterns.split(',') if pattern.strip()]
                promptPatterns.extend(customList)
        except:
            # Prompt section doesn't exist in settings, skip custom patterns
            pass
        
        # Add default shell prompt patterns
        promptPatterns.extend([
            r'^\s*\\\$\s*$',  # Just $ (with whitespace)
            r'^\s*#\s*$',   # Just # (with whitespace)  
            r'^\s*>\s*$',   # Just > (with whitespace)
            r'.*@.*[\\\$#>]\s*$',  # Contains @ and ends with prompt char (user@host style)
            r'^\[.*\]\s*[\\\$#>]\s*$',  # [anything]$ style prompts
            r'^[a-zA-Z0-9._-]+[\\\$#>]\s*$',  # Simple shell names like bash-5.1$
        ])
        
        for pattern in promptPatterns:
            try:
                if re.search(pattern, text.strip()):
                    self.env['runtime']['debug'].writeDebugOut("Found prompt pattern: " + pattern, debug.debugLevel.INFO)
                    self.disableSilence()
                    return True
            except re.error as e:
                # Invalid regex pattern, skip it and log the error
                self.env['runtime']['debug'].writeDebugOut("Invalid prompt pattern: " + pattern + " Error: " + str(e), debug.debugLevel.ERROR)
                continue
                
        return False
        
    def setCallback(self, callback):
        pass