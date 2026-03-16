import Foundation

@Observable
class FocusSelectionViewModel {
    var menuResponse: CoachingMenuResponse
    var selectedOptionIndex: Int?
    var customFocusText: String = ""
    var isCreatingGame = false
    var error: String?
    var createdGameID: String?

    private static let defaultOptions: [MenuOption] = [
        MenuOption(label: "Piece Safety", description: "Learn to keep your pieces protected and avoid unnecessary losses."),
        MenuOption(label: "Tactics & Combinations", description: "Practice spotting forks, pins, skewers, and other tactical patterns."),
        MenuOption(label: "Opening Development", description: "Focus on piece development, center control, and king safety in the opening."),
        MenuOption(label: "Endgame Technique", description: "Improve your ability to convert advantages and handle endgame positions."),
    ]

    var options: [MenuOption] {
        if let opts = menuResponse.menuOptions, !opts.isEmpty {
            return opts
        }
        return Self.defaultOptions
    }

    var selectedFocusArea: String? {
        if let index = selectedOptionIndex, index < options.count {
            return options[index].label
        }
        let trimmed = customFocusText.trimmingCharacters(in: .whitespacesAndNewlines)
        return trimmed.isEmpty ? nil : trimmed
    }

    var canStart: Bool {
        selectedFocusArea != nil
    }

    init(menuResponse: CoachingMenuResponse) {
        self.menuResponse = menuResponse
    }

    func selectOption(_ index: Int) {
        selectedOptionIndex = index
        customFocusText = ""
    }

    func createGame(api: APIClient) async {
        guard let focusArea = selectedFocusArea else { return }

        isCreatingGame = true
        error = nil

        do {
            let response = try await api.createGame(
                playerColor: menuResponse.playerColor,
                sessionID: menuResponse.sessionId,
                focusArea: focusArea
            )

            let gameID = response.gameId
            let deadline = Date().addingTimeInterval(60)

            while Date() < deadline {
                let game = try await api.getGame(id: gameID)
                if game.status != "pending" {
                    createdGameID = gameID
                    isCreatingGame = false
                    return
                }
                try await Task.sleep(for: .milliseconds(500))
            }

            error = "Game setup timed out. Please try again."
            isCreatingGame = false
        } catch {
            self.error = error.localizedDescription
            isCreatingGame = false
        }
    }
}
