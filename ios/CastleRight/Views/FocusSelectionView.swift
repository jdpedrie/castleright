import SwiftUI

struct FocusSelectionView: View {
    @Environment(APIClient.self) private var api
    @State private var viewModel: FocusSelectionViewModel
    @State private var navigateToGame = false

    init(menuResponse: CoachingMenuResponse) {
        _viewModel = State(initialValue: FocusSelectionViewModel(menuResponse: menuResponse))
    }

    var body: some View {
        ZStack {
            ScrollView {
                VStack(alignment: .leading, spacing: 24) {
                    coachIntroduction
                    optionsList
                    customFocusField
                }
                .padding()
                .padding(.bottom, 80)
            }

            VStack {
                Spacer()
                startButton
            }
        }
        .navigationTitle("Choose Your Focus")
        .navigationBarTitleDisplayMode(.inline)
        .navigationDestination(isPresented: $navigateToGame) {
            if let gameID = viewModel.createdGameID {
                GameView(gameID: gameID, playerColor: viewModel.menuResponse.playerColor)
            }
        }
        .overlay {
            if viewModel.isCreatingGame {
                creatingOverlay
            }
        }
        .alert("Error", isPresented: .init(
            get: { viewModel.error != nil },
            set: { if !$0 { viewModel.error = nil } }
        )) {
            Button("Retry") {
                Task { await viewModel.createGame(api: api) }
            }
            Button("Cancel", role: .cancel) {}
        } message: {
            Text(viewModel.error ?? "")
        }
        .onChange(of: viewModel.createdGameID) { _, newValue in
            if newValue != nil {
                navigateToGame = true
            }
        }
    }

    // MARK: - Coach Introduction

    private var coachIntroduction: some View {
        VStack(alignment: .leading, spacing: 8) {
            Label("Your Coach", systemImage: "sparkles")
                .font(.headline)
                .foregroundStyle(.accent)

            Text(viewModel.menuResponse.menuText)
                .font(.body)
                .foregroundStyle(.secondary)
                .fixedSize(horizontal: false, vertical: true)
        }
        .padding()
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(.ultraThinMaterial, in: RoundedRectangle(cornerRadius: 16))
    }

    // MARK: - Options List

    private var optionsList: some View {
        VStack(alignment: .leading, spacing: 12) {
            Text("Focus Area")
                .font(.title3.bold())

            ForEach(Array(viewModel.options.enumerated()), id: \.element.id) { index, option in
                optionCard(option: option, index: index)
            }
        }
    }

    private func optionCard(option: MenuOption, index: Int) -> some View {
        let isSelected = viewModel.selectedOptionIndex == index

        return Button {
            withAnimation(.easeInOut(duration: 0.2)) {
                viewModel.selectOption(index)
            }
        } label: {
            HStack(alignment: .top, spacing: 12) {
                Image(systemName: isSelected ? "largecircle.fill.circle" : "circle")
                    .font(.title3)
                    .foregroundStyle(isSelected ? .accent : .secondary)
                    .animation(.easeInOut, value: isSelected)

                VStack(alignment: .leading, spacing: 4) {
                    Text(option.label)
                        .font(.subheadline.weight(.semibold))
                        .foregroundStyle(.primary)
                    Text(option.description)
                        .font(.caption)
                        .foregroundStyle(.secondary)
                        .fixedSize(horizontal: false, vertical: true)
                }

                Spacer()
            }
            .padding(14)
            .background(
                RoundedRectangle(cornerRadius: 12)
                    .fill(isSelected ? Color.accentColor.opacity(0.08) : Color(.secondarySystemBackground))
            )
            .overlay(
                RoundedRectangle(cornerRadius: 12)
                    .strokeBorder(isSelected ? Color.accentColor : .clear, lineWidth: 1.5)
            )
        }
        .buttonStyle(.plain)
    }

    // MARK: - Custom Focus

    private var customFocusField: some View {
        VStack(alignment: .leading, spacing: 8) {
            Text("Or describe your own focus")
                .font(.subheadline)
                .foregroundStyle(.secondary)

            TextField("e.g., Practice knight forks", text: $viewModel.customFocusText)
                .textFieldStyle(.roundedBorder)
                .onChange(of: viewModel.customFocusText) { _, newValue in
                    if !newValue.isEmpty {
                        viewModel.selectedOptionIndex = nil
                    }
                }
        }
    }

    // MARK: - Start Button

    private var startButton: some View {
        Button {
            Task { await viewModel.createGame(api: api) }
        } label: {
            Text("Start Game")
                .font(.headline)
                .frame(maxWidth: .infinity)
                .padding(.vertical, 14)
        }
        .buttonStyle(.borderedProminent)
        .disabled(!viewModel.canStart || viewModel.isCreatingGame)
        .padding(.horizontal)
        .padding(.bottom, 8)
        .background(.ultraThinMaterial)
    }

    // MARK: - Creating Overlay

    private var creatingOverlay: some View {
        ZStack {
            Color.black.opacity(0.4).ignoresSafeArea()

            VStack(spacing: 20) {
                Image(systemName: "hourglass")
                    .font(.system(size: 44))
                    .foregroundStyle(.accent)
                    .symbolEffect(.variableColor.iterative, options: .repeating)

                Text("Setting up your game...")
                    .font(.headline)

                Text("The coach is preparing a personalized experience.")
                    .font(.caption)
                    .foregroundStyle(.secondary)
                    .multilineTextAlignment(.center)

                ProgressView()
                    .controlSize(.regular)
            }
            .padding(32)
            .background(.regularMaterial, in: RoundedRectangle(cornerRadius: 20))
            .padding(.horizontal, 40)
        }
    }
}
