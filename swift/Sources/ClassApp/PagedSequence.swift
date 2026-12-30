/// Every item of a paginated list. It fetches a page only when the loop gets to it, and
/// starts over with each new loop.
public struct PagedSequence<Element: Sendable>: AsyncSequence, Sendable {
    typealias Fetch = @Sendable (_ offset: Int) async throws -> (items: [Element], pageInfo: PageInfo)

    let offset: Int
    let pageSize: Int
    let fetch: Fetch

    public func makeAsyncIterator() -> AsyncIterator {
        AsyncIterator(offset: offset, pageSize: pageSize, fetch: fetch)
    }

    public struct AsyncIterator: AsyncIteratorProtocol {
        /// Where the next page starts, or nil after the last one.
        private var offset: Int?
        private let pageSize: Int
        private let fetch: Fetch
        private var items: [Element] = []
        private var index = 0

        init(offset: Int, pageSize: Int, fetch: @escaping Fetch) {
            self.offset = offset
            self.pageSize = pageSize
            self.fetch = fetch
        }

        public mutating func next() async throws -> Element? {
            if index == items.count {
                guard let start = offset else { return nil }
                offset = nil  // an error ends the sequence
                let page = try await fetch(start)
                items = page.items
                index = 0
                guard !items.isEmpty else { return nil }
                if page.pageInfo.hasNextPage { offset = start + pageSize }
            }
            defer { index += 1 }
            return items[index]
        }
    }
}
