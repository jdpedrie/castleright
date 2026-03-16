import Foundation

// MARK: - Requests

struct CoachingMenuRequest: Codable {
    let playerId: String
    let playerColor: String

    enum CodingKeys: String, CodingKey {
        case playerId = "player_id"
        case playerColor = "player_color"
    }
}

struct CreateGameRequest: Codable {
    let playerId: String
    let playerColor: String
    let sessionId: String
    let focusArea: String

    enum CodingKeys: String, CodingKey {
        case playerId = "player_id"
        case playerColor = "player_color"
        case sessionId = "session_id"
        case focusArea = "focus_area"
    }
}

struct MoveRequest: Codable {
    let moveUci: String

    enum CodingKeys: String, CodingKey {
        case moveUci = "move_uci"
    }
}

struct GameChatRequest: Codable {
    let message: String
}

struct CoachChatRequest: Codable {
    let playerId: String
    let message: String

    enum CodingKeys: String, CodingKey {
        case playerId = "player_id"
        case message
    }
}

struct UpdateDisplayNameRequest: Codable {
    let playerId: String
    let displayName: String

    enum CodingKeys: String, CodingKey {
        case playerId = "player_id"
        case displayName = "display_name"
    }
}

struct UpdateInstructionsRequest: Codable {
    let playerId: String
    let instructions: String

    enum CodingKeys: String, CodingKey {
        case playerId = "player_id"
        case instructions
    }
}

// MARK: - Responses

struct CoachingMenuResponse: Codable {
    let sessionId: String
    let menuText: String
    let menuOptions: [MenuOption]?
    let playerColor: String

    enum CodingKeys: String, CodingKey {
        case sessionId = "session_id"
        case menuText = "menu_text"
        case menuOptions = "menu_options"
        case playerColor = "player_color"
    }
}

struct MenuOption: Codable, Identifiable {
    let label: String
    let description: String

    var id: String { label }
}

struct CreateGameResponse: Codable {
    let gameId: String
    let playerColor: String

    enum CodingKeys: String, CodingKey {
        case gameId = "game_id"
        case playerColor = "player_color"
    }
}

struct MoveResponse: Codable {
    let playerMoveSan: String
    let opponentMoveUci: String
    let opponentMoveSan: String
    let publicCommentary: String
    let privateCommentary: String
    let eval: Double
    let fen: String
    let gameOver: Bool
    let result: String?

    enum CodingKeys: String, CodingKey {
        case playerMoveSan = "player_move_san"
        case opponentMoveUci = "opponent_move_uci"
        case opponentMoveSan = "opponent_move_san"
        case publicCommentary = "public_commentary"
        case privateCommentary = "private_commentary"
        case eval
        case fen
        case gameOver = "game_over"
        case result
    }
}

struct ChatResponse: Codable {
    let reply: String
}

struct ResignResponse: Codable {
    let result: String
}

struct StatusResponse: Codable {
    let status: String
}

// MARK: - Core Models

struct Game: Codable, Identifiable {
    let id: String
    let playerId: String
    let playerColor: String
    let status: String
    let result: String?
    let title: String?
    let focusArea: String?
    let moves: [MoveRecord]?
    let chatMessages: [ChatMessage]?
    let analysisAvailable: Bool?
    let createdAt: String

    enum CodingKeys: String, CodingKey {
        case id
        case playerId = "player_id"
        case playerColor = "player_color"
        case status
        case result
        case title
        case focusArea = "focus_area"
        case moves
        case chatMessages = "chat_messages"
        case analysisAvailable = "analysis_available"
        case createdAt = "created_at"
    }
}

struct MoveRecord: Codable, Identifiable {
    let seq: Int
    let moveNum: Int
    let side: String
    let uci: String
    let san: String
    let fen: String
    let eval: Double
    let publicCommentary: String?

    var id: Int { seq }

    enum CodingKeys: String, CodingKey {
        case seq
        case moveNum = "move_num"
        case side
        case uci
        case san
        case fen
        case eval
        case publicCommentary = "public_commentary"
    }
}

struct ChatMessage: Codable, Identifiable {
    let seq: Int
    let role: String
    let content: String

    var id: Int { seq }
}

struct PlayerProfile: Codable {
    let id: String
    let displayName: String?
    let estimatedRating: Int
    let gamesPlayed: Int
    let stats: PlayerStats
    let instructions: String?

    enum CodingKeys: String, CodingKey {
        case id
        case displayName = "display_name"
        case estimatedRating = "estimated_rating"
        case gamesPlayed = "games_played"
        case stats
        case instructions
    }
}

struct PlayerStats: Codable {
    let winRate: Double
    let drawRate: Double
    let avgAccuracy: Double
    let avgCentipawnLoss: Double
    let blunderRate: Double
    let missedTacticsRate: Double
    let openingAccuracy: Double
    let middlegameAccuracy: Double
    let endgameAccuracy: Double

    enum CodingKeys: String, CodingKey {
        case winRate = "win_rate"
        case drawRate = "draw_rate"
        case avgAccuracy = "avg_accuracy"
        case avgCentipawnLoss = "avg_centipawn_loss"
        case blunderRate = "blunder_rate"
        case missedTacticsRate = "missed_tactics_rate"
        case openingAccuracy = "opening_accuracy"
        case middlegameAccuracy = "middlegame_accuracy"
        case endgameAccuracy = "endgame_accuracy"
    }
}

struct GameAnalysis: Codable, Identifiable {
    let id: String
    let gameId: String
    let accuracy: Double
    let centipawnLoss: Double
    let estimatedRating: Int
    let summary: String
    let keyMoments: [KeyMoment]

    enum CodingKeys: String, CodingKey {
        case id
        case gameId = "game_id"
        case accuracy
        case centipawnLoss = "centipawn_loss"
        case estimatedRating = "estimated_rating"
        case summary
        case keyMoments = "key_moments"
    }
}

struct KeyMoment: Codable, Identifiable {
    let moveNum: Int
    let side: String
    let fen: String
    let played: String
    let best: String
    let evalBefore: Double
    let evalAfter: Double
    let category: String
    let explanation: String?

    var id: Int { moveNum }

    enum CodingKeys: String, CodingKey {
        case moveNum = "move_num"
        case side
        case fen
        case played
        case best
        case evalBefore = "eval_before"
        case evalAfter = "eval_after"
        case category
        case explanation
    }
}

// MARK: - WebSocket Messages

struct WSStateData: Codable {
    let gameId: String
    let playerId: String
    let playerColor: String
    let sessionId: String
    let focusArea: String
    let moves: [String]
    let status: String
    let thinkingStep: String?

    enum CodingKeys: String, CodingKey {
        case gameId = "game_id"
        case playerId = "player_id"
        case playerColor = "player_color"
        case sessionId = "session_id"
        case focusArea = "focus_area"
        case moves
        case status
        case thinkingStep = "thinking_step"
    }
}

enum WSMessage {
    case state(WSStateData)
    case thinkingStep(String)
    case move(MoveResponse)
    case chat(ChatResponse)
    case gameOver(String)
}

private struct WSEnvelope: Codable {
    let type: String
}

struct WSThinkingStepData: Codable {
    let step: String
}

struct WSGameOverData: Codable {
    let result: String
}

extension WSMessage {
    static func parse(from data: Data) throws -> WSMessage {
        let decoder = JSONDecoder()
        let envelope = try decoder.decode(WSEnvelope.self, from: data)

        switch envelope.type {
        case "state":
            let stateData = try decoder.decode(WSStateData.self, from: data.extractDataField())
            return .state(stateData)
        case "thinking_step":
            let stepData = try decoder.decode(WSThinkingStepData.self, from: data.extractDataField())
            return .thinkingStep(stepData.step)
        case "move":
            let moveData = try decoder.decode(MoveResponse.self, from: data.extractDataField())
            return .move(moveData)
        case "chat":
            let chatData = try decoder.decode(ChatResponse.self, from: data.extractDataField())
            return .chat(chatData)
        case "game_over":
            let gameOverData = try decoder.decode(WSGameOverData.self, from: data.extractDataField())
            return .gameOver(gameOverData.result)
        default:
            throw WSParseError.unknownType(envelope.type)
        }
    }
}

enum WSParseError: LocalizedError {
    case unknownType(String)
    case missingField(String)

    var errorDescription: String? {
        switch self {
        case .unknownType(let type): "Unknown WebSocket message type: \(type)"
        case .missingField(let field): "Missing required field: \(field)"
        }
    }
}

private extension Data {
    func extractDataField() -> Data {
        guard let json = try? JSONSerialization.jsonObject(with: self) as? [String: Any],
              let dataObj = json["data"],
              let dataBytes = try? JSONSerialization.data(withJSONObject: dataObj) else {
            return self
        }
        return dataBytes
    }
}
