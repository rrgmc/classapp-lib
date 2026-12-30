import Foundation

// The data models of docs/API.md §7. The client flattens GraphQL connections into plain
// lists. A field that is missing or null keeps its default, except for a wrong type, which
// does not decode. Every model is Codable, so that an app can keep it on the device.

/// The logged-in user.
public struct Viewer: Hashable, Sendable, Codable, Identifiable {
    public var id = 0
    public var fullname = ""
    public var email: String?
    public var phone: String?
    public var language: String?
    public var created: Date?
    /// The entities (inboxes) linked to the user.
    public var entities: [ViewerEntity] = []

    public init(
        id: Int = 0, fullname: String = "", email: String? = nil, phone: String? = nil, language: String? = nil,
        created: Date? = nil, entities: [ViewerEntity] = []
    ) {
        self.id = id
        self.fullname = fullname
        self.email = email
        self.phone = phone
        self.language = language
        self.created = created
        self.entities = entities
    }

    enum CodingKeys: CodingKey { case id, fullname, email, phone, language, created, entities }

    /// Reads everything but the list, whose shape differs between the server and this type.
    private init(fields container: KeyedDecodingContainer<CodingKeys>) throws {
        try container.read(.id, into: &id)
        try container.read(.fullname, into: &fullname)
        try container.read(.email, into: &email)
        try container.read(.phone, into: &phone)
        try container.read(.language, into: &language)
        try container.read(.created, into: &created)
    }

    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        try self.init(fields: container)
        try container.read(.entities, into: &entities)
    }

    /// The user as the server sends it.
    struct Node: Decodable {
        var viewer: Viewer

        init(from decoder: any Decoder) throws {
            let container = try decoder.container(keyedBy: CodingKeys.self)
            viewer = try Viewer(fields: container)
            viewer.entities = try container.nodes(.entities)
        }
    }
}

/// An entity linked to the logged-in user. Its ``id`` is the `entityID` of the other calls.
public struct ViewerEntity: Hashable, Sendable, Codable, Identifiable {
    public var id = 0
    public var fullname = ""
    public var type: String?
    public var disabled = false
    public var organization: Organization?

    public init(
        id: Int = 0, fullname: String = "", type: String? = nil, disabled: Bool = false,
        organization: Organization? = nil
    ) {
        self.id = id
        self.fullname = fullname
        self.type = type
        self.disabled = disabled
        self.organization = organization
    }

    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        try container.read(.id, into: &id)
        try container.read(.fullname, into: &fullname)
        try container.read(.type, into: &type)
        try container.read(.disabled, into: &disabled)
        try container.read(.organization, into: &organization)
    }
}

/// A school or other institution on ClassApp.
public struct Organization: Hashable, Sendable, Codable, Identifiable {
    public var id = 0
    public var fullname = ""

    public init(id: Int = 0, fullname: String = "") {
        self.id = id
        self.fullname = fullname
    }

    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        try container.read(.id, into: &id)
        try container.read(.fullname, into: &fullname)
    }
}

/// A participant in the platform, such as a student or a staff member.
public struct Entity: Hashable, Sendable, Codable, Identifiable {
    public var id = 0
    public var fullname = ""
    public var disabled = false
    public var picture: Picture?

    public init(id: Int = 0, fullname: String = "", disabled: Bool = false, picture: Picture? = nil) {
        self.id = id
        self.fullname = fullname
        self.disabled = disabled
        self.picture = picture
    }

    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        try container.read(.id, into: &id)
        try container.read(.fullname, into: &fullname)
        try container.read(.disabled, into: &disabled)
        try container.read(.picture, into: &picture)
    }
}

/// The picture of an ``Entity``.
public struct Picture: Hashable, Sendable, Codable, Identifiable {
    public var id = 0
    public var uri: String?
    public var key: String?

    public init(id: Int = 0, uri: String? = nil, key: String? = nil) {
        self.id = id
        self.uri = uri
        self.key = key
    }

    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        try container.read(.id, into: &id)
        try container.read(.uri, into: &uri)
        try container.read(.key, into: &key)
    }
}

/// A ClassApp login account.
public struct User: Hashable, Sendable, Codable, Identifiable {
    public var id = 0
    public var fullname = ""

    public init(id: Int = 0, fullname: String = "") {
        self.id = id
        self.fullname = fullname
    }

    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        try container.read(.id, into: &id)
        try container.read(.fullname, into: &fullname)
    }
}

/// The recipient side of a message.
public struct ToEntity: Hashable, Sendable, Codable, Identifiable {
    public var id = 0
    public var fullname = ""
    public var status = 0

    public init(id: Int = 0, fullname: String = "", status: Int = 0) {
        self.id = id
        self.fullname = fullname
        self.status = status
    }

    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        try container.read(.id, into: &id)
        try container.read(.fullname, into: &fullname)
        try container.read(.status, into: &status)
    }
}

/// A message label of an organization. The specification calls it Label, which is also the
/// name of a SwiftUI view.
public struct MessageLabel: Hashable, Sendable, Codable, Identifiable {
    public var id = 0
    public var title = ""
    /// Bare hexadecimal digits without `#`, such as "f03e3e".
    public var color: String?

    public init(id: Int = 0, title: String = "", color: String? = nil) {
        self.id = id
        self.title = title
        self.color = color
    }

    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        try container.read(.id, into: &id)
        try container.read(.title, into: &title)
        try container.read(.color, into: &color)
    }
}

/// A message as listed in an inbox. Its full contents are a ``MessageDetail``.
public struct Message: Hashable, Sendable, Codable, Identifiable {
    public var id = 0
    public var summary = ""
    /// Not the user's read state: see ``unread``.
    public var statusText: String?
    /// Not the user's read state: see ``unread``.
    public var status = 0
    public var type: String?
    public var created: Date?
    public var sentAt: Date?
    public var pin = false
    public var `public` = false
    public var recipientsCount = 0
    public var imagesCount = 0
    public var videosCount = 0
    public var audiosCount = 0
    public var filesCount = 0

    // The fields down to commitmentsCount are undocumented (docs/API.md §10.2). They keep
    // their defaults when the client fell back to the documented query.

    /// Not the user's read state, despite its name: like ``statusText`` and ``status``, it is
    /// shared by every guardian of a student. Use
    /// ``ClassAppClient/unreadMessageIDs(entityID:max:)`` instead.
    public var unread: Bool?
    public var surveysCount = 0
    public var chargesCount = 0
    public var reportsCount = 0
    public var formsCount = 0
    public var commitmentsCount = 0

    /// The sender.
    public var entity: Entity?
    public var user: User?
    /// One recipient only: with several, it is not necessarily the viewer's entity.
    public var toEntity: ToEntity?
    public var label: MessageLabel?

    public init(
        id: Int = 0, summary: String = "", statusText: String? = nil, status: Int = 0, type: String? = nil,
        created: Date? = nil, sentAt: Date? = nil, pin: Bool = false, public: Bool = false, recipientsCount: Int = 0,
        imagesCount: Int = 0, videosCount: Int = 0, audiosCount: Int = 0, filesCount: Int = 0, unread: Bool? = nil,
        surveysCount: Int = 0, chargesCount: Int = 0, reportsCount: Int = 0, formsCount: Int = 0,
        commitmentsCount: Int = 0, entity: Entity? = nil, user: User? = nil, toEntity: ToEntity? = nil,
        label: MessageLabel? = nil
    ) {
        self.id = id
        self.summary = summary
        self.statusText = statusText
        self.status = status
        self.type = type
        self.created = created
        self.sentAt = sentAt
        self.pin = pin
        self.public = `public`
        self.recipientsCount = recipientsCount
        self.imagesCount = imagesCount
        self.videosCount = videosCount
        self.audiosCount = audiosCount
        self.filesCount = filesCount
        self.unread = unread
        self.surveysCount = surveysCount
        self.chargesCount = chargesCount
        self.reportsCount = reportsCount
        self.formsCount = formsCount
        self.commitmentsCount = commitmentsCount
        self.entity = entity
        self.user = user
        self.toEntity = toEntity
        self.label = label
    }

    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        try container.read(.id, into: &id)
        try container.read(.summary, into: &summary)
        try container.read(.statusText, into: &statusText)
        try container.read(.status, into: &status)
        try container.read(.type, into: &type)
        try container.read(.created, into: &created)
        try container.read(.sentAt, into: &sentAt)
        try container.read(.pin, into: &pin)
        try container.read(.public, into: &`public`)
        try container.read(.recipientsCount, into: &recipientsCount)
        try container.read(.imagesCount, into: &imagesCount)
        try container.read(.videosCount, into: &videosCount)
        try container.read(.audiosCount, into: &audiosCount)
        try container.read(.filesCount, into: &filesCount)
        unread = try container.flag(.unread)
        try container.read(.surveysCount, into: &surveysCount)
        try container.read(.chargesCount, into: &chargesCount)
        try container.read(.reportsCount, into: &reportsCount)
        try container.read(.formsCount, into: &formsCount)
        try container.read(.commitmentsCount, into: &commitmentsCount)
        try container.read(.entity, into: &entity)
        try container.read(.user, into: &user)
        try container.read(.toEntity, into: &toEntity)
        try container.read(.label, into: &label)
    }
}

/// The position of a page in its list.
public struct PageInfo: Hashable, Sendable, Codable {
    public var hasPreviousPage = false
    public var hasNextPage = false

    public init(hasPreviousPage: Bool = false, hasNextPage: Bool = false) {
        self.hasPreviousPage = hasPreviousPage
        self.hasNextPage = hasNextPage
    }

    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        try container.read(.hasPreviousPage, into: &hasPreviousPage)
        try container.read(.hasNextPage, into: &hasNextPage)
    }
}

/// A single page of a message listing.
public struct MessagesPage: Hashable, Sendable, Codable {
    public var messages: [Message]
    public var pageInfo: PageInfo

    public init(messages: [Message], pageInfo: PageInfo) {
        self.messages = messages
        self.pageInfo = pageInfo
    }
}

/// Restricts a message listing to a folder.
public enum MessageFolder: String, Hashable, Sendable, Codable, CaseIterable {
    /// What the logged-in user has not read.
    case unread = "UNREAD_BY_NTF"
    /// What the logged-in user has read.
    case read = "READ"
    case sent = "SENT"
    case received = "RECEIVED"
    /// The archived messages, which a listing without a folder leaves out.
    case archived = "ARCHIVE"
    case deleted = "DELETED"
}

/// The status that ``ClassAppClient/setMessagesStatus(entityID:ids:status:batchSize:)`` applies.
/// ``archived`` and ``unarchived`` have not been verified against the real server.
public enum MessageStatus: String, Hashable, Sendable, Codable, CaseIterable {
    case read = "READ"
    case unread = "UNREAD"
    case deleted = "DELETED"
    case archived = "ARCHIVED"
    case unarchived = "UNARCHIVED"
}

/// The full contents of a single message.
public struct MessageDetail: Hashable, Sendable, Codable, Identifiable {
    public var id = 0
    public var subject: String?
    public var content: String?
    /// The HTML body that the server renders and the official app shows. It may be there
    /// when ``content`` is empty.
    public var rendered: String?
    public var summary = ""
    public var statusText: String?
    public var pin = false
    public var `public` = false
    public var recipientsCount = 0
    public var created: Date?
    public var sentAt: Date?
    /// The sender.
    public var entity: Entity?
    public var user: User?
    /// One recipient only: with several, it is not necessarily the viewer's entity.
    public var toEntity: ToEntity?
    public var label: MessageLabel?
    public var tags: [Tag] = []
    public var medias: [Media] = []
    public var reports: [Report] = []

    /// The body to show: ``rendered``, or ``content`` without it. Both are empty for a message
    /// that carries only a report: show ``reports`` then.
    public var body: String {
        if let rendered, !rendered.isEmpty { return rendered }
        return content ?? ""
    }

    public init(
        id: Int = 0, subject: String? = nil, content: String? = nil, rendered: String? = nil, summary: String = "",
        statusText: String? = nil, pin: Bool = false, public: Bool = false, recipientsCount: Int = 0,
        created: Date? = nil, sentAt: Date? = nil, entity: Entity? = nil, user: User? = nil, toEntity: ToEntity? = nil,
        label: MessageLabel? = nil, tags: [Tag] = [], medias: [Media] = [], reports: [Report] = []
    ) {
        self.id = id
        self.subject = subject
        self.content = content
        self.rendered = rendered
        self.summary = summary
        self.statusText = statusText
        self.pin = pin
        self.public = `public`
        self.recipientsCount = recipientsCount
        self.created = created
        self.sentAt = sentAt
        self.entity = entity
        self.user = user
        self.toEntity = toEntity
        self.label = label
        self.tags = tags
        self.medias = medias
        self.reports = reports
    }

    enum CodingKeys: CodingKey {
        case id, subject, content, rendered, summary, statusText, pin, `public`, recipientsCount, created, sentAt
        case entity, user, toEntity, label, tags, medias, reports
    }

    /// Reads everything but the lists, whose shape differs between the server and this type.
    private init(fields container: KeyedDecodingContainer<CodingKeys>) throws {
        try container.read(.id, into: &id)
        try container.read(.subject, into: &subject)
        try container.read(.content, into: &content)
        try container.read(.rendered, into: &rendered)
        try container.read(.summary, into: &summary)
        try container.read(.statusText, into: &statusText)
        try container.read(.pin, into: &pin)
        try container.read(.public, into: &`public`)
        try container.read(.recipientsCount, into: &recipientsCount)
        try container.read(.created, into: &created)
        try container.read(.sentAt, into: &sentAt)
        try container.read(.entity, into: &entity)
        try container.read(.user, into: &user)
        try container.read(.toEntity, into: &toEntity)
        try container.read(.label, into: &label)
    }

    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        try self.init(fields: container)
        try container.read(.tags, into: &tags)
        try container.read(.medias, into: &medias)
        try container.read(.reports, into: &reports)
    }

    /// The message as the server sends it.
    struct Node: Decodable {
        var message: MessageDetail

        init(from decoder: any Decoder) throws {
            let container = try decoder.container(keyedBy: CodingKeys.self)
            message = try MessageDetail(fields: container)
            message.tags = try container.nodes(.tags)
            message.medias = try container.nodes(.medias)
            message.reports = try container.nodes(.reports, of: Report.Node.self).map(\.report)
        }
    }
}

/// A recipient group that a message was sent to.
public struct Tag: Hashable, Sendable, Codable, Identifiable {
    public var id = 0
    public var name = ""

    public init(id: Int = 0, name: String = "") {
        self.id = id
        self.name = name
    }

    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        try container.read(.id, into: &id)
        try container.read(.name, into: &name)
    }
}

/// A file, image, video or audio attached to a message.
public struct Media: Hashable, Sendable, Codable, Identifiable {
    public var id = 0
    /// FILE, IMAGE, VIDEO or AUDIO.
    public var type: String?
    /// The file. For images, it is a low-resolution version: use ``displayURI`` instead.
    public var uri: String?
    /// The 1280px-wide version of an image, as the web app shows it (docs/API.md §10.4).
    public var original: String?
    public var filename: String?
    public var key: String?
    /// The size in bytes.
    public var size = 0
    public var thumbnail: String?
    public var width = 0
    public var height = 0

    /// What to show and to open: the wider version of an image, or the file itself.
    public var displayURI: String? {
        if type == "IMAGE", let original, !original.isEmpty { return original }
        return uri
    }

    public init(
        id: Int = 0, type: String? = nil, uri: String? = nil, original: String? = nil, filename: String? = nil,
        key: String? = nil, size: Int = 0, thumbnail: String? = nil, width: Int = 0, height: Int = 0
    ) {
        self.id = id
        self.type = type
        self.uri = uri
        self.original = original
        self.filename = filename
        self.key = key
        self.size = size
        self.thumbnail = thumbnail
        self.width = width
        self.height = height
    }

    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        try container.read(.id, into: &id)
        try container.read(.type, into: &type)
        try container.read(.uri, into: &uri)
        try container.read(.original, into: &original)
        try container.read(.filename, into: &filename)
        try container.read(.key, into: &key)
        try container.read(.size, into: &size)
        try container.read(.thumbnail, into: &thumbnail)
        try container.read(.width, into: &width)
        try container.read(.height, into: &height)
    }
}

/// A card of fields and values attached to a message; see docs/API.md §5.4.1.
public struct Report: Hashable, Sendable, Codable, Identifiable {
    public var id = 0
    public var name = ""
    public var results: [ReportResult] = []

    public init(id: Int = 0, name: String = "", results: [ReportResult] = []) {
        self.id = id
        self.name = name
        self.results = results
    }

    enum CodingKeys: CodingKey { case id, name, results }

    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        try container.read(.id, into: &id)
        try container.read(.name, into: &name)
        try container.read(.results, into: &results)
    }

    /// The report as the server sends it.
    struct Node: Decodable {
        var report = Report()

        init(from decoder: any Decoder) throws {
            let container = try decoder.container(keyedBy: CodingKeys.self)
            try container.read(.id, into: &report.id)
            try container.read(.name, into: &report.name)
            report.results = try container.nodes(.results)
        }
    }

    /// Keeps the results of one recipient and the shared ones. A report without results for
    /// that recipient keeps all of them.
    mutating func narrow(to entityID: Int) {
        guard results.contains(where: { $0.entityID == entityID }) else { return }
        results.removeAll { ![nil, 0, entityID].contains($0.entityID) }
    }
}

/// One answered field of a ``Report``.
public struct ReportResult: Hashable, Sendable, Codable {
    public var reportFieldID = 0
    /// The recipient that the answer belongs to, or nil when it is the same for everyone.
    public var entityID: Int?
    public var name = ""
    /// TEXT, SELECT, CHECK, …
    public var type: String?
    /// The answers: one for a text field, any number for SELECT and CHECK.
    public var value: [String] = []

    /// ``value`` as display text, joined with ", ".
    public var displayValue: String { value.joined(separator: ", ") }

    public init(
        reportFieldID: Int = 0, entityID: Int? = nil, name: String = "", type: String? = nil, value: [String] = []
    ) {
        self.reportFieldID = reportFieldID
        self.entityID = entityID
        self.name = name
        self.type = type
        self.value = value
    }

    private enum CodingKeys: String, CodingKey {
        case reportFieldID = "reportFieldId"
        case entityID = "entityId"
        case name, type, value
    }

    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        try container.read(.reportFieldID, into: &reportFieldID)
        try container.read(.entityID, into: &entityID)
        try container.read(.name, into: &name)
        try container.read(.type, into: &type)
        value = try container.reportValue(.value)
    }
}

/// A poll attached to a message, as one inbox sees it; see docs/API.md §5.4.2.
public struct Poll: Hashable, Sendable, Codable, Identifiable {
    public var id: Int
    /// The question.
    public var name: String
    /// The answers to choose from, sorted by id.
    public var options: [PollOption]
    /// How many options one entity may choose in total.
    public var maxChoices: Int
    /// The sender's wall-clock time marked as UTC: show it in UTC, without converting it to
    /// the time zone of the device.
    public var deadline: Date?
    public var expired: Bool
    public var deleted: Bool
    /// The ids of the options that this inbox already chose. An answer is final.
    public var chosen: [Int]

    /// Whether the poll still takes answers.
    public var isOpen: Bool { !expired && !deleted }

    /// How many more options can be chosen now.
    public var remaining: Int { isOpen ? max(maxChoices - chosen.count, 0) : 0 }

    /// Whether the option can be chosen now.
    public func canChoose(_ optionID: Int) -> Bool { remaining > 0 && !chosen.contains(optionID) }

    public init(
        id: Int, name: String, options: [PollOption], maxChoices: Int = 1, deadline: Date? = nil, expired: Bool = false,
        deleted: Bool = false, chosen: [Int] = []
    ) {
        self.id = id
        self.name = name
        self.options = options
        self.maxChoices = maxChoices
        self.deadline = deadline
        self.expired = expired
        self.deleted = deleted
        self.chosen = chosen
    }
}

/// An answer that a ``Poll`` offers.
public struct PollOption: Hashable, Sendable, Codable, Identifiable {
    public var id = 0
    public var value = ""

    public init(id: Int = 0, value: String = "") {
        self.id = id
        self.value = value
    }

    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        try container.read(.id, into: &id)
        try container.read(.value, into: &value)
    }
}

/// A post of the school's photo and video feed; see docs/API.md §5.6.
public struct Moment: Hashable, Sendable, Codable, Identifiable {
    public var id: Int
    public var created: Date?
    /// The caption, which may be HTML.
    public var content: String?
    /// The author.
    public var entity: Entity?
    /// Whether the inbox entity liked it.
    public var liked: Bool
    public var likes: Int
    public var medias: [MomentMedia]

    public init(
        id: Int, created: Date? = nil, content: String? = nil, entity: Entity? = nil, liked: Bool = false,
        likes: Int = 0, medias: [MomentMedia] = []
    ) {
        self.id = id
        self.created = created
        self.content = content
        self.entity = entity
        self.liked = liked
        self.likes = likes
        self.medias = medias
    }
}

/// A photo or video of a ``Moment``.
public struct MomentMedia: Hashable, Sendable, Codable, Identifiable {
    public var id = 0
    /// For example "image/jpeg" or "video/mp4".
    public var mimetype: String?
    /// The file. For photos, it is a low-resolution version: use ``displayURI`` instead.
    public var uri: String?
    /// The 1280px-wide version of a photo, as the web app shows it (docs/API.md §10.4).
    public var original: String?
    public var thumbnail: String?
    public var origName: String?
    public var width = 0
    public var height = 0

    public var isVideo: Bool { mimetype?.hasPrefix("video/") == true }

    /// What to show and to open: the wider version of a photo, or the video itself.
    public var displayURI: String? {
        if !isVideo, let original, !original.isEmpty { return original }
        return uri
    }

    public init(
        id: Int = 0, mimetype: String? = nil, uri: String? = nil, original: String? = nil, thumbnail: String? = nil,
        origName: String? = nil, width: Int = 0, height: Int = 0
    ) {
        self.id = id
        self.mimetype = mimetype
        self.uri = uri
        self.original = original
        self.thumbnail = thumbnail
        self.origName = origName
        self.width = width
        self.height = height
    }

    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        try container.read(.id, into: &id)
        try container.read(.mimetype, into: &mimetype)
        try container.read(.uri, into: &uri)
        try container.read(.original, into: &original)
        try container.read(.thumbnail, into: &thumbnail)
        try container.read(.origName, into: &origName)
        try container.read(.width, into: &width)
        try container.read(.height, into: &height)
    }
}

/// A single page of the moments feed.
public struct MomentsPage: Hashable, Sendable, Codable {
    public var moments: [Moment]
    public var pageInfo: PageInfo

    public init(moments: [Moment], pageInfo: PageInfo) {
        self.moments = moments
        self.pageInfo = pageInfo
    }
}
