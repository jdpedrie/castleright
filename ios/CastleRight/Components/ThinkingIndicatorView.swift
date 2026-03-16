import SwiftUI

struct ThinkingIndicatorView: View {
    let step: String

    @State private var activeDot = 0
    private let timer = Timer.publish(every: 0.6, on: .main, in: .common).autoconnect()

    private var label: String {
        switch step {
        case "analyzing": "Analyzing your move..."
        case "selecting": "Choosing a response..."
        case "commenting": "Writing commentary..."
        default: "Thinking..."
        }
    }

    var body: some View {
        HStack(spacing: 6) {
            HStack(spacing: 3) {
                ForEach(0..<3, id: \.self) { index in
                    Circle()
                        .fill(.secondary)
                        .frame(width: 6, height: 6)
                        .scaleEffect(activeDot == index ? 1.4 : 0.8)
                        .opacity(activeDot == index ? 1.0 : 0.4)
                        .animation(
                            .easeInOut(duration: 0.3),
                            value: activeDot
                        )
                }
            }

            Text(label)
                .font(.subheadline)
                .foregroundStyle(.secondary)
        }
        .onReceive(timer) { _ in
            activeDot = (activeDot + 1) % 3
        }
    }
}

#Preview {
    VStack(spacing: 20) {
        ThinkingIndicatorView(step: "analyzing")
        ThinkingIndicatorView(step: "selecting")
        ThinkingIndicatorView(step: "commenting")
        ThinkingIndicatorView(step: "")
    }
    .padding()
}
