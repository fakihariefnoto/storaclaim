import AppKit
import SwiftUI
import StoraClaimCore

@MainActor
final class SettingsWindowController {
    private let model: AppModel
    private var window: NSWindow?

    init(model: AppModel) {
        self.model = model
    }

    func show() {
        if window == nil {
            let hosting = NSHostingController(rootView: SettingsView(model: model))
            let newWindow = NSWindow(contentViewController: hosting)
            newWindow.title = "StoraClaim Settings"
            newWindow.styleMask = [.titled, .closable, .miniaturizable]
            newWindow.isReleasedWhenClosed = false
            newWindow.setContentSize(NSSize(width: 500, height: 400))
            newWindow.center()
            newWindow.setFrameAutosaveName("StoraClaimSettingsWindow")
            window = newWindow
        }
        NSApp.activate(ignoringOtherApps: true)
        window?.makeKeyAndOrderFront(nil)
    }
}
