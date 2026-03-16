import Foundation

enum APIError: LocalizedError {
    case badResponse
    case httpError(Int)
    case decodingError
    case networkError(Error)

    var errorDescription: String? {
        switch self {
        case .badResponse: "Invalid response from server"
        case .httpError(let code): "HTTP error \(code)"
        case .decodingError: "Failed to decode response"
        case .networkError(let error): "Network error: \(error.localizedDescription)"
        }
    }
}

@Observable
class APIClient {
    var baseURL: String = "http://localhost:8080"

    private let playerID = "default"
    private let encoder: JSONEncoder = {
        let e = JSONEncoder()
        return e
    }()
    private let decoder: JSONDecoder = {
        let d = JSONDecoder()
        return d
    }()

    // MARK: - HTTP Helpers

    private func request<T: Decodable>(
        _ method: String,
        path: String,
        body: (any Encodable)? = nil
    ) async throws -> T {
        guard let url = URL(string: "\(baseURL)\(path)") else {
            throw APIError.badResponse
        }

        var urlRequest = URLRequest(url: url)
        urlRequest.httpMethod = method
        urlRequest.setValue("application/json", forHTTPHeaderField: "Content-Type")

        if let body {
            do {
                urlRequest.httpBody = try encoder.encode(body)
            } catch {
                throw APIError.networkError(error)
            }
        }

        let data: Data
        let response: URLResponse
        do {
            (data, response) = try await URLSession.shared.data(for: urlRequest)
        } catch {
            throw APIError.networkError(error)
        }

        guard let httpResponse = response as? HTTPURLResponse else {
            throw APIError.badResponse
        }

        guard (200...299).contains(httpResponse.statusCode) else {
            throw APIError.httpError(httpResponse.statusCode)
        }

        do {
            return try decoder.decode(T.self, from: data)
        } catch {
            throw APIError.decodingError
        }
    }

    private func get<T: Decodable>(path: String) async throws -> T {
        try await request("GET", path: path)
    }

    private func post<T: Decodable>(path: String, body: any Encodable) async throws -> T {
        try await request("POST", path: path, body: body)
    }

    private func put<T: Decodable>(path: String, body: any Encodable) async throws -> T {
        try await request("PUT", path: path, body: body)
    }

    // MARK: - Coaching

    func getCoachingMenu(playerColor: String) async throws -> CoachingMenuResponse {
        try await post(
            path: "/api/coaching/menu",
            body: CoachingMenuRequest(playerId: playerID, playerColor: playerColor)
        )
    }

    // MARK: - Games

    func createGame(playerColor: String, sessionID: String, focusArea: String) async throws -> CreateGameResponse {
        try await post(
            path: "/api/games",
            body: CreateGameRequest(
                playerId: playerID,
                playerColor: playerColor,
                sessionId: sessionID,
                focusArea: focusArea
            )
        )
    }

    func listGames() async throws -> [Game] {
        try await get(path: "/api/games?player_id=\(playerID)")
    }

    func getGame(id: String) async throws -> Game {
        try await get(path: "/api/games/\(id)")
    }

    func submitMove(gameID: String, moveUCI: String) async throws -> MoveResponse {
        try await post(
            path: "/api/games/\(gameID)/moves",
            body: MoveRequest(moveUci: moveUCI)
        )
    }

    func sendGameChat(gameID: String, message: String) async throws -> ChatResponse {
        try await post(
            path: "/api/games/\(gameID)/chat",
            body: GameChatRequest(message: message)
        )
    }

    func resignGame(id: String) async throws -> ResignResponse {
        try await post(
            path: "/api/games/\(id)/resign",
            body: EmptyBody()
        )
    }

    // MARK: - Analysis

    func getAnalysis(gameID: String) async throws -> GameAnalysis {
        try await get(path: "/api/games/\(gameID)/analysis")
    }

    // MARK: - Profile

    func getProfile() async throws -> PlayerProfile {
        try await get(path: "/api/profile?player_id=\(playerID)")
    }

    func updateDisplayName(_ name: String) async throws {
        let _: StatusResponse = try await put(
            path: "/api/profile/display-name",
            body: UpdateDisplayNameRequest(playerId: playerID, displayName: name)
        )
    }

    func updateInstructions(_ instructions: String) async throws {
        let _: StatusResponse = try await put(
            path: "/api/profile/instructions",
            body: UpdateInstructionsRequest(playerId: playerID, instructions: instructions)
        )
    }

    // MARK: - Coach

    func sendCoachChat(message: String) async throws -> ChatResponse {
        try await post(
            path: "/api/coach/chat",
            body: CoachChatRequest(playerId: playerID, message: message)
        )
    }
}

private struct EmptyBody: Encodable {}
