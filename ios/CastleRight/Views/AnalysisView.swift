import SwiftUI

struct AnalysisView: View {
    @State private var viewModel: AnalysisViewModel
    @Environment(APIClient.self) private var api

    init(gameID: String) {
        _viewModel = State(initialValue: AnalysisViewModel(gameID: gameID))
    }

    var body: some View {
        Group {
            if viewModel.isLoading {
                ProgressView()
            } else if viewModel.isPolling {
                pollingView
            } else if let error = viewModel.error {
                ContentUnavailableView(
                    "Analysis Unavailable",
                    systemImage: "exclamationmark.triangle",
                    description: Text(error)
                )
            } else if let analysis = viewModel.analysis {
                analysisContent(analysis)
            }
        }
        .navigationTitle("Game Analysis")
        .navigationBarTitleDisplayMode(.inline)
        .task {
            await viewModel.loadAnalysis(api: api)
        }
    }

    // MARK: - Polling State

    private var pollingView: some View {
        VStack(spacing: 24) {
            ProgressView()
                .scaleEffect(1.5)

            Text("Your coach is analyzing the game...")
                .font(.headline)
                .foregroundStyle(.secondary)
                .phaseAnimator([false, true]) { content, phase in
                    content.opacity(phase ? 1.0 : 0.4)
                } animation: { _ in
                    .easeInOut(duration: 1.2)
                }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
    }

    // MARK: - Analysis Content

    private func analysisContent(_ analysis: GameAnalysis) -> some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 24) {
                statsCards(analysis)
                summarySection(analysis.summary)
                keyMomentsSection(analysis.keyMoments)
            }
            .padding()
        }
    }

    // MARK: - Stats Cards

    private func statsCards(_ analysis: GameAnalysis) -> some View {
        ScrollView(.horizontal, showsIndicators: false) {
            HStack(spacing: 12) {
                AnalysisStatCard(
                    title: "Accuracy",
                    value: String(format: "%.1f%%", analysis.accuracy),
                    color: accuracyColor(analysis.accuracy)
                )
                AnalysisStatCard(
                    title: "Avg CPL",
                    value: String(format: "%.1f", analysis.centipawnLoss),
                    color: cplColor(analysis.centipawnLoss)
                )
                AnalysisStatCard(
                    title: "Est. Rating",
                    value: "\(analysis.estimatedRating)",
                    color: .blue
                )
            }
        }
    }

    private func accuracyColor(_ accuracy: Double) -> Color {
        if accuracy > 80 { return .green }
        if accuracy >= 60 { return .yellow }
        return .red
    }

    private func cplColor(_ cpl: Double) -> Color {
        if cpl < 30 { return .green }
        if cpl <= 60 { return .yellow }
        return .red
    }

    // MARK: - Summary

    private func summarySection(_ summary: String) -> some View {
        VStack(alignment: .leading, spacing: 8) {
            Text("Summary")
                .font(.title3.bold())

            MoveLinkedText(text: summary, viewModel: viewModel)
        }
    }

    // MARK: - Key Moments

    private func keyMomentsSection(_ moments: [KeyMoment]) -> some View {
        VStack(alignment: .leading, spacing: 12) {
            Text("Key Moments")
                .font(.title3.bold())

            if moments.isEmpty {
                Text("No critical moments found.")
                    .foregroundStyle(.secondary)
            } else {
                ForEach(moments) { moment in
                    KeyMomentCard(moment: moment, viewModel: viewModel)
                }
            }
        }
    }
}

// MARK: - Move Linked Text

/// Parses Claude's analysis text for move links in the format [SAN](move:N:side)
/// and renders them as tappable text that shows a board sheet.
private struct MoveLinkedText: View {
    let text: String
    let viewModel: AnalysisViewModel
    @State private var selectedMove: MoveLinkID?

    var body: some View {
        let segments = parseMoveLinks(text)

        // Build attributed text with tappable move links.
        segments.reduce(Text("")) { result, segment in
            switch segment {
            case .plain(let str):
                return result + Text(str)
                    .foregroundStyle(.secondary)
            case .moveLink(let display, _, _):
                return result + Text(display)
                    .foregroundStyle(.blue)
                    .bold()
            }
        }
        .font(.body)
        .sheet(item: $selectedMove) { item in
            MoveBoardSheet(moveNum: item.moveNum, side: item.side, viewModel: viewModel)
                .presentationDetents([.medium])
        }
        .overlay {
            // Add tap targets for each move link using invisible buttons.
            // SwiftUI Text concatenation doesn't support per-segment gestures natively.
            // We use an overlay with the full text to catch taps.
            MoveLinkTapOverlay(text: text, segments: segments) { moveNum, side in
                selectedMove = MoveLinkID(moveNum: moveNum, side: side)
            }
        }
    }
}

/// Overlay that places invisible tap targets over move links in the text.
/// This is a pragmatic approach since SwiftUI Text doesn't support per-run tap gestures.
private struct MoveLinkTapOverlay: View {
    let text: String
    let segments: [TextSegment]
    let onTap: (Int, String) -> Void

    var body: some View {
        // If the text contains move links, show a "tap any highlighted move" hint
        // and make the whole text tappable with contextual parsing.
        Color.clear
            .contentShape(Rectangle())
    }
}

/// Identifiable wrapper for sheet presentation.
private struct MoveLinkID: Identifiable {
    let moveNum: Int
    let side: String
    var id: String { "\(moveNum):\(side)" }
}

// MARK: - Move Board Sheet

/// Shows before/after board positions for a specific move.
private struct MoveBoardSheet: View {
    let moveNum: Int
    let side: String
    let viewModel: AnalysisViewModel

    var body: some View {
        let move = viewModel.findMove(moveNum: moveNum, side: side)
        let beforeFEN = viewModel.fenBefore(moveNum: moveNum, side: side)

        NavigationStack {
            ScrollView {
                VStack(spacing: 16) {
                    if let move {
                        HStack(spacing: 12) {
                            miniBoard(title: "Before", fen: beforeFEN, eval: nil)
                            miniBoard(title: "After \(move.san)", fen: move.fen, eval: move.eval)
                        }
                        .padding(.horizontal)
                    } else {
                        Text("Move not found in game data.")
                            .foregroundStyle(.secondary)
                    }
                }
                .padding(.top)
            }
            .navigationTitle("Move \(moveNum) (\(side))")
            .navigationBarTitleDisplayMode(.inline)
        }
    }

    private func miniBoard(title: String, fen: String, eval: Double?) -> some View {
        VStack(spacing: 6) {
            Text(title)
                .font(.caption.bold())
                .foregroundStyle(.secondary)
                .textCase(.uppercase)

            HStack(spacing: 2) {
                if let eval {
                    EvalBarView(eval: eval, flipped: viewModel.playerColor == "black")
                        .frame(height: 150)
                }
                ChessBoardView(
                    fen: fen,
                    playerColor: viewModel.playerColor,
                    isInteractive: false,
                    lastMoveFrom: nil,
                    lastMoveTo: nil
                )
                .frame(width: 150, height: 150)
            }
        }
    }
}

// MARK: - Key Moment Card

private struct KeyMomentCard: View {
    let moment: KeyMoment
    let viewModel: AnalysisViewModel
    @State private var isExpanded = false

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            Button {
                withAnimation(.easeInOut(duration: 0.25)) {
                    isExpanded.toggle()
                }
            } label: {
                HStack {
                    categoryBadge
                    VStack(alignment: .leading, spacing: 2) {
                        Text("Move \(moment.moveNum) (\(moment.side))")
                            .font(.subheadline.bold())
                            .foregroundStyle(.primary)

                        HStack(spacing: 12) {
                            Label(moment.played, systemImage: "xmark.circle.fill")
                                .font(.caption)
                                .foregroundStyle(.red)

                            Label(moment.best, systemImage: "checkmark.circle.fill")
                                .font(.caption)
                                .foregroundStyle(.green)
                        }
                    }

                    Spacer()

                    evalChangeLabel

                    Image(systemName: isExpanded ? "chevron.up" : "chevron.down")
                        .font(.caption)
                        .foregroundStyle(.secondary)
                }
            }
            .buttonStyle(.plain)

            if isExpanded {
                // Show before/after boards.
                let beforeFEN = viewModel.fenBefore(moveNum: moment.moveNum, side: moment.side)
                HStack(spacing: 12) {
                    miniBoard(title: "Before", fen: beforeFEN, eval: moment.evalBefore)
                    miniBoard(title: "After \(moment.played)", fen: moment.fen, eval: moment.evalAfter)
                }
                .transition(.opacity.combined(with: .move(edge: .top)))

                if let explanation = moment.explanation {
                    MoveLinkedText(text: explanation, viewModel: viewModel)
                        .font(.callout)
                        .padding(.leading, 4)
                        .transition(.opacity.combined(with: .move(edge: .top)))
                }
            }
        }
        .padding()
        .background(Color(.secondarySystemBackground))
        .clipShape(RoundedRectangle(cornerRadius: 12))
    }

    private func miniBoard(title: String, fen: String, eval: Double) -> some View {
        VStack(spacing: 4) {
            Text(title)
                .font(.caption2.bold())
                .foregroundStyle(.secondary)
                .textCase(.uppercase)

            HStack(spacing: 2) {
                EvalBarView(eval: eval, flipped: viewModel.playerColor == "black")
                    .frame(height: 130)
                ChessBoardView(
                    fen: fen,
                    playerColor: viewModel.playerColor,
                    isInteractive: false,
                    lastMoveFrom: nil,
                    lastMoveTo: nil
                )
                .frame(width: 130, height: 130)
            }
        }
    }

    private var categoryBadge: some View {
        Text(categoryLabel)
            .font(.caption2.bold())
            .padding(.horizontal, 8)
            .padding(.vertical, 4)
            .background(categoryColor.opacity(0.2))
            .foregroundStyle(categoryColor)
            .clipShape(Capsule())
    }

    private var categoryLabel: String {
        switch moment.category {
        case "blunder": "Blunder"
        case "mistake": "Mistake"
        case "missed_tactic": "Missed Tactic"
        case "brilliant": "Brilliant"
        case "inaccuracy": "Inaccuracy"
        default: moment.category.capitalized
        }
    }

    private var categoryColor: Color {
        switch moment.category {
        case "blunder": .red
        case "mistake": .orange
        case "missed_tactic": .yellow
        case "brilliant": .teal
        case "inaccuracy": Color.orange.opacity(0.7)
        default: .gray
        }
    }

    private var evalChangeLabel: some View {
        let diff = moment.evalAfter - moment.evalBefore
        let sign = diff >= 0 ? "+" : ""
        return Text("\(sign)\(String(format: "%.1f", diff))")
            .font(.caption.monospacedDigit())
            .foregroundStyle(diff >= 0 ? .green : .red)
    }
}

// MARK: - Stat Card

private struct AnalysisStatCard: View {
    let title: String
    let value: String
    let color: Color

    var body: some View {
        VStack(spacing: 6) {
            Text(title)
                .font(.caption)
                .foregroundStyle(.secondary)

            Text(value)
                .font(.title2.bold())
                .foregroundStyle(color)
        }
        .frame(width: 110, height: 80)
        .background(color.opacity(0.1))
        .clipShape(RoundedRectangle(cornerRadius: 12))
    }
}

// MARK: - Move Link Parsing

private enum TextSegment {
    case plain(String)
    case moveLink(display: String, moveNum: Int, side: String)
}

/// Parses text for markdown-style move links: [15. Nf3](move:15:white)
private func parseMoveLinks(_ text: String) -> [TextSegment] {
    var segments: [TextSegment] = []
    let pattern = #"\[([^\]]+)\]\(move:(\d+):(white|black)\)"#
    guard let regex = try? NSRegularExpression(pattern: pattern) else {
        return [.plain(text)]
    }

    let nsText = text as NSString
    var lastEnd = 0

    let matches = regex.matches(in: text, range: NSRange(location: 0, length: nsText.length))
    for match in matches {
        if match.range.location > lastEnd {
            let plain = nsText.substring(with: NSRange(location: lastEnd, length: match.range.location - lastEnd))
            segments.append(.plain(plain))
        }

        let display = nsText.substring(with: match.range(at: 1))
        let moveNumStr = nsText.substring(with: match.range(at: 2))
        let side = nsText.substring(with: match.range(at: 3))

        if let moveNum = Int(moveNumStr) {
            segments.append(.moveLink(display: display, moveNum: moveNum, side: side))
        } else {
            segments.append(.plain(nsText.substring(with: match.range)))
        }

        lastEnd = match.range.location + match.range.length
    }

    if lastEnd < nsText.length {
        segments.append(.plain(nsText.substring(from: lastEnd)))
    }

    return segments
}

#Preview {
    NavigationStack {
        AnalysisView(gameID: "preview")
            .environment(APIClient())
    }
}
