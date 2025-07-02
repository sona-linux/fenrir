#!/usr/bin/env python3
# -*- coding: utf-8 -*-

# Fenrir TTY screen reader
# By Chrys, Storm Dragon, and contributers.

from fenrirscreenreader.core import debug
from fenrirscreenreader.core.i18n import _
from fenrirscreenreader.core import inputData
import os
import inspect
import time
import traceback
currentdir = os.path.dirname(
    os.path.realpath(
        os.path.abspath(
            inspect.getfile(
                inspect.currentframe()))))
fenrirPath = os.path.dirname(currentdir)


class inputManager():
    def __init__(self):
        self.shortcutType = 'KEY'
        self.executeDeviceGrab = False
        self.lastDetectedDevices = None

    def setShortcutType(self, shortcutType='KEY'):
        if shortcutType in ['KEY', 'BYTE']:
            self.shortcutType = shortcutType

    def getShortcutType(self):
        return self.shortcutType

    def initialize(self, environment):
        self.env = environment
        self.env['runtime']['settingsManager'].loadDriver(
            self.env['runtime']['settingsManager'].getSetting(
                'keyboard', 'driver'), 'inputDriver')
        self.updateInputDevices()

        # init LEDs with current state
        self.env['input']['newNumLock'] = self.env['runtime']['inputDriver'].getLedState()
        self.env['input']['oldNumLock'] = self.env['input']['newNumLock']
        self.env['input']['newCapsLock'] = self.env['runtime']['inputDriver'].getLedState(
            1)
        self.env['input']['oldCapsLock'] = self.env['input']['newCapsLock']
        self.env['input']['newScrollLock'] = self.env['runtime']['inputDriver'].getLedState(
            2)
        self.env['input']['oldScrollLock'] = self.env['input']['newScrollLock']
        self.lastDeepestInput = []
        self.lastEvent = None
        self.env['input']['shortcutRepeat'] = 1
        self.lastInputTime = time.time()

    def shutdown(self):
        self.removeAllDevices()
        self.env['runtime']['settingsManager'].shutdownDriver('inputDriver')

    def getInputEvent(self):
        event = None
        try:
            event = self.env['runtime']['inputDriver'].getInputEvent()
        except Exception as e:
            self.env['runtime']['debug'].writeDebugOut(
                'inputManager getInputEvent: Error getting input event: ' + str(e),
                debug.debugLevel.ERROR)
        return event

    def setExecuteDeviceGrab(self, newExecuteDeviceGrab=True):
        self.executeDeviceGrab = newExecuteDeviceGrab

    def handleDeviceGrab(self, force=False):
        if force:
            self.setExecuteDeviceGrab()
        if not self.executeDeviceGrab:
            return
        if self.env['input']['eventBuffer'] != []:
            return
        if not self.noKeyPressed():
            return
        if not self.env['runtime']['settingsManager'].getSettingAsBool(
                'keyboard', 'grabDevices'):
            self.executeDeviceGrab = False
            return

        # Add maximum retries to prevent infinite loops
        maxRetries = 5
        retryCount = 0
        grabTimeout = 3  # Timeout in seconds
        startTime = time.time()

        if self.env['runtime']['screenManager'].getCurrScreenIgnored():
            while not self.ungrabAllDevices():
                retryCount += 1
                if retryCount >= maxRetries or (
                        time.time() - startTime) > grabTimeout:
                    self.env['runtime']['debug'].writeDebugOut(
                        "Failed to ungrab devices after multiple attempts", debug.debugLevel.ERROR)
                    # Force a release of devices if possible through
                    # alternative means
                    try:
                        self.env['runtime']['inputDriver'].forceUngrab()
                    except Exception as e:
                        self.env['runtime']['debug'].writeDebugOut(
                            'inputManager handleDeviceGrab: Error forcing ungrab: ' + str(e),
                            debug.debugLevel.ERROR)
                    break
                time.sleep(0.25)
                self.env['runtime']['debug'].writeDebugOut(
                    f"retry ungrabAllDevices {retryCount}/{maxRetries}", debug.debugLevel.WARNING)
        else:
            while not self.grabAllDevices():
                retryCount += 1
                if retryCount >= maxRetries or (
                        time.time() - startTime) > grabTimeout:
                    self.env['runtime']['debug'].writeDebugOut(
                        "Failed to grab devices after multiple attempts", debug.debugLevel.ERROR)
                    # Continue without grabbing input - limited functionality
                    # but not locked
                    break
                time.sleep(0.25)
                self.env['runtime']['debug'].writeDebugOut(
                    f"retry grabAllDevices {retryCount}/{maxRetries}", debug.debugLevel.WARNING)

        self.executeDeviceGrab = False

    def sendKeys(self, keyMacro):
        for e in keyMacro:
            key = ''
            value = 0
            if len(e) != 2:
                continue
            if isinstance(e[0], int) and isinstance(e[1], str):
                key = e[1].upper()
                value = e[0]
            elif isinstance(e[1], int) and isinstance(e[0], str):
                key = e[0].upper()
                value = e[1]
            else:
                continue
            if key.upper() == 'SLEEP':
                time.sleep(value)
            else:
                self.env['runtime']['inputDriver'].sendKey(key, value)

    def getLastEvent(self):
        return self.lastEvent

    def handleInputEvent(self, eventData):
        if not eventData:
            return
        self.lastEvent = eventData
        # a hang apears.. try to fix
        if self.env['input']['eventBuffer'] == []:
            if self.env['input']['currInput'] != []:
                self.env['input']['currInput'] = []
                self.env['input']['shortcutRepeat'] = 1

        self.env['input']['prevInput'] = self.env['input']['currInput'].copy()
        if eventData['EventState'] == 0:
            if eventData['EventName'] in self.env['input']['currInput']:
                self.env['input']['currInput'].remove(eventData['EventName'])
                if len(self.env['input']['currInput']) > 1:
                    self.env['input']['currInput'] = sorted(
                        self.env['input']['currInput'])
                elif len(self.env['input']['currInput']) == 0:
                    self.env['input']['shortcutRepeat'] = 1
                self.lastInputTime = time.time()
        elif eventData['EventState'] == 1:
            if not eventData['EventName'] in self.env['input']['currInput']:
                self.env['input']['currInput'].append(eventData['EventName'])
                if len(self.env['input']['currInput']) > 1:
                    self.env['input']['currInput'] = sorted(
                        self.env['input']['currInput'])
                if len(
                        self.lastDeepestInput) < len(
                        self.env['input']['currInput']):
                    self.setLastDeepestInput(
                        self.env['input']['currInput'].copy())
                elif self.lastDeepestInput == self.env['input']['currInput']:
                    if time.time() - self.lastInputTime <= self.env['runtime']['settingsManager'].getSettingAsFloat(
                            'keyboard', 'doubleTapTimeout'):
                        self.env['input']['shortcutRepeat'] += 1
                    else:
                        self.env['input']['shortcutRepeat'] = 1
                self.handleLedStates(eventData)
                self.lastInputTime = time.time()
        elif eventData['EventState'] == 2:
            self.lastInputTime = time.time()

        self.env['input']['oldNumLock'] = self.env['input']['newNumLock']
        self.env['input']['newNumLock'] = self.env['runtime']['inputDriver'].getLedState()
        self.env['input']['oldCapsLock'] = self.env['input']['newCapsLock']
        self.env['input']['newCapsLock'] = self.env['runtime']['inputDriver'].getLedState(
            1)
        self.env['input']['oldScrollLock'] = self.env['input']['newScrollLock']
        self.env['input']['newScrollLock'] = self.env['runtime']['inputDriver'].getLedState(
            2)
        self.env['runtime']['debug'].writeDebugOut(
            "currInput " + str(self.env['input']['currInput']), debug.debugLevel.INFO)
        if self.noKeyPressed():
            self.env['input']['prevInput'] = []

    def handleLedStates(self, mEvent):
        if self.currKeyIsModifier():
            return
        try:
            if mEvent['EventName'] == 'KEY_NUMLOCK':
                self.env['runtime']['inputDriver'].toggleLedState()
            elif mEvent['EventName'] == 'KEY_CAPSLOCK':
                self.env['runtime']['inputDriver'].toggleLedState(1)
            elif mEvent['EventName'] == 'KEY_SCROLLLOCK':
                self.env['runtime']['inputDriver'].toggleLedState(2)
        except Exception as e:
            self.env['runtime']['debug'].writeDebugOut(
                'inputManager handleLedStates: Error toggling LED state: ' + str(e),
                debug.debugLevel.ERROR)

    def grabAllDevices(self):
        if self.env['runtime']['settingsManager'].getSettingAsBool(
                'keyboard', 'grabDevices'):
            try:
                return self.env['runtime']['inputDriver'].grabAllDevices()
            except Exception as e:
                return False
        return True

    def ungrabAllDevices(self):
        if self.env['runtime']['settingsManager'].getSettingAsBool(
                'keyboard', 'grabDevices'):
            try:
                return self.env['runtime']['inputDriver'].ungrabAllDevices()
            except Exception as e:
                return False
        return True

    def handlePlugInputDevice(self, eventData):
        for deviceEntry in eventData:
            self.updateInputDevices(deviceEntry['device'])

    def updateInputDevices(self, newDevice=None):
        try:
            self.env['runtime']['inputDriver'].updateInputDevices(newDevice)
        except Exception as e:
            self.env['runtime']['debug'].writeDebugOut(
                'inputManager updateInputDevices: Error updating input devices: ' + str(e),
                debug.debugLevel.ERROR)
        try:
            if self.env['runtime']['screenManager']:
                self.handleDeviceGrab(force=True)
        except Exception as e:
            self.env['runtime']['debug'].writeDebugOut(
                'inputManager updateInputDevices: Error handling device grab: ' + str(e),
                debug.debugLevel.ERROR)

    def removeAllDevices(self):
        try:
            self.env['runtime']['inputDriver'].removeAllDevices()
        except Exception as e:
            self.env['runtime']['debug'].writeDebugOut(
                'inputManager removeAllDevices: Error removing devices: ' + str(e),
                debug.debugLevel.ERROR)

    def convertEventName(self, eventName):
        if not eventName:
            return ''
        if eventName == '':
            return ''
        eventName = eventName.upper()
        if eventName == 'KEY_LEFTCTRL':
            eventName = 'KEY_CTRL'
        elif eventName == 'KEY_RIGHTCTRL':
            eventName = 'KEY_CTRL'
        elif eventName == 'KEY_LEFTSHIFT':
            eventName = 'KEY_SHIFT'
        elif eventName == 'KEY_RIGHTSHIFT':
            eventName = 'KEY_SHIFT'
        elif eventName == 'KEY_LEFTALT':
            eventName = 'KEY_ALT'
        elif eventName == 'KEY_RIGHTALT':
            eventName = 'KEY_ALT'
        elif eventName == 'KEY_LEFTMETA':
            eventName = 'KEY_META'
        elif eventName == 'KEY_RIGHTMETA':
            eventName = 'KEY_META'
        if self.isFenrirKey(eventName):
            eventName = 'KEY_FENRIR'
        if self.isScriptKey(eventName):
            eventName = 'KEY_SCRIPT'
        return eventName

    def clearEventBuffer(self):
        try:
            self.env['runtime']['inputDriver'].clearEventBuffer()
        except Exception as e:
            pass

    def setLastDeepestInput(self, currentDeepestInput):
        self.lastDeepestInput = currentDeepestInput

    def clearLastDeepInput(self):
        self.lastDeepestInput = []

    def getLastInputTime(self):
        return self.lastInputTime

    def getLastDeepestInput(self):
        return self.lastDeepestInput

    def writeEventBuffer(self):
        try:
            if self.env['runtime']['settingsManager'].getSettingAsBool(
                    'keyboard', 'grabDevices'):
                self.env['runtime']['inputDriver'].writeEventBuffer()
            self.clearEventBuffer()
        except Exception as e:
            self.env['runtime']['debug'].writeDebugOut(
                "Error while writeUInput", debug.debugLevel.ERROR)
            self.env['runtime']['debug'].writeDebugOut(
                str(e), debug.debugLevel.ERROR)

    def noKeyPressed(self):
        return self.env['input']['currInput'] == []

    def isKeyPress(self):
        return (
            self.env['input']['prevInput'] == []) and (
            self.env['input']['currInput'] != [])

    def getPrevDeepestShortcut(self):
        shortcut = []
        shortcut.append(self.env['input']['shortcutRepeat'])
        shortcut.append(self.getLastDeepestInput())
        return str(shortcut)

    def getPrevShortcut(self):
        shortcut = []
        shortcut.append(self.env['input']['shortcutRepeat'])
        shortcut.append(self.env['input']['prevInput'])
        return str(shortcut)

    def getCurrShortcut(self, inputSequence=None):
        shortcut = []
        shortcut.append(self.env['input']['shortcutRepeat'])

        numpadKeys = [
            'KEY_KP0',
            'KEY_KP1',
            'KEY_KP2',
            'KEY_KP3',
            'KEY_KP4',
            'KEY_KP5',
            'KEY_KP6',
            'KEY_KP7',
            'KEY_KP8',
            'KEY_KP9',
            'KEY_KPDOT',
            'KEY_KPPLUS',
            'KEY_KPMINUS',
            'KEY_KPASTERISK',
            'KEY_KPSLASH',
            'KEY_KPENTER',
            'KEY_KPEQUAL']
        if inputSequence:
            # Check if any key in the sequence is a numpad key and numlock is ON
            # If numlock is ON and any key in the sequence is a numpad key,
            # return an empty shortcut
            if not self.env['runtime']['cursorManager'].shouldProcessNumpadCommands(
            ):
                for key in inputSequence:
                    if key in numpadKeys:
                        # Return an empty/invalid shortcut that won't match any
                        # command
                        return "[]"

            shortcut.append(inputSequence)
        else:
            # Same check for current input

            if not self.env['runtime']['cursorManager'].shouldProcessNumpadCommands(
            ):
                for key in self.env['input']['currInput']:
                    if key in numpadKeys:
                        # Return an empty/invalid shortcut that won't match any
                        # command
                        return "[]"

            shortcut.append(self.env['input']['currInput'])

        if len(
                self.env['input']['prevInput']) < len(
                self.env['input']['currInput']):
            if self.env['input']['shortcutRepeat'] > 1 and not self.shortcutExists(
                    str(shortcut)):
                shortcut = []
                self.env['input']['shortcutRepeat'] = 1
                shortcut.append(self.env['input']['shortcutRepeat'])
                shortcut.append(self.env['input']['currInput'])
        self.env['runtime']['debug'].writeDebugOut(
            "currShortcut " + str(shortcut), debug.debugLevel.INFO)
        return str(shortcut)

    def currKeyIsModifier(self):
        if len(self.getLastDeepestInput()) != 1:
            return False
        return (self.env['input']['currInput'][0] == 'KEY_FENRIR') or (
            self.env['input']['currInput'][0] == 'KEY_SCRIPT')

    def isFenrirKey(self, eventName):
        return eventName in self.env['input']['fenrirKey']

    def isScriptKey(self, eventName):
        return eventName in self.env['input']['scriptKey']

    def getCommandForShortcut(self, shortcut):
        if not self.shortcutExists(shortcut):
            return ''
        return self.env['bindings'][shortcut]

    def keyEcho(self, eventData=None):
        if not eventData:
            eventData = self.getLastEvent()
            if not eventData:
                return
        keyName = ''
        if eventData['EventState'] == 1:
            keyName = eventData['EventName'].lower()
            if keyName.startswith('key_'):
                keyName = keyName[4:]
                self.env['runtime']['outputManager'].presentText(
                    _(keyName), interrupt=True)

    def shortcutExists(self, shortcut):
        return (shortcut in self.env['bindings'])

    def loadShortcuts(self, kbConfigPath=fenrirPath +
                      '/../../config/keyboard/desktop.conf'):
        kbConfig = open(kbConfigPath, "r")
        while (True):
            invalid = False
            line = kbConfig.readline()
            if not line:
                break
            line = line.replace('\n', '')
            if line.replace(" ", "") == '':
                continue
            if line.replace(" ", "").startswith("#"):
                continue
            if line.count("=") != 1:
                continue
            sepLine = line.split('=')
            commandName = sepLine[1].upper()
            sepLine[0] = sepLine[0].replace(" ", "")
            sepLine[0] = sepLine[0].replace("'", "")
            sepLine[0] = sepLine[0].replace('"', "")
            keys = sepLine[0].split(',')
            shortcutKeys = []
            shortcutRepeat = 1
            shortcut = []
            for key in keys:
                try:
                    shortcutRepeat = int(key)
                except Exception as e:
                    if not self.isValidKey(key.upper()):
                        self.env['runtime']['debug'].writeDebugOut(
                            "invalid key : " + key.upper() + ' command:' + commandName,
                            debug.debugLevel.WARNING)
                        invalid = True
                        break
                    shortcutKeys.append(key.upper())
            if invalid:
                continue
            shortcut.append(shortcutRepeat)
            shortcut.append(sorted(shortcutKeys))
            if len(shortcutKeys) != 1 and 'KEY_FENRIR' not in shortcutKeys:
                self.env['runtime']['debug'].writeDebugOut(
                    "invalid shortcut (missing KEY_FENRIR): " +
                    str(shortcut) +
                    ' command:' +
                    commandName,
                    debug.debugLevel.ERROR)
                continue
            self.env['runtime']['debug'].writeDebugOut(
                "Shortcut: " +
                str(shortcut) +
                ' command:' +
                commandName,
                debug.debugLevel.INFO,
                onAnyLevel=True)
            self.env['bindings'][str(shortcut)] = commandName
            self.env['rawBindings'][str(shortcut)] = shortcut
        kbConfig.close()
        # fix bindings
        self.env['bindings'][str(
            [1, ['KEY_F1', 'KEY_FENRIR']])] = 'TOGGLE_TUTORIAL_MODE'

    def isValidKey(self, key):
        return key in inputData.keyNames

    def setLastDetectedDevices(self, devices):
        self.lastDetectedDevices = devices

    def getLastDetectedDevices(self):
        return self.lastDetectedDevices

    def reloadShortcuts(self):
        """Reload keyboard shortcuts from current layout setting"""
        # Clear existing bindings
        self.env['bindings'].clear()
        self.env['rawBindings'].clear()

        # Get current layout path
        layout_setting = self.env['runtime']['settingsManager'].getSetting(
            'keyboard', 'keyboardLayout')

        # Resolve full path if needed
        if not os.path.exists(layout_setting):
            settingsRoot = '/etc/fenrirscreenreader/'
            if not os.path.exists(settingsRoot):
                import fenrirscreenreader
                fenrirPath = os.path.dirname(fenrirscreenreader.__file__)
                settingsRoot = fenrirPath + '/../../config/'

            layout_path = settingsRoot + 'keyboard/' + layout_setting + '.conf'
            if not os.path.exists(layout_path):
                # Fallback to default if layout not found
                layout_path = settingsRoot + 'keyboard/desktop.conf'
        else:
            layout_path = layout_setting

        # Reload shortcuts
        self.loadShortcuts(layout_path)

        self.env['runtime']['debug'].writeDebugOut(
            "Reloaded shortcuts from: " + layout_path,
            debug.debugLevel.INFO,
            onAnyLevel=True
        )
