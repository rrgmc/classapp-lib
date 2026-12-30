package com.rrgmc.classapp

import kotlinx.serialization.Serializable

// Typed models for the data models in docs/API.md §7. GraphQL connection wrappers
// ({ nodes { ... } }) are flattened by the client methods. Timestamps are kept
// as the ISO-8601 strings the server returns.

@Serializable
public data class Picture(val id: Long = 0, val uri: String? = null, val key: String? = null)

/** A school or other institution on ClassApp. */
@Serializable
public data class Organization(val id: Long = 0, val fullname: String = "")

/** A participant in the platform, such as a student or a staff member. */
@Serializable
public data class Entity(
    val id: Long = 0,
    val fullname: String = "",
    val disabled: Boolean = false,
    val picture: Picture? = null,
)

/** A ClassApp login account. */
@Serializable
public data class User(val id: Long = 0, val fullname: String = "")

/** The recipient side of a message. */
@Serializable
public data class ToEntity(val id: Long = 0, val fullname: String = "", val status: Int = 0)

/** A message label of an organization. [color] is bare hex, without `#`. */
@Serializable
public data class Label(val id: Long = 0, val title: String = "", val color: String? = null)

/** An entity linked to the logged-in user. [id] is the `entityId` of the message operations. */
@Serializable
public data class ViewerEntity(
    val id: Long = 0,
    val fullname: String = "",
    val type: String? = null,
    val disabled: Boolean = false,
    val organization: Organization? = null,
)

/** The logged-in user. */
@Serializable
public data class Viewer(
    val id: Long,
    val fullname: String,
    val email: String?,
    val phone: String?,
    val language: String?,
    val created: String?,
    val entities: List<ViewerEntity>,
)

/** A message as listed in an inbox. Its full contents are a [MessageDetail]. */
@Serializable
public data class Message(
    val id: Long = 0,
    val summary: String = "",
    val statusText: String? = null,
    val status: Int = 0,
    val type: String? = null,
    val created: String? = null,
    val sentAt: String? = null,
    val pin: Boolean = false,
    val public: Boolean = false,
    val recipientsCount: Int = 0,
    val imagesCount: Int = 0,
    val videosCount: Int = 0,
    val audiosCount: Int = 0,
    val filesCount: Int = 0,
    // The fields below are undocumented (docs/API.md §10.2). They keep their
    // defaults when the client fell back to the documented query.
    /**
     * Not the user's read state, despite its name: like [statusText] and [status]
     * it is shared by every guardian of a student. Use
     * [ClassAppClient.unreadMessageIds] instead.
     */
    @Serializable(with = LenientBooleanSerializer::class)
    val unread: Boolean? = null,
    val surveysCount: Int = 0,
    val chargesCount: Int = 0,
    val reportsCount: Int = 0,
    val formsCount: Int = 0,
    val commitmentsCount: Int = 0,
    val entity: Entity? = null,
    val user: User? = null,
    /** One recipient only: for multi-recipient messages it is not necessarily the viewer's entity. */
    val toEntity: ToEntity? = null,
    val label: Label? = null,
)

@Serializable
public data class PageInfo(val hasPreviousPage: Boolean = false, val hasNextPage: Boolean = false)

/** A file, image, video or audio attached to a message. */
@Serializable
public data class Media(
    val id: Long = 0,
    /** FILE, IMAGE, VIDEO or AUDIO. */
    val type: String? = null,
    /** The file; for images, a low-resolution rendition: use [displayUri] instead. */
    val uri: String? = null,
    /** The 1280px-wide rendition of an image, as the web app shows it (docs/API.md §10.4). */
    val original: String? = null,
    val filename: String? = null,
    val key: String? = null,
    val size: Long = 0,
    val thumbnail: String? = null,
    val width: Int = 0,
    val height: Int = 0,
) {
    /** What to show and to open: the wider rendition of an image, or the file itself. */
    val displayUri: String? get() = original?.takeIf { type == "IMAGE" && it.isNotBlank() } ?: uri
}

/** A recipient group that a message was sent to. */
@Serializable
public data class Tag(val id: Long = 0, val name: String = "")

/** One answered field of a [Report]. */
@Serializable
public data class ReportResult(
    val reportFieldId: Long = 0,
    /** The recipient the answer belongs to; null when it is the same for everyone. */
    val entityId: Long? = null,
    val name: String = "",
    /** TEXT, SELECT, CHECK, … */
    val type: String? = null,
    /** The answers: one for a text field, any number for SELECT and CHECK. */
    @Serializable(with = ReportValueSerializer::class)
    val value: List<String> = emptyList(),
) {
    /** [value] as display text, joined with ", ". */
    val displayValue: String get() = value.joinToString(", ")
}

/** A report (field/value card) attached to a message; see docs/API.md §5.4.1. */
@Serializable
public data class Report(val id: Long, val name: String, val results: List<ReportResult>)

@Serializable
public data class PollOption(val id: Long = 0, val value: String = "")

/** A poll attached to a message, as one inbox sees it; see docs/API.md §5.4.2. */
@Serializable
public data class Poll(
    val id: Long,
    /** The question. */
    val name: String,
    /** The answers to choose from, sorted by id. */
    val options: List<PollOption>,
    /** How many options one entity may choose in total. */
    val maxChoices: Int,
    /** The sender's wall-clock time marked as UTC: show it without converting. */
    val deadline: String?,
    val expired: Boolean,
    val deleted: Boolean,
    /** Ids of the options this inbox already chose. An answer is final. */
    val chosen: List<Long>,
) {
    /** Whether the poll still takes answers. */
    val open: Boolean get() = !expired && !deleted

    /** How many more options can be chosen now. */
    val remaining: Int get() = if (open) (maxChoices - chosen.size).coerceAtLeast(0) else 0

    public fun canChoose(optionId: Long): Boolean = remaining > 0 && optionId !in chosen
}

/** The full contents of a single message. */
@Serializable
public data class MessageDetail(
    val id: Long,
    val subject: String?,
    val content: String?,
    /** Server-rendered HTML body, what the official app shows; may be set when [content] is empty. */
    val rendered: String? = null,
    val summary: String,
    val statusText: String?,
    val pin: Boolean = false,
    val public: Boolean = false,
    val recipientsCount: Int,
    val created: String?,
    val sentAt: String?,
    val entity: Entity?,
    val user: User?,
    /** One recipient only: for multi-recipient messages it is not necessarily the viewer's entity. */
    val toEntity: ToEntity?,
    val label: Label?,
    val tags: List<Tag>,
    val medias: List<Media>,
    val reports: List<Report> = emptyList(),
) {
    /**
     * The body to show: [rendered], or [content] without it. Both are empty for a
     * message that carries only a report: show [reports] then.
     */
    val body: String get() = rendered?.takeIf { it.isNotEmpty() } ?: content.orEmpty()
}

/** A photo or video of a [Moment]. */
@Serializable
public data class MomentMedia(
    val id: Long = 0,
    /** For example "image/jpeg" or "video/mp4". */
    val mimetype: String? = null,
    /** The file; for photos, a low-resolution rendition: use [displayUri] instead. */
    val uri: String? = null,
    /** The 1280px-wide rendition of a photo, as the web app shows it (docs/API.md §10.4). */
    val original: String? = null,
    val thumbnail: String? = null,
    val origName: String? = null,
    val width: Int = 0,
    val height: Int = 0,
) {
    val isVideo: Boolean get() = mimetype?.startsWith("video/") == true

    /** What to show and to open: the wider rendition of a photo, or the video itself. */
    val displayUri: String? get() = original?.takeIf { !isVideo && it.isNotBlank() } ?: uri
}

/** A post of the school's photo and video feed; see docs/API.md §5.6. */
@Serializable
public data class Moment(
    val id: Long,
    val created: String?,
    /** Caption; may be HTML. */
    val content: String?,
    /** The author. */
    val entity: Entity?,
    /** Whether the inbox entity liked it. */
    val liked: Boolean,
    val likes: Int,
    val medias: List<MomentMedia>,
)

/** A single page of the moments feed. */
@Serializable
public data class MomentsPage(val moments: List<Moment>, val pageInfo: PageInfo)

/** A single page of a message listing. */
@Serializable
public data class MessagesPage(val messages: List<Message>, val pageInfo: PageInfo)

/** Restricts a message listing to a folder. */
public enum class MessageFolder(internal val wire: String) {
    /** What the logged-in user has not read. */
    UNREAD("UNREAD_BY_NTF"),

    /** What the logged-in user has read. */
    READ("READ"),
    SENT("SENT"),
    RECEIVED("RECEIVED"),

    /** The archived messages, which a listing without a folder leaves out. */
    ARCHIVED("ARCHIVE"),
    DELETED("DELETED"),
}

/**
 * The status applied with [ClassAppClient.setMessagesStatus]. [ARCHIVED] and
 * [UNARCHIVED] have not been verified against the live server.
 */
public enum class MessageStatus { READ, UNREAD, DELETED, ARCHIVED, UNARCHIVED }

/** Identifies a user for the login flow. Exactly one of [email] and [phone] is set. */
public data class Contact @JvmOverloads constructor(val email: String? = null, val phone: String? = null) {
    init {
        require((email == null) != (phone == null)) { "exactly one of email or phone is required" }
        require(address.isNotBlank()) { "email or phone is empty" }
    }

    /** The single contact value, used as the address bound to a one-time code. */
    val address: String get() = email ?: phone.orEmpty()

    public companion object {
        /** Treats input containing '@' as an email, anything else as a phone. */
        @JvmStatic
        public fun parse(input: String): Contact {
            val s = input.trim()
            return if ('@' in s) Contact(email = s) else Contact(phone = s)
        }
    }
}

/** How a contact is expected to log in. */
public data class AuthMethod(
    /** "password", or a method that uses a one-time code. */
    val method: String,
    /** The contact has no account yet. */
    val isNewUser: Boolean,
)

/** Outcome of a login step. [token] is null while [requiresOtp]. */
public data class AuthResult(
    val token: String?,
    val refreshToken: String?,
    val requiresOtp: Boolean,
    val userId: Long,
)
