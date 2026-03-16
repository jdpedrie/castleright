import SwiftUI

struct ProfileView: View {
    @State private var viewModel = ProfileViewModel()
    @Environment(APIClient.self) private var api

    var body: some View {
        List {
            if let profile = viewModel.profile {
                playerSection(profile)
                performanceSection(profile.stats)
                accuracySection(profile.stats)
                precisionSection(profile.stats)
                instructionsSection
            }
        }
        .navigationTitle("Profile")
        .overlay {
            if viewModel.isLoading && viewModel.profile == nil {
                ProgressView()
            }
        }
        .refreshable {
            await viewModel.loadProfile(api: api)
        }
        .task {
            await viewModel.loadProfile(api: api)
        }
        .onChange(of: viewModel.displayName) {
            Task { await viewModel.saveDisplayName(api: api) }
        }
        .onChange(of: viewModel.instructions) {
            Task { await viewModel.saveInstructions(api: api) }
        }
    }

    // MARK: - Player Section

    private func playerSection(_ profile: PlayerProfile) -> some View {
        Section {
            HStack(spacing: 16) {
                Image(systemName: "person.circle.fill")
                    .font(.system(size: 56))
                    .foregroundStyle(.secondary)

                VStack(alignment: .leading, spacing: 4) {
                    TextField("Display Name", text: $viewModel.displayName)
                        .font(.title3.bold())

                    Text("\(profile.estimatedRating)")
                        .font(.title.bold())
                        .foregroundStyle(.accent)

                    Text("\(profile.gamesPlayed) games played")
                        .font(.caption)
                        .foregroundStyle(.secondary)
                }
            }
            .padding(.vertical, 4)
        }
    }

    // MARK: - Performance

    private func performanceSection(_ stats: PlayerStats) -> some View {
        Section("Performance") {
            statRow("Win Rate", value: formatRate(stats.winRate))
            statRow("Draw Rate", value: formatRate(stats.drawRate))
        }
    }

    // MARK: - Accuracy

    private func accuracySection(_ stats: PlayerStats) -> some View {
        Section("Accuracy") {
            statRow("Overall", value: formatPercent(stats.avgAccuracy))
            statRow("Opening", value: formatPercent(stats.openingAccuracy))
            statRow("Middlegame", value: formatPercent(stats.middlegameAccuracy))
            statRow("Endgame", value: formatPercent(stats.endgameAccuracy))
        }
    }

    // MARK: - Precision

    private func precisionSection(_ stats: PlayerStats) -> some View {
        Section("Precision") {
            statRow("Avg CPL", value: String(format: "%.1f", stats.avgCentipawnLoss))
            statRow("Blunders/Game", value: String(format: "%.2f", stats.blunderRate))
            statRow("Missed Tactics/Game", value: String(format: "%.2f", stats.missedTacticsRate))
        }
    }

    // MARK: - Coaching Instructions

    private var instructionsSection: some View {
        Section {
            VStack(alignment: .leading, spacing: 8) {
                if let indicator = viewModel.saveIndicator {
                    HStack {
                        Spacer()
                        Text(indicator)
                            .font(.caption.bold())
                            .foregroundStyle(.green)
                            .transition(.opacity)
                    }
                }

                TextEditor(text: $viewModel.instructions)
                    .frame(minHeight: 100)
            }
        } header: {
            Text("Coaching Instructions")
        } footer: {
            Text("Tell your coach about your goals, preferred style, or areas you want to focus on.")
        }
    }

    // MARK: - Helpers

    private func statRow(_ label: String, value: String) -> some View {
        HStack {
            Text(label)
            Spacer()
            Text(value)
                .foregroundStyle(.secondary)
                .monospacedDigit()
        }
    }

    private func formatPercent(_ value: Double) -> String {
        String(format: "%.1f%%", value)
    }

    private func formatRate(_ value: Double) -> String {
        String(format: "%.1f%%", value * 100)
    }
}

#Preview {
    NavigationStack {
        ProfileView()
            .environment(APIClient())
    }
}
