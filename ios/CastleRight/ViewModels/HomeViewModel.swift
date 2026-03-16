import Foundation

@Observable
class HomeViewModel {
    var profile: PlayerProfile?
    var games: [Game] = []
    var isLoading = false
    var error: String?

    func loadData(api: APIClient) async {
        isLoading = true
        error = nil
        defer { isLoading = false }

        await fetchData(api: api)
    }

    func refresh(api: APIClient) async {
        error = nil
        await fetchData(api: api)
    }

    private func fetchData(api: APIClient) async {
        do {
            async let profileResult = api.getProfile()
            async let gamesResult = api.listGames()

            let (fetchedProfile, fetchedGames) = try await (profileResult, gamesResult)
            profile = fetchedProfile
            games = fetchedGames
        } catch {
            self.error = error.localizedDescription
        }
    }
}
