import Foundation

@Observable
class AnalysisViewModel {
    var gameID: String
    var analysis: GameAnalysis?
    var moves: [MoveRecord] = []
    var playerColor: String = "white"
    var isLoading = true
    var isPolling = false
    var error: String?

    init(gameID: String) {
        self.gameID = gameID
    }

    func loadAnalysis(api: APIClient) async {
        isLoading = true
        error = nil

        // Load game data (for move FENs) in parallel with analysis.
        async let gameTask: Void = loadGame(api: api)
        async let analysisTask: Void = loadAnalysisData(api: api)
        _ = await (gameTask, analysisTask)
    }

    private func loadGame(api: APIClient) async {
        do {
            let game = try await api.getGame(id: gameID)
            moves = game.moves ?? []
            playerColor = game.playerColor
        } catch {
            // Non-fatal — boards just won't show.
        }
    }

    private func loadAnalysisData(api: APIClient) async {
        do {
            analysis = try await api.getAnalysis(gameID: gameID)
            isLoading = false
        } catch let apiError as APIError {
            if case .httpError(404) = apiError {
                isPolling = true
                isLoading = false
                await pollForAnalysis(api: api)
            } else {
                error = apiError.localizedDescription
                isLoading = false
            }
        } catch {
            self.error = error.localizedDescription
            isLoading = false
        }
    }

    private func pollForAnalysis(api: APIClient) async {
        let maxDuration: TimeInterval = 120
        let pollInterval: UInt64 = 3_000_000_000 // 3 seconds
        let startDate = Date()

        while isPolling && Date().timeIntervalSince(startDate) < maxDuration {
            try? await Task.sleep(nanoseconds: pollInterval)

            guard !Task.isCancelled else { break }

            do {
                let result = try await api.getAnalysis(gameID: gameID)
                analysis = result
                isPolling = false
                return
            } catch let apiError as APIError {
                if case .httpError(404) = apiError {
                    continue
                } else {
                    error = apiError.localizedDescription
                    isPolling = false
                    return
                }
            } catch {
                self.error = error.localizedDescription
                isPolling = false
                return
            }
        }

        if isPolling {
            isPolling = false
            error = "Analysis timed out. Please try again later."
        }
    }

    /// Find the move record for a given move number and side.
    func findMove(moveNum: Int, side: String) -> MoveRecord? {
        moves.first { $0.moveNum == moveNum && $0.side == side }
    }

    /// Find the FEN before a given move (the previous move's FEN, or starting position).
    func fenBefore(moveNum: Int, side: String) -> String {
        let startFEN = "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1"
        guard let idx = moves.firstIndex(where: { $0.moveNum == moveNum && $0.side == side }) else {
            return startFEN
        }
        return idx > 0 ? moves[idx - 1].fen : startFEN
    }
}
