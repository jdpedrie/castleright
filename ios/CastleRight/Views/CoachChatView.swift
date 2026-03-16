import SwiftUI

struct CoachChatView: View {
    @State private var viewModel = CoachChatViewModel()
    @Environment(APIClient.self) private var api

    var body: some View {
        VStack(spacing: 0) {
            messagesArea
            inputBar
        }
        .navigationTitle("Coach")
        .navigationBarTitleDisplayMode(.inline)
    }

    // MARK: - Messages

    private var messagesArea: some View {
        ScrollViewReader { proxy in
            ScrollView {
                LazyVStack(spacing: 12) {
                    ForEach(viewModel.messages, id: \.id) { message in
                        MessageBubble(role: message.role, content: message.content)
                            .id(message.id)
                    }

                    if viewModel.isSending {
                        typingIndicator
                            .id("typing")
                    }
                }
                .padding()
            }
            .onChange(of: viewModel.messages.count) {
                scrollToBottom(proxy: proxy)
            }
            .onChange(of: viewModel.isSending) {
                scrollToBottom(proxy: proxy)
            }
        }
    }

    private func scrollToBottom(proxy: ScrollViewProxy) {
        withAnimation(.easeOut(duration: 0.25)) {
            if viewModel.isSending {
                proxy.scrollTo("typing", anchor: .bottom)
            } else if let lastID = viewModel.messages.last?.id {
                proxy.scrollTo(lastID, anchor: .bottom)
            }
        }
    }

    // MARK: - Typing Indicator

    private var typingIndicator: some View {
        HStack {
            HStack(spacing: 4) {
                ForEach(0..<3, id: \.self) { index in
                    Circle()
                        .fill(Color.secondary)
                        .frame(width: 8, height: 8)
                        .phaseAnimator([false, true]) { content, phase in
                            content.offset(y: phase ? -4 : 0)
                        } animation: { _ in
                            .easeInOut(duration: 0.5)
                                .delay(Double(index) * 0.15)
                                .repeatForever(autoreverses: true)
                        }
                }
            }
            .padding(.horizontal, 16)
            .padding(.vertical, 12)
            .background(Color(.systemGray5))
            .clipShape(RoundedRectangle(cornerRadius: 16))

            Spacer()
        }
    }

    // MARK: - Input Bar

    private var inputBar: some View {
        HStack(spacing: 12) {
            TextField("Ask your coach...", text: $viewModel.inputText, axis: .vertical)
                .lineLimit(1...4)
                .textFieldStyle(.plain)
                .padding(10)
                .background(Color(.systemGray6))
                .clipShape(RoundedRectangle(cornerRadius: 20))

            Button {
                Task {
                    await viewModel.sendMessage(api: api)
                }
            } label: {
                Image(systemName: "arrow.up.circle.fill")
                    .font(.title2)
                    .foregroundStyle(sendButtonDisabled ? .gray : .accent)
            }
            .disabled(sendButtonDisabled)
        }
        .padding(.horizontal)
        .padding(.vertical, 8)
        .background(.bar)
    }

    private var sendButtonDisabled: Bool {
        viewModel.inputText.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
            || viewModel.isSending
    }
}

// MARK: - Message Bubble

private struct MessageBubble: View {
    let role: String
    let content: String

    private var isPlayer: Bool { role == "player" }

    var body: some View {
        HStack {
            if isPlayer { Spacer(minLength: 60) }

            Text(content)
                .padding(.horizontal, 14)
                .padding(.vertical, 10)
                .background(isPlayer ? Color.accentColor : Color(.systemGray5))
                .foregroundStyle(isPlayer ? .white : .primary)
                .clipShape(RoundedRectangle(cornerRadius: 16))

            if !isPlayer { Spacer(minLength: 60) }
        }
    }
}

#Preview {
    NavigationStack {
        CoachChatView()
            .environment(APIClient())
    }
}
