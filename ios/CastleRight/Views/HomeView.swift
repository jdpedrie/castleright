import SwiftUI

struct HomeView: View {
    @Environment(APIClient.self) private var api
    @State private var viewModel = HomeViewModel()
    @State private var pendingColor: String?
    @State private var coachingMenuResponse: CoachingMenuResponse?
    @State private var isLoadingMenu = false

    var body: some View {
        ScrollView {
            VStack(spacing: 24) {
                playerCard
                quickStartSection
                if let stats = viewModel.profile?.stats {
                    statsGrid(stats)
                }
                recentGamesSection
            }
            .padding()
        }
        .refreshable {
            await viewModel.refresh(api: api)
        }
        .navigationTitle("CastleRight")
        .navigationDestination(item: $coachingMenuResponse) { response in
            FocusSelectionView(menuResponse: response)
        }
        .overlay {
            if viewModel.isLoading && viewModel.profile == nil {
                ProgressView("Loading...")
            }
        }
        .overlay {
            if isLoadingMenu {
                ZStack {
                    Color.black.opacity(0.3).ignoresSafeArea()
                    VStack(spacing: 12) {
                        ProgressView()
                            .controlSize(.large)
                        Text("Preparing your session...")
                            .font(.subheadline)
                            .foregroundStyle(.secondary)
                    }
                    .padding(24)
                    .background(.regularMaterial, in: RoundedRectangle(cornerRadius: 16))
                }
            }
        }
        .alert("Error", isPresented: .init(
            get: { viewModel.error != nil },
            set: { if !$0 { viewModel.error = nil } }
        )) {
            Button("Retry") {
                Task { await viewModel.loadData(api: api) }
            }
            Button("OK", role: .cancel) {}
        } message: {
            Text(viewModel.error ?? "")
        }
        .task {
            if viewModel.profile == nil {
                await viewModel.loadData(api: api)
            }
        }
    }

    // MARK: - Player Card

    @ViewBuilder
    private var playerCard: some View {
        if let profile = viewModel.profile {
            VStack(spacing: 8) {
                Text(profile.displayName ?? "Player")
                    .font(.headline)
                Text("\(profile.estimatedRating)")
                    .font(.system(size: 48, weight: .bold, design: .rounded))
                    .foregroundStyle(.primary)
                Text("Estimated Rating")
                    .font(.caption)
                    .foregroundStyle(.secondary)
                Text("\(profile.gamesPlayed) games played")
                    .font(.subheadline)
                    .foregroundStyle(.secondary)
            }
            .frame(maxWidth: .infinity)
            .padding()
            .background(.ultraThinMaterial, in: RoundedRectangle(cornerRadius: 16))
        }
    }

    // MARK: - Quick Start

    private var quickStartSection: some View {
        VStack(alignment: .leading, spacing: 12) {
            Text("New Game")
                .font(.title3.bold())

            HStack(spacing: 12) {
                quickStartButton(label: "Play as White", icon: "sun.max.fill", color: "white")
                quickStartButton(label: "Play as Black", icon: "moon.fill", color: "black")
                quickStartButton(label: "Coach's Choice", icon: "sparkles", color: "auto")
            }
        }
    }

    private func quickStartButton(label: String, icon: String, color: String) -> some View {
        Button {
            Task { await startSession(color: color) }
        } label: {
            VStack(spacing: 8) {
                Image(systemName: icon)
                    .font(.title2)
                Text(label)
                    .font(.caption)
                    .multilineTextAlignment(.center)
            }
            .frame(maxWidth: .infinity)
            .padding(.vertical, 16)
            .background(
                RoundedRectangle(cornerRadius: 12)
                    .fill(color == "white" ? Color(.systemBackground) : color == "black" ? Color(.label) : Color.accentColor)
                    .shadow(color: .black.opacity(0.08), radius: 4, y: 2)
            )
            .foregroundStyle(color == "white" ? .primary : .white)
        }
        .disabled(isLoadingMenu)
    }

    private func startSession(color: String) async {
        isLoadingMenu = true
        defer { isLoadingMenu = false }

        do {
            let response = try await api.getCoachingMenu(playerColor: color)
            coachingMenuResponse = response
        } catch {
            viewModel.error = error.localizedDescription
        }
    }

    // MARK: - Stats Grid

    private func statsGrid(_ stats: PlayerStats) -> some View {
        VStack(alignment: .leading, spacing: 12) {
            Text("Statistics")
                .font(.title3.bold())

            LazyVGrid(columns: [
                GridItem(.flexible(), spacing: 12),
                GridItem(.flexible(), spacing: 12),
            ], spacing: 12) {
                statCard(title: "Win Rate", value: "\(Int(stats.winRate * 100))%", color: .green)
                statCard(title: "Accuracy", value: "\(Int(stats.avgAccuracy))%", color: .blue)
                statCard(title: "Avg CPL", value: String(format: "%.0f", stats.avgCentipawnLoss), color: .orange)
                statCard(title: "Blunders/Game", value: String(format: "%.1f", stats.blunderRate), color: .red)
            }
        }
    }

    private func statCard(title: String, value: String, color: Color) -> some View {
        VStack(spacing: 4) {
            Text(value)
                .font(.title2.bold().monospacedDigit())
                .foregroundStyle(color)
            Text(title)
                .font(.caption)
                .foregroundStyle(.secondary)
        }
        .frame(maxWidth: .infinity)
        .padding()
        .background(.ultraThinMaterial, in: RoundedRectangle(cornerRadius: 12))
    }

    // MARK: - Recent Games

    private var recentGamesSection: some View {
        VStack(alignment: .leading, spacing: 12) {
            Text("Recent Games")
                .font(.title3.bold())

            if viewModel.games.isEmpty && !viewModel.isLoading {
                ContentUnavailableView(
                    "No Games Yet",
                    systemImage: "square.grid.3x3",
                    description: Text("Start a new game to begin your coaching journey.")
                )
            } else {
                LazyVStack(spacing: 8) {
                    ForEach(viewModel.games) { game in
                        NavigationLink(value: game) {
                            gameRow(game)
                        }
                        .buttonStyle(.plain)
                    }
                }
            }
        }
        .navigationDestination(for: Game.self) { game in
            if game.status == "finished" {
                AnalysisView(gameID: game.id)
            } else {
                GameView(gameID: game.id, playerColor: game.playerColor)
            }
        }
    }

    private func gameRow(_ game: Game) -> some View {
        HStack(spacing: 12) {
            resultBadge(game.result, status: game.status)

            VStack(alignment: .leading, spacing: 2) {
                Text(game.title ?? "Game")
                    .font(.subheadline.weight(.medium))
                    .lineLimit(1)

                HStack(spacing: 8) {
                    Text(relativeDate(game.createdAt))
                        .font(.caption)
                        .foregroundStyle(.secondary)

                    if let focus = game.focusArea {
                        Text(focus)
                            .font(.caption2)
                            .padding(.horizontal, 6)
                            .padding(.vertical, 2)
                            .background(.quaternary, in: Capsule())
                    }
                }
            }

            Spacer()

            if game.analysisAvailable == true {
                Image(systemName: "chart.bar.xaxis")
                    .font(.caption)
                    .foregroundStyle(.blue)
            }

            Image(systemName: "chevron.right")
                .font(.caption2)
                .foregroundStyle(.tertiary)
        }
        .padding(12)
        .background(.ultraThinMaterial, in: RoundedRectangle(cornerRadius: 10))
    }

    private func resultBadge(_ result: String?, status: String) -> some View {
        let (text, color): (String, Color) = {
            if status != "finished" {
                return ("...", .gray)
            }
            switch result {
            case "win": return ("W", .green)
            case "loss": return ("L", .red)
            case "draw": return ("D", .orange)
            default: return ("?", .gray)
            }
        }()

        return Text(text)
            .font(.caption.bold())
            .foregroundStyle(.white)
            .frame(width: 28, height: 28)
            .background(color, in: RoundedRectangle(cornerRadius: 6))
    }

    private func relativeDate(_ iso8601: String) -> String {
        let formatter = ISO8601DateFormatter()
        formatter.formatOptions = [.withInternetDateTime, .withFractionalSeconds]
        guard let date = formatter.date(from: iso8601) ?? ISO8601DateFormatter().date(from: iso8601) else {
            return iso8601
        }
        let relative = RelativeDateTimeFormatter()
        relative.unitsStyle = .short
        return relative.localizedString(for: date, relativeTo: .now)
    }
}

// MARK: - Hashable conformance for navigation

extension CoachingMenuResponse: @retroactive Hashable {
    public static func == (lhs: CoachingMenuResponse, rhs: CoachingMenuResponse) -> Bool {
        lhs.sessionId == rhs.sessionId
    }

    public func hash(into hasher: inout Hasher) {
        hasher.combine(sessionId)
    }
}

extension Game: @retroactive Hashable {
    public static func == (lhs: Game, rhs: Game) -> Bool {
        lhs.id == rhs.id
    }

    public func hash(into hasher: inout Hasher) {
        hasher.combine(id)
    }
}
