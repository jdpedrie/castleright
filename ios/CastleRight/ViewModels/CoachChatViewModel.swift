import Foundation

@Observable
class CoachChatViewModel {
    var messages: [(id: UUID, role: String, content: String)] = []
    var inputText: String = ""
    var isSending = false

    init() {
        messages.append((
            id: UUID(),
            role: "coach",
            content: "Hi! I'm your chess coach. Ask me anything about chess — openings, tactics, strategy, or your recent games."
        ))
    }

    func sendMessage(api: APIClient) async {
        let text = inputText.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !text.isEmpty else { return }

        inputText = ""
        isSending = true

        messages.append((id: UUID(), role: "player", content: text))

        do {
            let response = try await api.sendCoachChat(message: text)
            messages.append((id: UUID(), role: "coach", content: response.reply))
        } catch {
            messages.append((
                id: UUID(),
                role: "coach",
                content: "Sorry, I couldn't process that. Please try again."
            ))
        }

        isSending = false
    }
}
