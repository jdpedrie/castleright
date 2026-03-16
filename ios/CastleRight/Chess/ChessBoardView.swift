import SwiftUI

// MARK: - Board Model

struct PieceInfo: Equatable {
    enum PieceType: String { case pawn, knight, bishop, rook, queen, king }
    enum PieceColor: String { case white, black }

    let type: PieceType
    let color: PieceColor

    var unicode: String {
        switch (color, type) {
        case (.white, .king):   return "♔"
        case (.white, .queen):  return "♕"
        case (.white, .rook):   return "♖"
        case (.white, .bishop): return "♗"
        case (.white, .knight): return "♘"
        case (.white, .pawn):   return "♙"
        case (.black, .king):   return "♚"
        case (.black, .queen):  return "♛"
        case (.black, .rook):   return "♜"
        case (.black, .bishop): return "♝"
        case (.black, .knight): return "♞"
        case (.black, .pawn):   return "♟"
        }
    }
}

struct ChessMove: Equatable {
    let from: Int
    let to: Int
    let promotion: PieceInfo.PieceType?

    var uci: String {
        let fromStr = BoardState.squareName(from)
        let toStr = BoardState.squareName(to)
        let promoSuffix: String
        switch promotion {
        case .queen:  promoSuffix = "q"
        case .rook:   promoSuffix = "r"
        case .bishop: promoSuffix = "b"
        case .knight: promoSuffix = "n"
        default:      promoSuffix = ""
        }
        return "\(fromStr)\(toStr)\(promoSuffix)"
    }
}

struct BoardState {
    var pieces: [Int: PieceInfo] = [:]
    var activeColor: PieceInfo.PieceColor = .white
    var castlingRights: String = "KQkq"
    var enPassantSquare: Int? = nil
    var halfmoveClock: Int = 0
    var fullmoveNumber: Int = 1

    // MARK: - FEN Parsing

    init(fen: String) {
        let parts = fen.split(separator: " ")
        guard parts.count >= 1 else { return }

        // Piece placement
        let rows = parts[0].split(separator: "/")
        for (rowIdx, row) in rows.enumerated() {
            let rank = 7 - rowIdx  // FEN starts from rank 8
            var file = 0
            for ch in row {
                if let emptyCount = ch.wholeNumberValue {
                    file += emptyCount
                } else {
                    let color: PieceInfo.PieceColor = ch.isUppercase ? .white : .black
                    let type: PieceInfo.PieceType
                    switch ch.lowercased() {
                    case "k": type = .king
                    case "q": type = .queen
                    case "r": type = .rook
                    case "b": type = .bishop
                    case "n": type = .knight
                    case "p": type = .pawn
                    default: file += 1; continue
                    }
                    pieces[rank * 8 + file] = PieceInfo(type: type, color: color)
                    file += 1
                }
            }
        }

        // Active color
        if parts.count > 1 {
            activeColor = parts[1] == "b" ? .black : .white
        }

        // Castling rights
        if parts.count > 2 {
            castlingRights = String(parts[2])
        }

        // En passant
        if parts.count > 3 && parts[3] != "-" {
            enPassantSquare = Self.squareIndex(String(parts[3]))
        }

        if parts.count > 4 { halfmoveClock = Int(parts[4]) ?? 0 }
        if parts.count > 5 { fullmoveNumber = Int(parts[5]) ?? 1 }
    }

    // MARK: - Square Utilities

    static func squareIndex(_ name: String) -> Int? {
        guard name.count == 2 else { return nil }
        let chars = Array(name)
        guard let file = chars[0].asciiValue.map({ Int($0) - Int(Character("a").asciiValue!) }),
              let rank = chars[1].wholeNumberValue else { return nil }
        let r = rank - 1
        guard file >= 0, file < 8, r >= 0, r < 8 else { return nil }
        return r * 8 + file
    }

    static func squareName(_ index: Int) -> String {
        let file = index % 8
        let rank = index / 8
        let fileCh = Character(UnicodeScalar(Int(Character("a").asciiValue!) + file)!)
        return "\(fileCh)\(rank + 1)"
    }

    static func fileOf(_ index: Int) -> Int { index % 8 }
    static func rankOf(_ index: Int) -> Int { index / 8 }

    // MARK: - King Location

    func kingSquare(for color: PieceInfo.PieceColor) -> Int? {
        pieces.first(where: { $0.value.type == .king && $0.value.color == color })?.key
    }

    // MARK: - Check Detection

    func isInCheck(color: PieceInfo.PieceColor) -> Bool {
        guard let kingSq = kingSquare(for: color) else { return false }
        return isAttacked(square: kingSq, by: color == .white ? .black : .white)
    }

    func isAttacked(square target: Int, by attacker: PieceInfo.PieceColor) -> Bool {
        for (sq, piece) in pieces where piece.color == attacker {
            if canAttack(from: sq, to: target, piece: piece) {
                return true
            }
        }
        return false
    }

    private func canAttack(from: Int, to: Int, piece: PieceInfo) -> Bool {
        let ff = Self.fileOf(from), fr = Self.rankOf(from)
        let tf = Self.fileOf(to), tr = Self.rankOf(to)
        let df = tf - ff, dr = tr - fr

        switch piece.type {
        case .pawn:
            let dir = piece.color == .white ? 1 : -1
            return dr == dir && abs(df) == 1

        case .knight:
            let adf = abs(df), adr = abs(dr)
            return (adf == 1 && adr == 2) || (adf == 2 && adr == 1)

        case .bishop:
            return abs(df) == abs(dr) && abs(df) > 0 && isClearDiagonal(from: from, to: to)

        case .rook:
            return (df == 0 || dr == 0) && (df != 0 || dr != 0) && isClearStraight(from: from, to: to)

        case .queen:
            if abs(df) == abs(dr) && abs(df) > 0 {
                return isClearDiagonal(from: from, to: to)
            }
            if df == 0 || dr == 0, df != 0 || dr != 0 {
                return isClearStraight(from: from, to: to)
            }
            return false

        case .king:
            return abs(df) <= 1 && abs(dr) <= 1
        }
    }

    private func isClearStraight(from: Int, to: Int) -> Bool {
        let ff = Self.fileOf(from), fr = Self.rankOf(from)
        let tf = Self.fileOf(to), tr = Self.rankOf(to)
        let stepF = tf == ff ? 0 : (tf > ff ? 1 : -1)
        let stepR = tr == fr ? 0 : (tr > fr ? 1 : -1)
        var cf = ff + stepF, cr = fr + stepR
        while cf != tf || cr != tr {
            if pieces[cr * 8 + cf] != nil { return false }
            cf += stepF; cr += stepR
        }
        return true
    }

    private func isClearDiagonal(from: Int, to: Int) -> Bool {
        return isClearStraight(from: from, to: to) // same algorithm works
    }

    // MARK: - Move Generation

    func legalMoves(from square: Int) -> [ChessMove] {
        guard let piece = pieces[square], piece.color == activeColor else { return [] }
        var moves: [ChessMove] = []

        let pseudos = pseudoLegalMoves(from: square, piece: piece)
        for m in pseudos {
            if isLegal(move: m) {
                moves.append(m)
            }
        }
        return moves
    }

    private func pseudoLegalMoves(from sq: Int, piece: PieceInfo) -> [ChessMove] {
        var moves: [ChessMove] = []
        let file = Self.fileOf(sq), rank = Self.rankOf(sq)

        switch piece.type {
        case .pawn:
            let dir = piece.color == .white ? 1 : -1
            let startRank = piece.color == .white ? 1 : 6
            let promoRank = piece.color == .white ? 7 : 0

            // Single push
            let fwd = sq + dir * 8
            if fwd >= 0, fwd < 64, pieces[fwd] == nil {
                if Self.rankOf(fwd) == promoRank {
                    for pt: PieceInfo.PieceType in [.queen, .rook, .bishop, .knight] {
                        moves.append(ChessMove(from: sq, to: fwd, promotion: pt))
                    }
                } else {
                    moves.append(ChessMove(from: sq, to: fwd, promotion: nil))
                }

                // Double push
                if rank == startRank {
                    let fwd2 = sq + dir * 16
                    if fwd2 >= 0, fwd2 < 64, pieces[fwd2] == nil {
                        moves.append(ChessMove(from: sq, to: fwd2, promotion: nil))
                    }
                }
            }

            // Captures
            for captureDF in [-1, 1] {
                let cf = file + captureDF
                guard cf >= 0, cf < 8 else { continue }
                let target = sq + dir * 8 + captureDF
                guard target >= 0, target < 64 else { continue }

                let isCapture = pieces[target].map { $0.color != piece.color } ?? false
                let isEnPassant = target == enPassantSquare

                if isCapture || isEnPassant {
                    if Self.rankOf(target) == promoRank {
                        for pt: PieceInfo.PieceType in [.queen, .rook, .bishop, .knight] {
                            moves.append(ChessMove(from: sq, to: target, promotion: pt))
                        }
                    } else {
                        moves.append(ChessMove(from: sq, to: target, promotion: nil))
                    }
                }
            }

        case .knight:
            let offsets = [(-2, -1), (-2, 1), (-1, -2), (-1, 2), (1, -2), (1, 2), (2, -1), (2, 1)]
            for (df, dr) in offsets {
                let tf = file + df, tr = rank + dr
                guard tf >= 0, tf < 8, tr >= 0, tr < 8 else { continue }
                let target = tr * 8 + tf
                if pieces[target]?.color != piece.color {
                    moves.append(ChessMove(from: sq, to: target, promotion: nil))
                }
            }

        case .bishop:
            moves += slidingMoves(from: sq, piece: piece, directions: [(-1,-1),(-1,1),(1,-1),(1,1)])

        case .rook:
            moves += slidingMoves(from: sq, piece: piece, directions: [(-1,0),(1,0),(0,-1),(0,1)])

        case .queen:
            moves += slidingMoves(from: sq, piece: piece, directions: [(-1,-1),(-1,1),(1,-1),(1,1),(-1,0),(1,0),(0,-1),(0,1)])

        case .king:
            let offsets = [(-1,-1),(-1,0),(-1,1),(0,-1),(0,1),(1,-1),(1,0),(1,1)]
            for (df, dr) in offsets {
                let tf = file + df, tr = rank + dr
                guard tf >= 0, tf < 8, tr >= 0, tr < 8 else { continue }
                let target = tr * 8 + tf
                if pieces[target]?.color != piece.color {
                    moves.append(ChessMove(from: sq, to: target, promotion: nil))
                }
            }

            // Castling
            let backRank = piece.color == .white ? 0 : 7
            if rank == backRank && file == 4 {
                let enemy = piece.color == .white ? PieceInfo.PieceColor.black : .white
                let inCheck = isAttacked(square: sq, by: enemy)

                // Kingside
                let kChar: Character = piece.color == .white ? "K" : "k"
                if castlingRights.contains(kChar) && !inCheck {
                    let f = backRank * 8 + 5
                    let g = backRank * 8 + 6
                    let rookSq = backRank * 8 + 7
                    if pieces[f] == nil && pieces[g] == nil,
                       pieces[rookSq]?.type == .rook && pieces[rookSq]?.color == piece.color,
                       !isAttacked(square: f, by: enemy),
                       !isAttacked(square: g, by: enemy) {
                        moves.append(ChessMove(from: sq, to: g, promotion: nil))
                    }
                }
                // Queenside
                let qChar: Character = piece.color == .white ? "Q" : "q"
                if castlingRights.contains(qChar) && !inCheck {
                    let d = backRank * 8 + 3
                    let c = backRank * 8 + 2
                    let b = backRank * 8 + 1
                    let rookSq = backRank * 8
                    if pieces[d] == nil && pieces[c] == nil && pieces[b] == nil,
                       pieces[rookSq]?.type == .rook && pieces[rookSq]?.color == piece.color,
                       !isAttacked(square: d, by: enemy),
                       !isAttacked(square: c, by: enemy) {
                        moves.append(ChessMove(from: sq, to: c, promotion: nil))
                    }
                }
            }
        }

        return moves
    }

    private func slidingMoves(from sq: Int, piece: PieceInfo, directions: [(Int, Int)]) -> [ChessMove] {
        var moves: [ChessMove] = []
        let file = Self.fileOf(sq), rank = Self.rankOf(sq)

        for (df, dr) in directions {
            var tf = file + df, tr = rank + dr
            while tf >= 0 && tf < 8 && tr >= 0 && tr < 8 {
                let target = tr * 8 + tf
                if let occupant = pieces[target] {
                    if occupant.color != piece.color {
                        moves.append(ChessMove(from: sq, to: target, promotion: nil))
                    }
                    break
                }
                moves.append(ChessMove(from: sq, to: target, promotion: nil))
                tf += df; tr += dr
            }
        }
        return moves
    }

    // MARK: - Legality Check (king safety)

    func isLegal(move: ChessMove) -> Bool {
        var newState = self
        let piece = newState.pieces[move.from]!
        newState.pieces[move.from] = nil

        // En passant capture: remove the captured pawn
        if piece.type == .pawn && move.to == enPassantSquare {
            let capturedPawnSq = move.to + (piece.color == .white ? -8 : 8)
            newState.pieces[capturedPawnSq] = nil
        }

        // Place piece (possibly promoted)
        if let promo = move.promotion {
            newState.pieces[move.to] = PieceInfo(type: promo, color: piece.color)
        } else {
            newState.pieces[move.to] = piece
        }

        // Castling: move the rook too
        if piece.type == .king && abs(Self.fileOf(move.to) - Self.fileOf(move.from)) == 2 {
            let backRank = Self.rankOf(move.from)
            if Self.fileOf(move.to) == 6 { // kingside
                newState.pieces[backRank * 8 + 7] = nil
                newState.pieces[backRank * 8 + 5] = PieceInfo(type: .rook, color: piece.color)
            } else { // queenside
                newState.pieces[backRank * 8 + 0] = nil
                newState.pieces[backRank * 8 + 3] = PieceInfo(type: .rook, color: piece.color)
            }
        }

        // King must not be in check after the move
        guard let kingSq = newState.pieces.first(where: { $0.value.type == .king && $0.value.color == piece.color })?.key else {
            return false
        }
        let enemy: PieceInfo.PieceColor = piece.color == .white ? .black : .white
        return !newState.isAttacked(square: kingSq, by: enemy)
    }
}

// MARK: - ChessBoardView

struct ChessBoardView: View {
    let fen: String
    let playerColor: String
    let isInteractive: Bool
    let lastMoveFrom: String?
    let lastMoveTo: String?
    var onMove: ((String) -> Void)?

    @State private var selectedSquare: Int? = nil
    @State private var legalMovesForSelected: [ChessMove] = []
    @State private var dragOffset: CGSize = .zero
    @State private var dragSquare: Int? = nil
    @State private var promotionMove: ChessMove? = nil

    private let lightSquare = Color(red: 0xF0/255, green: 0xD9/255, blue: 0xB5/255)
    private let darkSquare = Color(red: 0xB5/255, green: 0x88/255, blue: 0x63/255)

    private var boardState: BoardState { BoardState(fen: fen) }

    private var isFlipped: Bool { playerColor == "black" }

    private var lastMoveFromIdx: Int? {
        lastMoveFrom.flatMap(BoardState.squareIndex)
    }
    private var lastMoveToIdx: Int? {
        lastMoveTo.flatMap(BoardState.squareIndex)
    }

    private var playerPieceColor: PieceInfo.PieceColor {
        playerColor == "black" ? .black : .white
    }

    var body: some View {
        GeometryReader { geo in
            let boardSize = min(geo.size.width, geo.size.height)
            let squareSize = boardSize / 8

            ZStack {
                boardGrid(squareSize: squareSize)
                piecesLayer(squareSize: squareSize)

                if promotionMove != nil {
                    promotionPicker(squareSize: squareSize)
                }
            }
            .frame(width: boardSize, height: boardSize)
            .frame(maxWidth: .infinity, maxHeight: .infinity)
        }
        .aspectRatio(1, contentMode: .fit)
    }

    // MARK: - Board Grid

    private func boardGrid(squareSize: CGFloat) -> some View {
        Canvas { context, size in
            let state = boardState

            for rank in 0..<8 {
                for file in 0..<8 {
                    let displayRank = isFlipped ? rank : (7 - rank)
                    let displayFile = isFlipped ? (7 - file) : file
                    let squareIdx = displayRank * 8 + displayFile

                    let rect = CGRect(
                        x: CGFloat(file) * squareSize,
                        y: CGFloat(rank) * squareSize,
                        width: squareSize,
                        height: squareSize
                    )

                    // Base square color
                    let isLight = (file + rank) % 2 == 0
                    context.fill(Path(rect), with: .color(isLight ? lightSquare : darkSquare))

                    // Last move highlight
                    if squareIdx == lastMoveFromIdx || squareIdx == lastMoveToIdx {
                        context.fill(Path(rect), with: .color(.blue.opacity(0.3)))
                    }

                    // Selected square highlight
                    if squareIdx == selectedSquare {
                        context.fill(Path(rect), with: .color(.yellow.opacity(0.4)))
                    }

                    // Check highlight
                    if let piece = state.pieces[squareIdx],
                       piece.type == .king,
                       piece.color == state.activeColor,
                       state.isInCheck(color: piece.color) {
                        let gradient = Gradient(colors: [.red.opacity(0.8), .red.opacity(0)])
                        let center = CGPoint(x: rect.midX, y: rect.midY)
                        context.fill(
                            Path(rect),
                            with: .radialGradient(
                                gradient,
                                center: center,
                                startRadius: 0,
                                endRadius: squareSize * 0.7
                            )
                        )
                    }
                }
            }
        }
        .allowsHitTesting(false)
    }

    // MARK: - Pieces Layer

    private func piecesLayer(squareSize: CGFloat) -> some View {
        let state = boardState

        return ZStack {
            // Legal move indicators
            ForEach(legalMovesForSelected, id: \.to) { move in
                let pos = displayPosition(for: move.to, squareSize: squareSize)
                let isCapture = state.pieces[move.to] != nil ||
                    (state.pieces[selectedSquare ?? -1]?.type == .pawn && move.to == state.enPassantSquare)

                Group {
                    if isCapture {
                        Circle()
                            .strokeBorder(Color.black.opacity(0.3), lineWidth: squareSize * 0.08)
                            .frame(width: squareSize * 0.85, height: squareSize * 0.85)
                    } else {
                        Circle()
                            .fill(Color.black.opacity(0.2))
                            .frame(width: squareSize * 0.3, height: squareSize * 0.3)
                    }
                }
                .position(x: pos.x + squareSize / 2, y: pos.y + squareSize / 2)
                .allowsHitTesting(false)
            }

            // Coordinate labels
            ForEach(0..<8, id: \.self) { file in
                let displayFile = isFlipped ? (7 - file) : file
                let label = String(Character(UnicodeScalar(Int(Character("a").asciiValue!) + displayFile)!))
                Text(label)
                    .font(.system(size: squareSize * 0.14, weight: .semibold))
                    .foregroundStyle((file % 2 == 0) == isFlipped ? darkSquare : lightSquare)
                    .position(
                        x: CGFloat(file) * squareSize + squareSize * 0.9,
                        y: 7 * squareSize + squareSize * 0.9
                    )
                    .allowsHitTesting(false)
            }
            ForEach(0..<8, id: \.self) { rank in
                let displayRank = isFlipped ? rank : (7 - rank)
                let label = "\(displayRank + 1)"
                Text(label)
                    .font(.system(size: squareSize * 0.14, weight: .semibold))
                    .foregroundStyle((rank % 2 == 0) ? darkSquare : lightSquare)
                    .position(
                        x: squareSize * 0.1,
                        y: CGFloat(rank) * squareSize + squareSize * 0.14
                    )
                    .allowsHitTesting(false)
            }

            // Pieces
            ForEach(Array(state.pieces.keys.sorted()), id: \.self) { sq in
                if let piece = state.pieces[sq] {
                    let pos = displayPosition(for: sq, squareSize: squareSize)
                    let isDragging = dragSquare == sq

                    Text(piece.unicode)
                        .font(.system(size: squareSize * 0.75))
                        .shadow(color: .black.opacity(0.25), radius: 1, x: 1, y: 1)
                        .frame(width: squareSize, height: squareSize)
                        .position(
                            x: pos.x + squareSize / 2 + (isDragging ? dragOffset.width : 0),
                            y: pos.y + squareSize / 2 + (isDragging ? dragOffset.height : 0)
                        )
                        .zIndex(isDragging ? 100 : 0)
                        .scaleEffect(isDragging ? 1.2 : 1.0)
                        .animation(.easeOut(duration: 0.1), value: isDragging)
                }
            }

            // Invisible interaction layer
            if isInteractive && promotionMove == nil {
                interactionLayer(squareSize: squareSize, state: state)
            }
        }
    }

    // MARK: - Interaction Layer

    private func interactionLayer(squareSize: CGFloat, state: BoardState) -> some View {
        ForEach(0..<64, id: \.self) { sq in
            let pos = displayPosition(for: sq, squareSize: squareSize)

            Color.clear
                .frame(width: squareSize, height: squareSize)
                .contentShape(Rectangle())
                .position(x: pos.x + squareSize / 2, y: pos.y + squareSize / 2)
                .gesture(
                    DragGesture(minimumDistance: 0)
                        .onChanged { value in
                            if dragSquare == nil {
                                handleTouchDown(sq, squareSize: squareSize, state: state)
                            }
                            if dragSquare == sq {
                                dragOffset = value.translation
                            }
                        }
                        .onEnded { value in
                            if dragSquare == sq && (abs(value.translation.width) > squareSize * 0.3 ||
                                                     abs(value.translation.height) > squareSize * 0.3) {
                                // Drag ended: find target square
                                let landingX = displayPosition(for: sq, squareSize: squareSize).x + squareSize / 2 + value.translation.width
                                let landingY = displayPosition(for: sq, squareSize: squareSize).y + squareSize / 2 + value.translation.height

                                let targetFile = Int(landingX / squareSize)
                                let targetRank = Int(landingY / squareSize)

                                if targetFile >= 0, targetFile < 8, targetRank >= 0, targetRank < 8 {
                                    let displayFile = isFlipped ? (7 - targetFile) : targetFile
                                    let displayRank = isFlipped ? targetRank : (7 - targetRank)
                                    let targetIdx = displayRank * 8 + displayFile

                                    handleDrop(on: targetIdx)
                                } else {
                                    cancelDrag()
                                }
                            } else if dragSquare != nil {
                                // Was a tap (minimal drag distance)
                                handleTap(sq, state: state)
                                dragSquare = nil
                                dragOffset = .zero
                            } else {
                                handleTap(sq, state: state)
                            }
                        }
                )
        }
    }

    // MARK: - Touch Handling

    private func handleTouchDown(_ sq: Int, squareSize: CGFloat, state: BoardState) {
        if let piece = state.pieces[sq], piece.color == playerPieceColor, piece.color == state.activeColor {
            dragSquare = sq
            dragOffset = .zero
            selectedSquare = sq
            legalMovesForSelected = uniqueLegalMoves(from: sq)
            lightHaptic()
        }
    }

    private func handleTap(_ sq: Int, state: BoardState) {
        let state = boardState

        if let selected = selectedSquare {
            // Check if tapped square is a legal move destination
            if let move = legalMovesForSelected.first(where: { $0.to == sq }) {
                // Check if this is a promotion (multiple moves with same destination)
                let promoMoves = legalMovesForSelected.filter { $0.to == sq && $0.promotion != nil }
                if promoMoves.count > 1 {
                    promotionMove = move
                } else {
                    executeMove(move)
                }
                return
            }

            // Tap on another own piece: switch selection
            if let piece = state.pieces[sq], piece.color == playerPieceColor, piece.color == state.activeColor {
                selectedSquare = sq
                legalMovesForSelected = uniqueLegalMoves(from: sq)
                lightHaptic()
                return
            }

            // Tap elsewhere: deselect
            selectedSquare = nil
            legalMovesForSelected = []
        } else {
            // No selection: select own piece
            if let piece = state.pieces[sq], piece.color == playerPieceColor, piece.color == state.activeColor {
                selectedSquare = sq
                legalMovesForSelected = uniqueLegalMoves(from: sq)
                lightHaptic()
            }
        }
    }

    private func handleDrop(on targetIdx: Int) {
        defer {
            dragSquare = nil
            dragOffset = .zero
        }

        guard let selected = selectedSquare else { return }

        if let move = legalMovesForSelected.first(where: { $0.to == targetIdx }) {
            let promoMoves = legalMovesForSelected.filter { $0.to == targetIdx && $0.promotion != nil }
            if promoMoves.count > 1 {
                promotionMove = move
                mediumHaptic()
            } else {
                executeMove(move)
            }
        } else {
            errorHaptic()
        }
    }

    private func cancelDrag() {
        dragSquare = nil
        dragOffset = .zero
        errorHaptic()
    }

    private func executeMove(_ move: ChessMove) {
        mediumHaptic()
        selectedSquare = nil
        legalMovesForSelected = []
        dragSquare = nil
        dragOffset = .zero
        onMove?(move.uci)
    }

    // Returns legal moves with unique destinations (for non-promotion moves)
    private func uniqueLegalMoves(from sq: Int) -> [ChessMove] {
        let state = boardState
        let all = state.legalMoves(from: sq)
        // Keep all moves (including all promotions) for the tap/drop handler to differentiate
        return all
    }

    // MARK: - Promotion Picker

    private func promotionPicker(squareSize: CGFloat) -> some View {
        let move = promotionMove!
        let piece = boardState.pieces[selectedSquare ?? move.from]
        let color = piece?.color ?? .white
        let promoTypes: [PieceInfo.PieceType] = [.queen, .rook, .bishop, .knight]

        let pos = displayPosition(for: move.to, squareSize: squareSize)
        let isTop = pos.y < squareSize * 4

        return ZStack {
            // Dimming overlay
            Color.black.opacity(0.3)
                .onTapGesture {
                    promotionMove = nil
                    selectedSquare = nil
                    legalMovesForSelected = []
                }

            VStack(spacing: 0) {
                ForEach(Array(promoTypes.enumerated()), id: \.offset) { idx, type in
                    let promoPiece = PieceInfo(type: type, color: color)
                    Button {
                        let finalMove = ChessMove(from: move.from, to: move.to, promotion: type)
                        promotionMove = nil
                        executeMove(finalMove)
                    } label: {
                        Text(promoPiece.unicode)
                            .font(.system(size: squareSize * 0.7))
                            .frame(width: squareSize, height: squareSize)
                            .background(
                                RoundedRectangle(cornerRadius: 4)
                                    .fill(.ultraThickMaterial)
                            )
                    }
                }
            }
            .background(
                RoundedRectangle(cornerRadius: 8)
                    .fill(.ultraThickMaterial)
                    .shadow(color: .black.opacity(0.3), radius: 8, y: 4)
            )
            .position(
                x: pos.x + squareSize / 2,
                y: isTop ? pos.y + squareSize * 2 : pos.y - squareSize * 1.5
            )
        }
    }

    // MARK: - Helpers

    private func displayPosition(for squareIdx: Int, squareSize: CGFloat) -> CGPoint {
        let file = BoardState.fileOf(squareIdx)
        let rank = BoardState.rankOf(squareIdx)
        let displayFile = isFlipped ? (7 - file) : file
        let displayRow = isFlipped ? rank : (7 - rank)
        return CGPoint(
            x: CGFloat(displayFile) * squareSize,
            y: CGFloat(displayRow) * squareSize
        )
    }

    private func lightHaptic() {
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
    }

    private func mediumHaptic() {
        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
    }

    private func errorHaptic() {
        UINotificationFeedbackGenerator().notificationOccurred(.error)
    }
}

// MARK: - Preview

#Preview("Starting Position") {
    ChessBoardView(
        fen: "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1",
        playerColor: "white",
        isInteractive: true,
        lastMoveFrom: nil,
        lastMoveTo: nil,
        onMove: { print("Move: \($0)") }
    )
    .padding()
}

#Preview("Mid-game (Black)") {
    ChessBoardView(
        fen: "r1bqkb1r/pppppppp/2n2n2/8/4P3/5N2/PPPP1PPP/RNBQKB1R w KQkq - 2 3",
        playerColor: "black",
        isInteractive: true,
        lastMoveFrom: "e2",
        lastMoveTo: "e4",
        onMove: { print("Move: \($0)") }
    )
    .padding()
}
