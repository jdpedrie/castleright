import SwiftUI

struct EvalBarView: View {
    let eval: Double
    var flipped: Bool = false // true when player is black — flips bar so player's side is at bottom

    private var fillFraction: Double {
        if eval >= 100 { return flipped ? 0.0 : 1.0 }
        if eval <= -100 { return flipped ? 1.0 : 0.0 }
        let clamped = min(max(eval, -10.0), 10.0)
        let whiteFill = (clamped + 10.0) / 20.0
        return flipped ? 1.0 - whiteFill : whiteFill
    }

    private var label: String {
        if eval >= 100 { return "M" }
        if eval <= -100 { return "-M" }
        if eval == 0 { return "0.00" }
        if eval > 0 { return String(format: "+%.2f", eval) }
        return String(format: "%.2f", eval)
    }

    private var labelColor: Color {
        fillFraction > 0.5 ? .black : .white
    }

    var body: some View {
        GeometryReader { geo in
            ZStack(alignment: .bottom) {
                Rectangle()
                    .fill(Color(white: 0.2))

                Rectangle()
                    .fill(.white)
                    .frame(height: geo.size.height * fillFraction)
                    .animation(.easeInOut(duration: 0.3), value: fillFraction)

                Text(label)
                    .font(.system(size: 9, weight: .bold, design: .monospaced))
                    .foregroundStyle(labelColor)
                    .rotationEffect(.degrees(-90))
                    .fixedSize()
                    .position(x: geo.size.width / 2, y: geo.size.height / 2)
                    .animation(.easeInOut(duration: 0.3), value: fillFraction)
            }
        }
        .frame(width: 24)
        .clipShape(RoundedRectangle(cornerRadius: 4))
    }
}

#Preview {
    HStack(spacing: 12) {
        EvalBarView(eval: 0.0)
        EvalBarView(eval: 3.5)
        EvalBarView(eval: -2.1)
        EvalBarView(eval: 100)
        EvalBarView(eval: -100)
    }
    .frame(height: 300)
    .padding()
}
