class command():
    def initialize(self, environment):
        self.env = environment
        self.emoji = "😁"
    
    def shutdown(self):
        pass
    
    def setCallback(self, callback):
        pass
    
    def getDescription(self):
        return "Beaming face with smiling eyes emoji"
    
    def run(self):
        self.env["runtime"]["MemoryManager"].add_value_to_first_index(
            "clipboardHistory", self.emoji
        )
        self.env["runtime"]["OutputManager"].present_text(
            "Added beaming face to clipboard", 
            interrupt=False, flush=False
        )
