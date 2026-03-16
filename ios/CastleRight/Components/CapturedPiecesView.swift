import SwiftUI

struct CapturedPiecesView: View {
    let fen: String
    let capturedBy: String

    private static let startingCounts: [Character: Int] = [
        "P": 8, "N": 2, "B": 2, "R": 2, "Q": 1, "K": 1,
        "p": 8, "n": 2, "b": 2, "r": 2, "q": 1, "k": 1,
    ]

    // Black pieces (captured by white)
    private static let blackPieceChars: [(fen: Character, unicode: String, order: Int)] = [
        ("q", "\u{265B}", 0), // queen
        ("r", "\u{265C}", 1), // rook
        ("b", "\u{265D}", 2), // bishop
        ("n", "\u{265E}", 3), // knight
        ("p", "\u{265F}", 4), // pawn
    ]

    // White pieces (captured by black)
    private static let whitePieceChars: [(fen: Character, unicode: String, order: Int)] = [
        ("Q", "\u{2655}", 0),
        ("R", "\u{2656}", 1),
        ("B", "\u{2657}", 2),
        ("N", "\u{2658}", 3),
        ("P", "\u{2659}", 4),
    ]

    private var capturedPieces: String {
        let boardPart = fen.split(separator: " ").first ?? Substring(fen)

        var boardCounts: [Character: Int] = [:]
        for ch in boardPart where ch.isLetter {
            boardCounts[ch, default: 0] += 1
        }

        let pieces = capturedBy == "white"
            ? Self.blackPieceChars
            : Self.whitePieceChars

        var result = ""
        for piece in pieces {
            let starting = Self.startingCounts[piece.fen] ?? 0
            let onBoard = boardCounts[piece.fen] ?? 0
            let captured = max(starting - onBoard, 0)
            for _ in 0..<captured {
                result.append(piece.unicode)
            }
        }
        return result
    }

    var body: some View {
        Text(capturedPieces)
            .font(.system(size: 14))
            .lineLimit(1)
            .fixedSize()
    }
}

#Preview {
    VStack(alignment: .leading, spacing: 12) {
        Text("Starting position:")
        CapturedPiecesView(
            fen: "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1",
            capturedBy: "white"
        )

        Text("After some captures:")
        CapturedPiecesView(
            fen: "r1bqkb1r/pppp1ppp/2n2n2/4p3/4P3/5N2/PPPP1PPP/RNBQKB1R w KQkq - 2 3",
            capturedBy: "white"
        )

        Text("Lots captured by white:")
        CapturedPiecesView(
            fen: "4k3/8/8/8/8/8/PPPPPPPP/RNBQKBNR w KQ - 0 1",
            capturedBy: "white"
        )
    }
    .padding()
}
