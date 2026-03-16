import Foundation

@Observable
class ProfileViewModel {
    var profile: PlayerProfile?
    var displayName: String = ""
    var instructions: String = ""
    var isLoading = false
    var saveIndicator: String?

    private var displayNameSaveTask: Task<Void, Never>?
    private var instructionsSaveTask: Task<Void, Never>?

    func loadProfile(api: APIClient) async {
        isLoading = true
        do {
            let result = try await api.getProfile()
            profile = result
            displayName = result.displayName ?? ""
            instructions = result.instructions ?? ""
        } catch {
            // Profile load failed silently; fields remain empty.
        }
        isLoading = false
    }

    func saveDisplayName(api: APIClient) async {
        displayNameSaveTask?.cancel()
        let name = displayName
        displayNameSaveTask = Task {
            try? await Task.sleep(nanoseconds: 800_000_000)
            guard !Task.isCancelled else { return }
            do {
                try await api.updateDisplayName(name)
                await showSaveIndicator()
            } catch {
                // Save failed silently.
            }
        }
    }

    func saveInstructions(api: APIClient) async {
        instructionsSaveTask?.cancel()
        let text = instructions
        instructionsSaveTask = Task {
            try? await Task.sleep(nanoseconds: 800_000_000)
            guard !Task.isCancelled else { return }
            do {
                try await api.updateInstructions(text)
                await showSaveIndicator()
            } catch {
                // Save failed silently.
            }
        }
    }

    @MainActor
    private func showSaveIndicator() async {
        saveIndicator = "Saved"
        try? await Task.sleep(nanoseconds: 1_500_000_000)
        if saveIndicator == "Saved" {
            saveIndicator = nil
        }
    }
}
