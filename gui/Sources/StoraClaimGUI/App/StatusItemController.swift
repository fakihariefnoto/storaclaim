import AppKit
import Observation
import SwiftUI
import StoraClaimCore

@MainActor
final class StatusItemController: NSObject {
    private let model: AppModel
    private let statusItem: NSStatusItem
    private let popover: NSPopover
    private let settingsController: SettingsWindowController

    init(model: AppModel) {
        self.model = model
        self.statusItem = NSStatusBar.system.statusItem(withLength: NSStatusItem.variableLength)
        self.popover = NSPopover()
        self.settingsController = SettingsWindowController(model: model)
        super.init()

        popover.behavior = .transient
        popover.animates = true
        popover.contentSize = NSSize(width: 400, height: 620)
        popover.contentViewController = NSHostingController(
            rootView: PopoverRootView(
                model: model,
                onOpenSettings: { [weak self] in
                    self?.showSettings()
                }
            )
        )
    }

    func install() {
        if let button = statusItem.button {
            button.image = Self.statusIcon()
            button.imagePosition = .imageLeading
            button.font = NSFont.monospacedDigitSystemFont(ofSize: 12, weight: .regular)
            button.target = self
            button.action = #selector(statusItemClicked(_:))
            button.sendAction(on: [.leftMouseUp, .rightMouseUp])
            button.toolTip = "StoraClaim"
        }
        updateStatusItem()
        observeModel()
    }

    private static func statusIcon() -> NSImage? {
        let image = NSImage(systemSymbolName: "internaldrive", accessibilityDescription: "StoraClaim")
        image?.isTemplate = true
        return image
    }

    // MARK: - Click handling

    @objc private func statusItemClicked(_ sender: Any?) {
        let event = NSApp.currentEvent
        let isRightClick = event?.type == .rightMouseUp
            || event?.modifierFlags.contains(.control) == true
        if isRightClick {
            showContextMenu()
        } else {
            togglePopover()
        }
    }

    private func togglePopover() {
        if popover.isShown {
            popover.performClose(nil)
        } else {
            showPopover()
        }
    }

    private func showPopover() {
        guard let button = statusItem.button else { return }
        NSApp.activate(ignoringOtherApps: true)
        popover.show(relativeTo: button.bounds, of: button, preferredEdge: .minY)
        model.reloadHistory()
        Task { await model.refreshIfStale() }
    }

    private func showContextMenu() {
        let menu = NSMenu()

        let showItem = NSMenuItem(title: "Show Stats", action: #selector(menuShowStats), keyEquivalent: "")
        showItem.target = self
        menu.addItem(showItem)

        let scanItem = NSMenuItem(title: "Scan Now", action: #selector(menuScan), keyEquivalent: "")
        scanItem.target = self
        menu.addItem(scanItem)

        menu.addItem(.separator())

        let configItem = NSMenuItem(title: "Open Config File…", action: #selector(menuOpenConfig), keyEquivalent: "")
        configItem.target = self
        menu.addItem(configItem)

        let settingsItem = NSMenuItem(title: "Settings…", action: #selector(menuSettings), keyEquivalent: ",")
        settingsItem.target = self
        menu.addItem(settingsItem)

        menu.addItem(.separator())

        let quitItem = NSMenuItem(title: "Quit StoraClaim", action: #selector(menuQuit), keyEquivalent: "q")
        quitItem.target = self
        menu.addItem(quitItem)

        guard let button = statusItem.button else { return }
        NSApp.activate(ignoringOtherApps: true)
        menu.popUp(positioning: nil, at: NSPoint(x: 0, y: button.bounds.height + 5), in: button)
    }

    @objc private func menuShowStats() {
        showPopover()
    }

    @objc private func menuScan() {
        Task { await model.scan() }
    }

    @objc private func menuOpenConfig() {
        AppActions.openConfig()
    }

    @objc private func menuSettings() {
        showSettings()
    }

    private func showSettings() {
        popover.performClose(nil)
        settingsController.show()
    }

    @objc private func menuQuit() {
        AppActions.quit()
    }

    // MARK: - Status item title

    private func observeModel() {
        withObservationTracking {
            _ = model.preferences.showReclaimableInMenuBar
            _ = model.report?.totals.reclaimable
        } onChange: { [weak self] in
            Task { @MainActor [weak self] in
                self?.updateStatusItem()
                self?.observeModel()
            }
        }
    }

    private func updateStatusItem() {
        guard let button = statusItem.button else { return }
        button.image = Self.statusIcon()
        if model.preferences.showReclaimableInMenuBar,
           let report = model.report,
           report.totals.reclaimable > 0 {
            button.title = " " + ByteFormat.string(report.totals.reclaimable)
        } else {
            button.title = ""
        }
    }
}
