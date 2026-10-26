from fenrirscreenreader.core.i18n import _

class command():
    def initialize(self, environment):
        self.env = environment
        self.emoji = "🐺"
    
    def shutdown(self):
        pass
    
    def setCallback(self, callback):
        pass
    
    def getDescription(self):
        return _("Wolf emoji - The mighty Fenrir!")
    
    def run(self):
        self.env["runtime"]["MemoryManager"].add_value_to_first_index(
            "clipboardHistory", self.emoji
        )
        self.env["runtime"]["OutputManager"].present_text(
            _("Added the mighty wolf Fenrir to clipboard"),
            interrupt=False, flush=False
        )
