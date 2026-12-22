import AppKit

@MainActor
enum AppActions {
    static func openConfig() {
        let home = FileManager.default.homeDirectoryForCurrentUser
        let url = home.appendingPathComponent(".config/storaclaim/config.yaml")
        if FileManager.default.fileExists(atPath: url.path) {
            NSWorkspace.shared.open(url)
        } else {
            NSApp.activate(ignoringOtherApps: true)
            let alert = NSAlert()
            alert.messageText = "No storaclaim config yet"
            alert.informativeText = "Run `storaclaim init` in Terminal to create ~/.config/storaclaim/config.yaml, then scan again."
            alert.addButton(withTitle: "OK")
            alert.runModal()
        }
    }

    static func quit() {
        NSApp.terminate(nil)
    }
}
