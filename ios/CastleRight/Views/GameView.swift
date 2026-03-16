import SwiftUI

struct GameView: View {
    @Environment(APIClient.self) private var api
    @Environment(\.dismiss) private var dismiss

    @State private var viewModel: GameViewModel
    @State private var selectedTab: GameTab = .moves
    @State private var chatInput: String = ""
    @State private var showResignConfirm: Bool = false
    @State private var showLeaveConfirm: Bool = false
    @State private var unreadCoach: Int = 0
    @State private var unreadChat: Int = 0

    enum GameTab: String, CaseIterable {
        case moves = "Moves"
        case coach = "Coach"
        case chat = "Chat"
    }

    init(gameID: String, playerColor: String = "white") {
        _viewModel = State(initialValue: GameViewModel(gameID: gameID, playerColor: playerColor))
    }

    var body: some View {
        VStack(spacing: 0) {
            opponentBar
            boardSection
            playerBar
            thinkingIndicator
            historyBanner
            gamePanel
        }
        .overlay {
            if viewModel.isGameOver {
                gameOverOverlay
            }
        }
        .navigationBarTitleDisplayMode(.inline)
        .navigationBarBackButtonHidden()
        .toolbar(.hidden, for: .tabBar)
        .toolbar {
            ToolbarItem(placement: .navigationBarLeading) {
                Button {
                    showLeaveConfirm = true
                } label: {
                    HStack(spacing: 4) {
                        Image(systemName: "chevron.left")
                        Text("Back")
                    }
                }
                .confirmationDialog("Leave game?", isPresented: $showLeaveConfirm, titleVisibility: .visible) {
                    Button("Leave Game") { dismiss() }
                    Button("Cancel", role: .cancel) {}
                } message: {
                    Text("You can resume this game later.")
                }
            }

            ToolbarItem(placement: .principal) {
                Text(viewModel.focusArea ?? "Game")
                    .font(.headline)
            }

            ToolbarItem(placement: .navigationBarTrailing) {
                Button("Resign", role: .destructive) {
                    showResignConfirm = true
                }
                .disabled(viewModel.isGameOver)
                .confirmationDialog("Resign this game?", isPresented: $showResignConfirm, titleVisibility: .visible) {
                    Button("Resign", role: .destructive) {
                        Task { await viewModel.resign(api: api) }
                    }
                    Button("Cancel", role: .cancel) {}
                } message: {
                    Text("The coach will win. This cannot be undone.")
                }
            }
        }
        .onAppear {
            Task { await viewModel.loadGame(api: api) }
        }
        .onDisappear {
            viewModel.disconnect()
        }
        .alert("Error", isPresented: .init(
            get: { viewModel.error != nil },
            set: { if !$0 { viewModel.error = nil } }
        )) {
            Button("OK") { viewModel.error = nil }
        } message: {
            Text(viewModel.error ?? "")
        }
    }

    // MARK: - Opponent Bar

    private var opponentBar: some View {
        HStack(spacing: 8) {
            Image(systemName: "crown.fill")
                .foregroundStyle(.secondary)
            Text("Coach")
                .font(.subheadline.weight(.medium))

            Spacer()

            let opponentColor = viewModel.playerColor == "white" ? "black" : "white"
            CapturedPiecesView(fen: viewModel.currentFEN, capturedBy: opponentColor)
                .font(.system(size: 12))
        }
        .padding(.horizontal)
        .padding(.vertical, 8)
        .background(.ultraThinMaterial)
    }

    // MARK: - Board Section

    private var boardSection: some View {
        HStack(spacing: 0) {
            ChessBoardView(
                fen: viewModel.displayedFEN,
                playerColor: viewModel.playerColor,
                isInteractive: viewModel.isPlayerTurn && !viewModel.isGameOver && !viewModel.isViewingHistory,
                lastMoveFrom: viewModel.lastMoveFrom,
                lastMoveTo: viewModel.lastMoveTo,
                onMove: { uci in
                    Task { await viewModel.submitMove(uci: uci, api: api) }
                }
            )

            EvalBarView(eval: viewModel.currentEval, flipped: viewModel.playerColor == "black")
                .frame(width: 24)
        }
        .padding(.horizontal, 4)
    }

    // MARK: - Player Bar

    private var playerBar: some View {
        HStack(spacing: 8) {
            Image(systemName: "person.fill")
                .foregroundStyle(.secondary)
            Text("You")
                .font(.subheadline.weight(.medium))

            Spacer()

            CapturedPiecesView(fen: viewModel.currentFEN, capturedBy: viewModel.playerColor)
        }
        .padding(.horizontal)
        .padding(.vertical, 8)
        .background(.ultraThinMaterial)
    }

    // MARK: - Thinking Indicator

    @ViewBuilder
    private var thinkingIndicator: some View {
        if viewModel.isThinking {
            ThinkingIndicatorView(step: viewModel.thinkingStep)
                .padding(.horizontal)
                .padding(.vertical, 6)
                .frame(maxWidth: .infinity, alignment: .leading)
                .background(Color(.systemGroupedBackground))
        }
    }

    // MARK: - History Banner

    @ViewBuilder
    private var historyBanner: some View {
        if viewModel.isViewingHistory {
            HStack {
                Text("Viewing history")
                    .font(.subheadline.weight(.medium))
                    .foregroundStyle(.white)

                Spacer()

                Button {
                    viewModel.resumeGame()
                } label: {
                    Text("Resume")
                        .font(.subheadline.weight(.semibold))
                        .foregroundStyle(Color.accentColor)
                        .padding(.horizontal, 12)
                        .padding(.vertical, 4)
                        .background(.white)
                        .clipShape(RoundedRectangle(cornerRadius: 8))
                }
            }
            .padding(.horizontal, 12)
            .padding(.vertical, 6)
            .background(Color.accentColor)
        }
    }

    // MARK: - Game Panel

    private var gamePanel: some View {
        VStack(spacing: 0) {
            // Segmented control
            Picker("Tab", selection: $selectedTab) {
                ForEach(GameTab.allCases, id: \.self) { tab in
                    HStack(spacing: 4) {
                        Text(tab.rawValue)
                        if tab == .coach && unreadCoach > 0 {
                            Text("\(unreadCoach)")
                        }
                        if tab == .chat && unreadChat > 0 {
                            Text("\(unreadChat)")
                        }
                    }
                    .tag(tab)
                }
            }
            .pickerStyle(.segmented)
            .padding(.horizontal)
            .padding(.vertical, 8)

            Divider()

            // Tab content
            Group {
                switch selectedTab {
                case .moves:
                    movesTab
                case .coach:
                    coachTab
                        .onAppear { unreadCoach = 0 }
                case .chat:
                    chatTab
                        .onAppear { unreadChat = 0 }
                }
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity)
        }
        .onChange(of: viewModel.coachComments.count) { _, newCount in
            if selectedTab != .coach && newCount > 0 {
                unreadCoach = newCount
            }
        }
        .onChange(of: viewModel.chatMessages.count) { _, _ in
            if selectedTab != .chat {
                unreadChat += 1
            }
        }
    }

    // MARK: - Moves Tab

    private var movesTab: some View {
        ScrollViewReader { proxy in
            ScrollView {
                LazyVStack(spacing: 2) {
                    ForEach(Array(viewModel.moves.enumerated()), id: \.offset) { index, move in
                        HStack(spacing: 0) {
                            Text("\(move.moveNum).")
                                .font(.system(.caption, design: .monospaced))
                                .foregroundStyle(.secondary)
                                .frame(width: 36, alignment: .trailing)

                            Text(move.whiteSAN ?? "")
                                .font(.system(.body, design: .monospaced))
                                .frame(maxWidth: .infinity, alignment: .leading)
                                .padding(.leading, 8)
                                .padding(.vertical, 4)
                                .background(viewModel.historyFEN != nil && viewModel.historyFEN == move.whiteFEN ? Color.accentColor.opacity(0.2) : Color.clear)
                                .clipShape(RoundedRectangle(cornerRadius: 4))
                                .contentShape(Rectangle())
                                .onTapGesture {
                                    if let fen = move.whiteFEN {
                                        viewModel.viewHistory(fen: fen)
                                    }
                                }

                            Text(move.blackSAN ?? "")
                                .font(.system(.body, design: .monospaced))
                                .frame(maxWidth: .infinity, alignment: .leading)
                                .padding(.leading, 8)
                                .padding(.vertical, 4)
                                .background(viewModel.historyFEN != nil && viewModel.historyFEN == move.blackFEN ? Color.accentColor.opacity(0.2) : Color.clear)
                                .clipShape(RoundedRectangle(cornerRadius: 4))
                                .contentShape(Rectangle())
                                .onTapGesture {
                                    if let fen = move.blackFEN {
                                        viewModel.viewHistory(fen: fen)
                                    }
                                }
                        }
                        .padding(.vertical, 4)
                        .padding(.horizontal, 12)
                        .background(index == viewModel.moves.count - 1 && !viewModel.isViewingHistory ? Color.accentColor.opacity(0.1) : Color.clear)
                        .id(index)
                    }
                }
                .padding(.vertical, 8)
            }
            .onChange(of: viewModel.moves.count) { _, _ in
                if let lastIdx = viewModel.moves.indices.last {
                    withAnimation {
                        proxy.scrollTo(lastIdx, anchor: .bottom)
                    }
                }
            }
        }
    }

    // MARK: - Coach Tab

    private var coachTab: some View {
        ScrollViewReader { proxy in
            ScrollView {
                LazyVStack(alignment: .leading, spacing: 12) {
                    ForEach(Array(viewModel.coachComments.enumerated()), id: \.offset) { index, comment in
                        VStack(alignment: .leading, spacing: 4) {
                            Text(comment.moveInfo)
                                .font(.caption.weight(.semibold))
                                .foregroundStyle(.secondary)

                            Text(comment.commentary)
                                .font(.subheadline)
                        }
                        .padding(12)
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .background(viewModel.historyFEN == comment.fen ? Color.accentColor.opacity(0.15) : Color(.secondarySystemGroupedBackground))
                        .clipShape(RoundedRectangle(cornerRadius: 10))
                        .contentShape(RoundedRectangle(cornerRadius: 10))
                        .onTapGesture {
                            viewModel.viewHistory(fen: comment.fen)
                        }
                        .id(index)
                    }

                    if viewModel.coachComments.isEmpty {
                        ContentUnavailableView(
                            "No Commentary Yet",
                            systemImage: "text.bubble",
                            description: Text("Coach commentary will appear here as you play.")
                        )
                    }
                }
                .padding()
            }
            .onChange(of: viewModel.coachComments.count) { _, _ in
                if let lastIdx = viewModel.coachComments.indices.last {
                    withAnimation {
                        proxy.scrollTo(lastIdx, anchor: .bottom)
                    }
                }
            }
        }
    }

    // MARK: - Chat Tab

    private var chatTab: some View {
        VStack(spacing: 0) {
            ScrollViewReader { proxy in
                ScrollView {
                    LazyVStack(spacing: 8) {
                        ForEach(viewModel.chatMessages) { message in
                            chatBubble(message: message)
                                .id(message.seq)
                        }

                        if viewModel.chatMessages.isEmpty {
                            ContentUnavailableView(
                                "No Messages",
                                systemImage: "bubble.left.and.bubble.right",
                                description: Text("Ask the coach about the position, strategy, or for a hint.")
                            )
                        }
                    }
                    .padding()
                }
                .onChange(of: viewModel.chatMessages.count) { _, _ in
                    if let last = viewModel.chatMessages.last {
                        withAnimation {
                            proxy.scrollTo(last.seq, anchor: .bottom)
                        }
                    }
                }
            }

            Divider()

            chatInputBar
        }
    }

    @ViewBuilder
    private func chatBubble(message: ChatMessage) -> some View {
        let isPlayer = message.role == "player"
        let isHighlighted = viewModel.historyFEN != nil && viewModel.chatFENs[message.seq] == viewModel.historyFEN

        HStack {
            if isPlayer { Spacer(minLength: 48) }

            Text(message.content)
                .font(.subheadline)
                .padding(.horizontal, 12)
                .padding(.vertical, 8)
                .background(isPlayer ? Color.accentColor : Color(.systemGray5))
                .foregroundStyle(isPlayer ? .white : .primary)
                .clipShape(RoundedRectangle(cornerRadius: 16))
                .overlay(
                    RoundedRectangle(cornerRadius: 16)
                        .stroke(Color.accentColor, lineWidth: isHighlighted ? 2 : 0)
                )

            if !isPlayer { Spacer(minLength: 48) }
        }
        .contentShape(Rectangle())
        .onTapGesture {
            if let fen = viewModel.chatFENs[message.seq] {
                viewModel.viewHistory(fen: fen)
            }
        }
    }

    private var chatInputBar: some View {
        HStack(spacing: 8) {
            TextField("Ask the coach...", text: $chatInput, axis: .vertical)
                .textFieldStyle(.plain)
                .lineLimit(1...4)
                .padding(8)
                .background(Color(.systemGray6))
                .clipShape(RoundedRectangle(cornerRadius: 18))

            Button {
                let message = chatInput.trimmingCharacters(in: .whitespacesAndNewlines)
                guard !message.isEmpty else { return }
                chatInput = ""
                Task { await viewModel.sendChat(message: message, api: api) }
            } label: {
                Image(systemName: "arrow.up.circle.fill")
                    .font(.title2)
            }
            .disabled(chatInput.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
        }
        .padding(.horizontal, 12)
        .padding(.vertical, 8)
        .background(.bar)
    }

    // MARK: - Game Over Overlay

    private var gameOverOverlay: some View {
        ZStack {
            Color.black.opacity(0.5)
                .ignoresSafeArea()

            VStack(spacing: 20) {
                Image(systemName: "flag.checkered")
                    .font(.system(size: 48))
                    .foregroundStyle(.secondary)

                Text("Game Over")
                    .font(.title.weight(.bold))

                if let result = viewModel.gameResult {
                    Text(result)
                        .font(.title3)
                        .foregroundStyle(.secondary)
                }

                VStack(spacing: 12) {
                    NavigationLink {
                        AnalysisView(gameID: viewModel.gameID)
                    } label: {
                        Text("View Analysis")
                            .font(.headline)
                            .frame(maxWidth: .infinity)
                            .padding()
                            .background(Color.accentColor)
                            .foregroundStyle(.white)
                            .clipShape(RoundedRectangle(cornerRadius: 12))
                    }

                    Button {
                        dismiss()
                    } label: {
                        Text("Back to Home")
                            .font(.headline)
                            .frame(maxWidth: .infinity)
                            .padding()
                            .background(Color(.systemGray5))
                            .foregroundStyle(.primary)
                            .clipShape(RoundedRectangle(cornerRadius: 12))
                    }
                }
                .padding(.top, 8)
            }
            .padding(32)
            .background(.regularMaterial)
            .clipShape(RoundedRectangle(cornerRadius: 20))
            .shadow(radius: 20)
            .padding(40)
        }
    }
}

// MARK: - Preview

#Preview {
    NavigationStack {
        GameView(gameID: "preview-game", playerColor: "white")
            .environment(APIClient())
    }
}
