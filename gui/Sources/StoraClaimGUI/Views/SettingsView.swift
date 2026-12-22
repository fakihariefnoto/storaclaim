import SwiftUI
import StoraClaimCore

struct SettingsView: View {
    let model: AppModel
    @State private var testResult: BinaryTestResult?
    @State private var isTesting = false

    var body: some View {
        Form {
            Section {
                TextField(
                    "Binary path",
                    text: Binding(
                        get: { model.preferences.cliPathOverride },
                        set: { model.setCLIPathOverride($0) }
                    ),
                    prompt: Text("Auto-detect (leave empty)")
                )
                .textFieldStyle(.roundedBorder)

                HStack(spacing: 8) {
                    Button("Test") {
                        isTesting = true
                        testResult = nil
                        let path = model.preferences.cliPathOverride
                        Task {
                            let result = await model.testBinary(path)
                            testResult = result
                            isTesting = false
                        }
                    }
                    .disabled(isTesting)

                    if isTesting {
                        ProgressView().controlSize(.small)
                    }
                    if let testResult {
                        switch testResult {
                        case .success(_, let version):
                            Text(version)
                                .font(.caption)
                                .foregroundStyle(.green)
                                .lineLimit(2)
                        case .failure(let message):
                            Text(message)
                                .font(.caption)
                                .foregroundStyle(.red)
                                .lineLimit(3)
                        }
                    }
                }

                if let resolved = model.resolvedBinaryPath {
                    Text("Active binary: \(resolved)")
                        .font(.caption)
                        .foregroundStyle(.secondary)
                        .textSelection(.enabled)
                }

                Text("Empty searches Homebrew, /usr/local/bin, ~/.local/bin, ~/go/bin, then your login-shell PATH.")
                    .font(.caption)
                    .foregroundStyle(.secondary)
            } header: {
                Text("storaclaim CLI")
            }

            Section {
                Picker(
                    "Refresh on popover open",
                    selection: Binding(
                        get: { model.preferences.refreshInterval },
                        set: { model.setRefreshInterval($0) }
                    )
                ) {
                    ForEach(RefreshInterval.allCases) { interval in
                        Text(interval.label).tag(interval)
                    }
                }
                Text("Cached stats always show instantly; a background scan starts when the cache is older than this.")
                    .font(.caption)
                    .foregroundStyle(.secondary)
            } header: {
                Text("Scanning")
            }

            Section {
                Toggle(
                    "Show reclaimable size next to menu bar icon",
                    isOn: Binding(
                        get: { model.preferences.showReclaimableInMenuBar },
                        set: { model.setShowReclaimableInMenuBar($0) }
                    )
                )
                if let report = model.report {
                    Text("Preview: \(ByteFormat.string(report.totals.reclaimable)) reclaimable")
                        .font(.caption)
                        .foregroundStyle(.secondary)
                }
            } header: {
                Text("Menu bar")
            } footer: {
                Text("Config file and scan rules stay in ~/.config/storaclaim/config.yaml.")
            }
        }
        .formStyle(.grouped)
        .frame(width: 500, height: 400)
    }
}
