import Foundation

@Observable
class GameViewModel {
    // MARK: - Properties

    var gameID: String
    var playerColor: String
    var currentFEN: String = "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1"
    var historyFEN: String? = nil
    var displayedFEN: String { historyFEN ?? currentFEN }
    var isViewingHistory: Bool { historyFEN != nil }
    var moves: [(moveNum: Int, whiteSAN: String?, whiteFEN: String?, blackSAN: String?, blackFEN: String?)] = []
    var coachComments: [(moveInfo: String, commentary: String, fen: String)] = []
    var chatMessages: [ChatMessage] = []
    var chatFENs: [Int: String] = [:]
    var currentEval: Double = 0.0
    var lastMoveFrom: String?
    var lastMoveTo: String?
    var isPlayerTurn: Bool
    var isThinking: Bool = false
    var thinkingStep: String = ""
    var isGameOver: Bool = false
    var gameResult: String?
    var focusArea: String?
    var error: String?
    var moveCount: Int = 0

    let wsManager = WebSocketManager()

    // Snapshot for optimistic revert
    private var preOptimisticMoves: [(moveNum: Int, whiteSAN: String?, whiteFEN: String?, blackSAN: String?, blackFEN: String?)] = []
    private var preOptimisticMoveCount: Int = 0

    // MARK: - Init

    init(gameID: String, playerColor: String) {
        self.gameID = gameID
        self.playerColor = playerColor
        self.isPlayerTurn = (playerColor == "white")
    }

    // MARK: - Load Game

    func loadGame(api: APIClient) async {
        do {
            let game = try await api.getGame(id: gameID)

            focusArea = game.focusArea

            if let gameMoves = game.moves, !gameMoves.isEmpty {
                // Set FEN to last move's position
                currentFEN = gameMoves.last!.fen
                moveCount = gameMoves.count

                // Build paired move list
                moves = []
                for record in gameMoves {
                    addMoveToPairedList(moveNum: record.moveNum, side: record.side, san: record.san, fen: record.fen)
                }

                // Build coach comments
                coachComments = gameMoves.compactMap { record in
                    guard let commentary = record.publicCommentary, !commentary.isEmpty else { return nil }
                    return (moveInfo: "After \(record.moveNum). \(record.san)", commentary: commentary, fen: record.fen)
                }

                // Set last move highlights
                if let lastMove = gameMoves.last {
                    let (from, to) = parseUCI(lastMove.uci)
                    lastMoveFrom = from
                    lastMoveTo = to
                }

                // Determine whose turn it is
                let lastSide = gameMoves.last!.side
                if playerColor == "white" {
                    isPlayerTurn = (lastSide == "black")
                } else {
                    isPlayerTurn = (lastSide == "white")
                }

                currentEval = gameMoves.last!.eval
            }

            // Load chat messages and associate each with the current FEN at that point
            if let messages = game.chatMessages {
                chatMessages = messages
                // Map each chat message to the FEN at the time it was sent
                // Use the last move's FEN that preceded each message, or starting position
                let moveFENs = gameMoves?.map { $0.fen } ?? []
                let lastFEN = moveFENs.last ?? "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1"
                for message in messages {
                    chatFENs[message.seq] = lastFEN
                }
            }

            // Check game status
            if game.status == "finished" {
                isGameOver = true
                gameResult = game.result
            }

            // Connect WebSocket for live updates
            connectWebSocket(baseURL: api.baseURL)
        } catch {
            self.error = error.localizedDescription
        }
    }

    // MARK: - WebSocket

    func connectWebSocket(baseURL: String) {
        wsManager.onMessage = { [weak self] message in
            guard let self else { return }
            switch message {
            case .thinkingStep(let step):
                self.thinkingStep = step
            case .move(let response):
                self.applyMoveResponse(response)
            case .chat(let response):
                let seq = (self.chatMessages.last?.seq ?? 0) + 1
                self.chatMessages.append(ChatMessage(seq: seq, role: "coach", content: response.reply))
                self.chatFENs[seq] = self.currentFEN
            case .gameOver(let result):
                self.isGameOver = true
                self.gameResult = result
                self.isThinking = false
            case .state(let data):
                self.focusArea = data.focusArea
                if let step = data.thinkingStep, !step.isEmpty {
                    self.isThinking = true
                    self.thinkingStep = step
                }
            }
        }
        wsManager.connect(gameID: gameID, baseURL: baseURL)
    }

    // MARK: - Submit Move

    func submitMove(uci: String, api: APIClient) async {
        // Auto-resume when making a move
        historyFEN = nil

        // Save snapshot for revert
        preOptimisticMoves = moves
        preOptimisticMoveCount = moveCount

        // Optimistically add player's move
        let currentMoveNum = (moveCount / 2) + 1
        let side = playerColor
        addMoveToPairedList(moveNum: currentMoveNum, side: side, san: uci, fen: currentFEN)
        moveCount += 1

        // Update UI state
        let (from, to) = parseUCI(uci)
        lastMoveFrom = from
        lastMoveTo = to
        isPlayerTurn = false
        isThinking = true
        error = nil

        do {
            let response = try await api.submitMove(gameID: gameID, moveUCI: uci)

            // Replace the optimistic player move SAN with the server's actual SAN
            updateLastPlayerMoveSAN(response.playerMoveSan)

            applyMoveResponse(response)
        } catch {
            // Revert optimistic update
            moves = preOptimisticMoves
            moveCount = preOptimisticMoveCount
            isPlayerTurn = true
            isThinking = false
            self.error = error.localizedDescription
        }
    }

    // MARK: - Apply Move Response

    func applyMoveResponse(_ response: MoveResponse) {
        currentFEN = response.fen
        currentEval = response.eval

        // Add opponent's move to the paired list
        let opponentSide = playerColor == "white" ? "black" : "white"
        let opponentMoveNum = (moveCount / 2) + 1
        addMoveToPairedList(moveNum: opponentMoveNum, side: opponentSide, san: response.opponentMoveSan, fen: response.fen)
        moveCount += 1

        // Update highlights to opponent's move
        let (from, to) = parseUCI(response.opponentMoveUci)
        lastMoveFrom = from
        lastMoveTo = to

        // Add commentary
        if !response.publicCommentary.isEmpty {
            let moveInfo = "After \(opponentMoveNum)... \(response.opponentMoveSan)"
            coachComments.append((moveInfo: moveInfo, commentary: response.publicCommentary, fen: response.fen))
        }

        isThinking = false
        thinkingStep = ""

        if response.gameOver {
            isGameOver = true
            gameResult = response.result
        } else {
            isPlayerTurn = true
        }
    }

    // MARK: - Chat

    func sendChat(message: String, api: APIClient) async {
        let playerSeq = (chatMessages.last?.seq ?? 0) + 1
        chatMessages.append(ChatMessage(seq: playerSeq, role: "player", content: message))
        chatFENs[playerSeq] = currentFEN

        do {
            let response = try await api.sendGameChat(gameID: gameID, message: message)
            let coachSeq = (chatMessages.last?.seq ?? 0) + 1
            chatMessages.append(ChatMessage(seq: coachSeq, role: "coach", content: response.reply))
            chatFENs[coachSeq] = currentFEN
        } catch {
            self.error = error.localizedDescription
        }
    }

    // MARK: - Resign

    func resign(api: APIClient) async {
        do {
            let response = try await api.resignGame(id: gameID)
            isGameOver = true
            gameResult = response.result
            isThinking = false
        } catch {
            self.error = error.localizedDescription
        }
    }

    // MARK: - History

    func viewHistory(fen: String) {
        historyFEN = fen
    }

    func resumeGame() {
        historyFEN = nil
    }

    // MARK: - Disconnect

    func disconnect() {
        wsManager.disconnect()
    }

    // MARK: - Helpers

    private func parseUCI(_ uci: String) -> (from: String, to: String) {
        guard uci.count >= 4 else { return (uci, uci) }
        let from = String(uci.prefix(2))
        let to = String(uci.dropFirst(2).prefix(2))
        return (from, to)
    }

    private func addMoveToPairedList(moveNum: Int, side: String, san: String, fen: String) {
        if side == "white" {
            moves.append((moveNum: moveNum, whiteSAN: san, whiteFEN: fen, blackSAN: nil, blackFEN: nil))
        } else {
            // Try to pair with existing white move
            if let lastIdx = moves.indices.last, moves[lastIdx].moveNum == moveNum, moves[lastIdx].blackSAN == nil {
                moves[lastIdx].blackSAN = san
                moves[lastIdx].blackFEN = fen
            } else {
                moves.append((moveNum: moveNum, whiteSAN: nil, whiteFEN: nil, blackSAN: san, blackFEN: fen))
            }
        }
    }

    private func updateLastPlayerMoveSAN(_ san: String) {
        guard !moves.isEmpty else { return }
        let lastIdx = moves.count - 1
        if playerColor == "white" {
            if moves[lastIdx].whiteSAN != nil {
                moves[lastIdx].whiteSAN = san
            }
        } else {
            if moves[lastIdx].blackSAN != nil {
                moves[lastIdx].blackSAN = san
            }
        }
    }
}
