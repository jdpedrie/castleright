import Foundation

@Observable
class WebSocketManager {
    var isConnected = false
    var lastMessage: WSMessage?
    var onMessage: ((WSMessage) -> Void)?

    private var webSocketTask: URLSessionWebSocketTask?
    private var gameID: String?
    private var baseURL: String?
    private var reconnectDelay: TimeInterval = 1
    private var shouldReconnect = false
    private let maxReconnectDelay: TimeInterval = 30

    func connect(gameID: String, baseURL: String) {
        disconnect()

        self.gameID = gameID
        self.baseURL = baseURL
        self.shouldReconnect = true
        self.reconnectDelay = 1

        establishConnection()
    }

    func disconnect() {
        shouldReconnect = false
        webSocketTask?.cancel(with: .goingAway, reason: nil)
        webSocketTask = nil
        isConnected = false
    }

    private func establishConnection() {
        guard let gameID, let baseURL else { return }

        let wsURL = baseURL
            .replacingOccurrences(of: "http://", with: "ws://")
            .replacingOccurrences(of: "https://", with: "wss://")

        guard let url = URL(string: "\(wsURL)/api/games/\(gameID)/stream") else { return }

        let task = URLSession.shared.webSocketTask(with: url)
        self.webSocketTask = task
        task.resume()

        isConnected = true
        reconnectDelay = 1

        receiveMessage()
    }

    private func receiveMessage() {
        webSocketTask?.receive { [weak self] result in
            guard let self, self.shouldReconnect else { return }

            switch result {
            case .success(let message):
                self.handleMessage(message)
                self.receiveMessage()

            case .failure:
                self.handleDisconnect()
            }
        }
    }

    private func handleMessage(_ message: URLSessionWebSocketTask.Message) {
        let data: Data
        switch message {
        case .string(let text):
            guard let textData = text.data(using: .utf8) else { return }
            data = textData
        case .data(let rawData):
            data = rawData
        @unknown default:
            return
        }

        do {
            let wsMessage = try WSMessage.parse(from: data)
            Task { @MainActor in
                self.lastMessage = wsMessage
                self.onMessage?(wsMessage)
            }
        } catch {
            // Silently drop unparseable messages
        }
    }

    private func handleDisconnect() {
        Task { @MainActor in
            self.isConnected = false
        }

        guard shouldReconnect else { return }

        let delay = reconnectDelay
        reconnectDelay = min(reconnectDelay * 2, maxReconnectDelay)

        Task {
            try? await Task.sleep(for: .seconds(delay))
            guard self.shouldReconnect else { return }
            self.establishConnection()
        }
    }
}
