import SwiftUI

struct ContentView: View {
    @Environment(APIClient.self) private var apiClient

    var body: some View {
        TabView {
            Tab("Play", systemImage: "gamecontroller") {
                NavigationStack {
                    HomeView()
                }
            }

            Tab("Coach", systemImage: "bubble.left.and.bubble.right") {
                NavigationStack {
                    CoachChatView()
                }
            }

            Tab("Profile", systemImage: "person") {
                NavigationStack {
                    ProfileView()
                }
            }
        }
    }
}
