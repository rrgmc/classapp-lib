package com.rrgmc.classapp

import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.flow
import kotlinx.coroutines.suspendCancellableCoroutine
import kotlinx.coroutines.withContext
import kotlinx.serialization.KSerializer
import kotlinx.serialization.Serializable
import kotlinx.serialization.SerializationException
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonObjectBuilder
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.buildJsonArray
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put
import kotlinx.serialization.json.putJsonArray
import kotlinx.serialization.json.putJsonObject
import okhttp3.Call
import okhttp3.Callback
import okhttp3.HttpUrl.Companion.toHttpUrl
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import okhttp3.Response
import java.io.IOException
import java.util.concurrent.TimeUnit
import kotlin.coroutines.resume
import kotlin.coroutines.resumeWithException

/** A GraphQL document together with the name it declares. */
internal class Operation(val name: String, val document: String)

/**
 * Client for the GraphQL endpoint of the ClassApp web app, which docs/API.md of
 * this repository describes. It is safe for concurrent use.
 *
 * [token] is the bearer access token. Only the login calls work without one, and
 * they never send it.
 *
 * Every method raises a [ClassAppException] when it fails. Java code can use
 * [BlockingClassAppClient] instead.
 */
public class ClassAppClient @JvmOverloads constructor(
    private val token: String? = null,
    private val httpClient: OkHttpClient = defaultHttpClient,
    private val endpoint: String = DEFAULT_ENDPOINT,
    private val clientId: String = DEFAULT_CLIENT_ID,
    private val locale: String = DEFAULT_LOCALE,
    /** Minutes from UTC. */
    private val tzOffset: Int = DEFAULT_TZ_OFFSET,
    private val userAgent: String = DEFAULT_USER_AGENT,
) {
    init {
        require(token == null || token.isNotEmpty()) { "token is empty" }
    }

    /** Returns a client with the same configuration, authenticated with [token]. */
    public fun withToken(token: String): ClassAppClient =
        ClassAppClient(token, httpClient, endpoint, clientId, locale, tzOffset, userAgent)

    private val requestUrl = endpoint.toHttpUrl().newBuilder()
        .addQueryParameter("client_id", clientId)
        .addQueryParameter("tz_offset", tzOffset.toString())
        .addQueryParameter("locale", locale)
        .build()

    /** Whether the server still accepts the undocumented fields of [messagesPage]. */
    @Volatile
    private var richMessages = true

    /**
     * Runs a GraphQL operation and decodes its `data` with [serializer]. The
     * `errors` envelope is decoded before the HTTP status is checked, because
     * ClassApp reports GraphQL errors with non-200 statuses.
     *
     * The login calls pass a null [token]: they never carry it.
     */
    private suspend fun <T> execute(
        operation: Operation,
        variables: JsonObject,
        serializer: KSerializer<T>,
        token: String? = this.token,
    ): T {
        // Raise the exception outside withContext: in debug mode it would throw a
        // copy whose cause is the original exception instead of the IOException.
        val result = withContext(Dispatchers.IO) { runCatching { request(operation, variables, serializer, token) } }
        return result.getOrThrow()
    }

    private suspend fun <T> request(
        operation: Operation,
        variables: JsonObject,
        serializer: KSerializer<T>,
        token: String?,
    ): T {
        val body = buildJsonObject {
            put("operationName", operation.name)
            put("query", operation.document)
            put("variables", variables)
        }.toString()
        val request = Request.Builder()
            .url(requestUrl)
            .post(body.toByteArray().toRequestBody(JSON_MEDIA))
            .header("Accept", "*/*")
            .header("User-Agent", userAgent)
        if (token != null) request.header("Authorization", "Bearer $token")

        val (status, text) = try {
            httpClient.newCall(request.build()).await()
        } catch (e: IOException) {
            throw ClassAppException("request failed: ${e.message}", e)
        }

        var invalid: SerializationException? = null
        val envelope = try {
            json.decodeFromString(Envelope.serializer(), text)
        } catch (e: SerializationException) {
            invalid = e
            Envelope()
        }
        when {
            status == 401 && token != null -> throw UnauthorizedException(envelope.errors, status)
            envelope.errors.isNotEmpty() -> throw GraphQLException(envelope.errors, status)
            status != 200 -> throw HttpStatusException(status)
            invalid != null -> throw InvalidResponseException("response is not JSON", invalid)
            envelope.data == null -> throw InvalidResponseException("response has no data")
        }
        return try {
            json.decodeFromJsonElement(serializer, envelope.data)
        } catch (e: IllegalArgumentException) { // includes SerializationException
            throw DecodeException("decode response: ${e.message}", e)
        }
    }

    /** Runs a mutation whose result carries nothing of use. */
    private suspend fun run(operation: Operation, variables: JsonObject) {
        execute(operation, variables, JsonElement.serializer())
    }

    /**
     * Whether the server rejected an optional form of a query (undocumented
     * fields, an unknown shape), so that the documented one is worth a try. Any
     * other failure says nothing about the query.
     */
    private fun ClassAppException.rejectsQuery(): Boolean =
        this is DecodeException || (this is GraphQLException && this !is UnauthorizedException)

    // --- Viewer -------------------------------------------------------------

    @Serializable
    private data class Nodes<T>(val nodes: List<T> = emptyList())

    @Serializable
    private data class ViewerData(val viewer: Node) {
        @Serializable
        data class Node(
            val id: Long = 0,
            val fullname: String = "",
            val email: String? = null,
            val phone: String? = null,
            val language: String? = null,
            val created: String? = null,
            val entities: Nodes<ViewerEntity> = Nodes(),
        )
    }

    /** Returns the logged-in user and the entities (inboxes) linked to it. */
    public suspend fun viewer(): Viewer {
        val v = execute(Operations.VIEWER, JsonObject(emptyMap()), ViewerData.serializer()).viewer
        return Viewer(v.id, v.fullname, v.email, v.phone, v.language, v.created, v.entities.nodes)
    }

    @Serializable
    private data class LabelsData(val node: Node? = null) {
        @Serializable
        data class Node(val organization: Organization? = null)

        @Serializable
        data class Organization(val labels: Nodes<Label> = Nodes())
    }

    /** Returns the labels configured by the organization of [entityId]. */
    public suspend fun labels(entityId: Long): List<Label> {
        requireEntity(entityId)
        val vars = buildJsonObject {
            put("entityId", entityId)
            put("limit", 100)
        }
        val node = execute(Operations.ENTITY_LABELS, vars, LabelsData.serializer()).node
            ?: throw NotFoundException("entity $entityId not found")
        return node.organization?.labels?.nodes.orEmpty()
    }

    // --- Messages -----------------------------------------------------------

    @Serializable
    private data class MessagesData(val node: Node? = null) {
        @Serializable
        data class Node(val messages: Connection = Connection())

        @Serializable
        data class Connection(val nodes: List<Message> = emptyList(), val pageInfo: PageInfo = PageInfo())
    }

    /**
     * Fetches one page of the inbox of [entityId], optionally restricted to a
     * [folder], a [search] text, any of [labelIds], or [recipientIds].
     *
     * It first asks for undocumented fields that the official app uses. If the
     * server rejects them, this client asks for the documented ones from then on.
     */
    @JvmOverloads
    public suspend fun messagesPage(
        entityId: Long,
        limit: Int = 25,
        offset: Int = 0,
        folder: MessageFolder? = null,
        search: String = "",
        labelIds: List<Long> = emptyList(),
        recipientIds: List<Long>? = null,
    ): MessagesPage {
        requireEntity(entityId)
        requirePage(limit, offset)
        val vars = buildJsonObject {
            put("entityId", entityId)
            put("limit", limit)
            put("offset", offset)
            put("labelIds", ids(labelIds))
            put("search", search)
            if (folder != null) put("folder", folder.wire)
            if (recipientIds != null) put("recipientIds", ids(recipientIds))
        }
        if (richMessages) {
            try {
                return messagesPage(Operations.ENTITY_MESSAGES_RICH, entityId, vars)
            } catch (e: ClassAppException) {
                if (!e.rejectsQuery()) throw e
                richMessages = false
            }
        }
        return messagesPage(Operations.ENTITY_MESSAGES, entityId, vars)
    }

    private suspend fun messagesPage(operation: Operation, entityId: Long, vars: JsonObject): MessagesPage {
        val messages = execute(operation, vars, MessagesData.serializer()).node?.messages
            ?: throw NotFoundException("entity $entityId not found")
        return MessagesPage(messages.nodes, messages.pageInfo)
    }

    /**
     * Returns every message from [offset] on, fetching pages of [pageSize] as they
     * are collected. The other arguments are those of [messagesPage].
     */
    @JvmOverloads
    public fun messages(
        entityId: Long,
        pageSize: Int = 25,
        offset: Int = 0,
        folder: MessageFolder? = null,
        search: String = "",
        labelIds: List<Long> = emptyList(),
        recipientIds: List<Long>? = null,
    ): Flow<Message> = paginate(offset, pageSize) { next ->
        val page = messagesPage(entityId, pageSize, next, folder, search, labelIds, recipientIds)
        page.messages to page.pageInfo
    }

    /**
     * Fetches up to [max] messages from [offset] on, following the pages. The
     * [MessagesPage.pageInfo] of the result is that of the last page read.
     */
    @JvmOverloads
    public suspend fun recentMessages(
        entityId: Long,
        max: Int,
        pageSize: Int = 50,
        offset: Int = 0,
        folder: MessageFolder? = null,
    ): MessagesPage {
        requireEntity(entityId)
        requirePage(pageSize, offset)
        val out = mutableListOf<Message>()
        var next = offset
        var info = PageInfo()
        while (out.size < max) {
            val limit = minOf(pageSize, max - out.size)
            val page = messagesPage(entityId, limit, next, folder)
            out += page.messages
            info = page.pageInfo
            if (!info.hasNextPage || page.messages.isEmpty()) break
            next += limit
        }
        return MessagesPage(out, info)
    }

    /**
     * Ids of the messages of the inbox [entityId] that the logged-in user has not
     * read. This is the only reliable read state: [Message.statusText],
     * [Message.status] and [Message.unread] are shared by every guardian of a
     * student. [max] limits how many are looked up.
     */
    @JvmOverloads
    public suspend fun unreadMessageIds(entityId: Long, max: Int = Int.MAX_VALUE): Set<Long> =
        recentMessages(entityId, max, folder = MessageFolder.UNREAD).messages.mapTo(LinkedHashSet()) { it.id }

    // --- Message detail -----------------------------------------------------

    @Serializable
    private data class MessageData(val node: Node? = null) {
        @Serializable
        data class Node(
            val id: Long = 0,
            val subject: String? = null,
            val content: String? = null,
            val rendered: String? = null,
            val summary: String = "",
            val statusText: String? = null,
            val pin: Boolean = false,
            val public: Boolean = false,
            val recipientsCount: Int = 0,
            val created: String? = null,
            val sentAt: String? = null,
            val entity: Entity? = null,
            val user: User? = null,
            val toEntity: ToEntity? = null,
            val label: Label? = null,
            val tags: Nodes<Tag> = Nodes(),
            val medias: Nodes<Media> = Nodes(),
            val reports: Nodes<ReportNode> = Nodes(),
        ) {
            fun detail(inboxId: Long) = MessageDetail(
                id, subject, content, rendered, summary, statusText, pin, public, recipientsCount, created, sentAt,
                entity, user, toEntity, label, tags.nodes, medias.nodes,
                reports.nodes.map { Report(it.id, it.name, it.results.nodes.forInbox(inboxId)) },
            )
        }

        @Serializable
        data class ReportNode(val id: Long = 0, val name: String = "", val results: Nodes<ReportResult> = Nodes())
    }

    @Serializable
    private data class EntityMessageData(val node: Node? = null) {
        @Serializable
        data class Node(val message: MessageData.Node? = null)
    }

    /**
     * Fetches the full contents of message [id].
     *
     * With the inbox [entityId] it reads the message as the web app does for a
     * recipient, with the rendered body and the reports, and falls back to the
     * plain query when that is rejected. The reports then hold only the answers of
     * that entity and the shared ones, if there are any.
     */
    @JvmOverloads
    public suspend fun message(id: Long, entityId: Long = 0): MessageDetail {
        if (entityId != 0L) {
            val vars = buildJsonObject {
                put("entityId", entityId)
                put("id", id)
            }
            try {
                val node = execute(Operations.ENTITY_MESSAGE, vars, EntityMessageData.serializer()).node?.message
                if (node != null) return node.detail(entityId)
            } catch (e: ClassAppException) {
                if (!e.rejectsQuery()) throw e
            }
        }
        val node = execute(Operations.MESSAGE, buildJsonObject { put("id", id) }, MessageData.serializer()).node
            ?: throw NotFoundException("message $id not found")
        return node.detail(entityId)
    }

    // --- Status -------------------------------------------------------------

    /**
     * Applies [status] to the messages [ids] in the inbox of [entityId]. Nothing is
     * sent when [ids] is empty.
     *
     * One request carries at most [batchSize] ids, as in the web app. The requests
     * are not a transaction: when one fails, the earlier ones stay applied.
     */
    @JvmOverloads
    public suspend fun setMessagesStatus(
        entityId: Long,
        ids: Collection<Long>,
        status: MessageStatus,
        batchSize: Int = 50,
    ) {
        if (ids.isEmpty()) return
        requireEntity(entityId)
        // The two mutations do not overlap (docs/API.md §5.5): the first rejects
        // READ and UNREAD, and the second has no DELETED.
        val wire = if (status == MessageStatus.UNREAD) "AS_UNREAD" else status.name
        for (batch in ids.chunked(batchSize)) {
            val vars = buildJsonObject {
                putJsonObject("input") {
                    put("entityId", entityId)
                    put("messagesId", ids(batch))
                    put("status", wire)
                    if (status != MessageStatus.DELETED) {
                        put("deleteNotification", true)
                        put("legacyMode", false)
                    }
                }
            }
            if (status == MessageStatus.DELETED) {
                run(Operations.CREATE_MESSAGE_STATUS_IN_BATCH, vars)
            } else {
                run(Operations.UPDATE_RECIPIENT_IN_BATCH, vars)
            }
        }
    }

    // --- Polls --------------------------------------------------------------

    @Serializable
    private data class SurveysData(val node: Node? = null) {
        @Serializable
        data class Node(val message: Message? = null)

        @Serializable
        data class Message(val surveys: Nodes<Survey> = Nodes())

        @Serializable
        data class Result(val entityId: Long? = null, val surveyOptionId: Long = 0)

        @Serializable
        data class Survey(
            val id: Long = 0,
            val name: String = "",
            @Serializable(with = LenientBooleanSerializer::class)
            val expired: Boolean? = null,
            val dateLimit: String? = null,
            val optionNumber: Int = 1,
            @Serializable(with = LenientBooleanSerializer::class)
            val deleted: Boolean? = null,
            val summary: Nodes<PollOption> = Nodes(),
            val results: Nodes<Result> = Nodes(),
        ) {
            fun poll(inboxId: Long) = Poll(
                id, name,
                options = summary.nodes.sortedBy { it.id },
                maxChoices = optionNumber,
                deadline = dateLimit,
                expired = expired == true,
                deleted = deleted == true,
                chosen = results.nodes.filter { it.entityId == null || it.entityId == inboxId }
                    .map { it.surveyOptionId },
            )
        }
    }

    /**
     * Fetches the polls of message [messageId] as the inbox [entityId] sees them.
     * Only closed polls have been seen on the live server.
     */
    public suspend fun polls(messageId: Long, entityId: Long): List<Poll> {
        requireEntity(entityId)
        val vars = buildJsonObject {
            put("entityId", entityId)
            put("messageId", messageId)
        }
        val message = execute(Operations.ENTITY_MESSAGE_SURVEYS, vars, SurveysData.serializer()).node?.message
            ?: throw NotFoundException("message $messageId not found")
        return message.surveys.nodes.map { it.poll(entityId) }
    }

    /**
     * Answers poll [pollId] with [optionId] as the inbox [entityId].
     *
     * The answer can't be undone, so ask the user to confirm it first. When this
     * fails, read the [polls] again before sending the answer once more: it may
     * have arrived.
     */
    public suspend fun votePoll(entityId: Long, pollId: Long, optionId: Long) {
        requireEntity(entityId)
        require(pollId != 0L && optionId != 0L) { "poll id and option id are required" }
        val vars = buildJsonObject {
            putJsonObject("input") {
                put("entityId", entityId)
                put("surveyId", pollId)
                put("surveyOptionId", optionId)
            }
        }
        run(Operations.CREATE_SURVEY_RESULT, vars)
    }

    // --- Moments ------------------------------------------------------------

    @Serializable
    private data class MomentsData(val node: Node? = null) {
        @Serializable
        data class Node(val moments: Connection = Connection())

        @Serializable
        data class Connection(val nodes: List<MomentNode> = emptyList(), val pageInfo: PageInfo = PageInfo())

        @Serializable
        data class Reaction(val type: String? = null)

        @Serializable
        data class Count(val totalCount: Int = 0)

        @Serializable
        data class MomentNode(
            val id: Long = 0,
            val created: String? = null,
            val content: String? = null,
            val entity: Entity? = null,
            val reaction: Reaction? = null,
            val reactions: Count = Count(),
            val medias: Nodes<MomentMedia> = Nodes(),
        ) {
            fun moment() = Moment(
                id, created, content, entity,
                liked = !reaction?.type.isNullOrEmpty(),
                likes = reactions.totalCount,
                medias = medias.nodes,
            )
        }
    }

    /**
     * Fetches one page of the moments feed of [entityId], newest first. [search]
     * filters by hashtag. Unlike the web app, this does not mark them read.
     */
    @JvmOverloads
    public suspend fun momentsPage(
        entityId: Long,
        limit: Int = 20,
        offset: Int = 0,
        search: String = "",
    ): MomentsPage {
        requireEntity(entityId)
        requirePage(limit, offset)
        val vars = buildJsonObject {
            put("entityId", entityId)
            put("limit", limit)
            put("offset", offset)
            put("search", search)
            putJsonArray("orderBy") {
                add(
                    buildJsonObject {
                        put("column", "CREATED")
                        put("direction", "DESC")
                    },
                )
            }
        }
        val moments = execute(Operations.ENTITY_MOMENTS, vars, MomentsData.serializer()).node?.moments
            ?: throw NotFoundException("entity $entityId not found")
        return MomentsPage(moments.nodes.map { it.moment() }, moments.pageInfo)
    }

    /** Returns every moment from [offset] on, fetching pages of [pageSize] as they are collected. */
    @JvmOverloads
    public fun moments(entityId: Long, pageSize: Int = 20, offset: Int = 0, search: String = ""): Flow<Moment> =
        paginate(offset, pageSize) { next ->
            val page = momentsPage(entityId, pageSize, next, search)
            page.moments to page.pageInfo
        }

    /**
     * Likes moment [momentId] as [entityId], or takes the like back. This has not
     * been verified against the live server.
     */
    public suspend fun setMomentLiked(entityId: Long, momentId: Long, liked: Boolean) {
        requireEntity(entityId)
        require(momentId != 0L) { "moment id is required" }
        val vars = buildJsonObject {
            putJsonObject("input") {
                put("messageId", momentId)
                put("entityId", entityId)
                if (liked) put("type", "LIKE")
            }
        }
        run(if (liked) Operations.CREATE_REACTION else Operations.DELETE_REACTION, vars)
    }

    // --- Authentication -----------------------------------------------------

    @Serializable
    private data class AuthMethodData(val getAuthenticationMethod: Payload) {
        @Serializable
        data class Payload(val authenticationMethod: String = "", val isNewUser: Boolean = false)
    }

    @Serializable
    private data class AuthUser(val id: Long = 0, val oauthProvider: OAuth? = null) {
        @Serializable
        data class OAuth(val accessToken: String? = null, val refreshToken: String? = null)

        fun result(requiresOtp: Boolean): AuthResult {
            // The token of a login that still needs a code is not usable yet.
            val token = oauthProvider?.accessToken?.takeIf { !requiresOtp && it.isNotEmpty() }
            if (!requiresOtp && token == null) throw DecodeException("login returned no access token")
            return AuthResult(token, oauthProvider?.refreshToken, requiresOtp, id)
        }
    }

    @Serializable
    private data class PasswordData(val passwordAuthenticate: Payload) {
        @Serializable
        data class Payload(val requiresOtp: Boolean = false, val user: AuthUser = AuthUser())
    }

    @Serializable
    private data class CodeData(val codeAuthenticate: Payload) {
        @Serializable
        data class Payload(val user: AuthUser = AuthUser())
    }

    /** Reports how [contact] is expected to log in. Optional. */
    public suspend fun authenticationMethod(contact: Contact): AuthMethod {
        val vars = buildJsonObject { put(contact) }
        val data = execute(Operations.GET_AUTHENTICATION_METHOD, vars, AuthMethodData.serializer(), token = null)
        return data.getAuthenticationMethod.let { AuthMethod(it.authenticationMethod, it.isNewUser) }
    }

    /**
     * Logs in [contact] with [password]. When the result has
     * [AuthResult.requiresOtp], call [sendCode] and then [loginWithCode].
     */
    public suspend fun loginWithPassword(contact: Contact, password: String): AuthResult {
        require(password.isNotEmpty()) { "password is required" }
        val vars = buildJsonObject {
            putJsonObject("input") {
                put(contact)
                put("password", password)
            }
        }
        val data = execute(Operations.PASSWORD_AUTHENTICATE, vars, PasswordData.serializer(), token = null)
            .passwordAuthenticate
        return data.user.result(data.requiresOtp)
    }

    /** Requests a one-time login code for [contact], by email or SMS. */
    public suspend fun sendCode(contact: Contact) {
        execute(Operations.SEND_CODE, buildJsonObject { put(contact) }, JsonElement.serializer(), token = null)
    }

    /** Completes a login with the code received after [sendCode]. */
    public suspend fun loginWithCode(contact: Contact, code: String): AuthResult {
        require(code.isNotEmpty()) { "code is required" }
        val vars = buildJsonObject {
            putJsonObject("input") {
                put("code", code)
                put("address", contact.address)
            }
        }
        return execute(Operations.CODE_AUTHENTICATE, vars, CodeData.serializer(), token = null)
            .codeAuthenticate.user.result(false)
    }

    @Serializable
    private data class Envelope(val data: JsonElement? = null, val errors: List<GraphQLError> = emptyList())

    public companion object {
        public const val DEFAULT_ENDPOINT: String = "https://web.classapp.com.br/graphql"
        public const val WEB_APP_URL: String = "https://classapp.com.br"
        public const val DEFAULT_CLIENT_ID: String = "ZmYyYWM3M2JmYjkxY2IwZWJhNzlhZjcw"
        public const val DEFAULT_LOCALE: String = "pt"
        public const val DEFAULT_USER_AGENT: String = "classapp-lib-kotlin"

        /** Minutes; -180 == UTC-3 (America/Sao_Paulo), as sent by the web client. */
        public const val DEFAULT_TZ_OFFSET: Int = -180

        private val JSON_MEDIA = "application/json".toMediaType()

        /** The page of a message in the ClassApp web app, as seen from inbox [entityId]. */
        @JvmStatic
        public fun messageWebUrl(entityId: Long, messageId: Long): String =
            "$WEB_APP_URL/entities/$entityId/messages/$messageId"

        /** The moments feed of inbox [entityId] in the ClassApp web app. */
        @JvmStatic
        public fun momentsWebUrl(entityId: Long): String = "$WEB_APP_URL/entities/$entityId/moments"

        private val json = Json {
            ignoreUnknownKeys = true
            coerceInputValues = true
            explicitNulls = false
        }

        /** The HTTP client used by default: each call may take 30 seconds. */
        @JvmStatic
        public val defaultHttpClient: OkHttpClient by lazy {
            OkHttpClient.Builder().callTimeout(30, TimeUnit.SECONDS).build()
        }
    }
}

private fun requireEntity(entityId: Long) = require(entityId != 0L) { "entity id is required" }

private fun requirePage(limit: Int, offset: Int) {
    require(limit > 0) { "the page size must be positive" }
    require(offset >= 0) { "the offset must not be negative" }
}

private fun ids(values: Collection<Long>) = buildJsonArray { values.forEach { add(JsonPrimitive(it)) } }

private fun JsonObjectBuilder.put(contact: Contact) {
    if (contact.email != null) put("email", contact.email) else put("phone", contact.phone)
}

/**
 * A report sent to many recipients can carry one result set per recipient
 * entity: keep those of [inboxId] (plus shared ones, without an entity) when
 * present, otherwise everything.
 */
private fun List<ReportResult>.forInbox(inboxId: Long): List<ReportResult> {
    if (inboxId == 0L || none { it.entityId == inboxId }) return this
    return filter { it.entityId == null || it.entityId == 0L || it.entityId == inboxId }
}

/** Emits the items of every page, until the last page or an empty one. */
private fun <T> paginate(offset: Int, pageSize: Int, fetch: suspend (offset: Int) -> Pair<List<T>, PageInfo>): Flow<T> =
    flow {
        var next = offset
        while (true) {
            val (items, info) = fetch(next)
            items.forEach { emit(it) }
            if (!info.hasNextPage || items.isEmpty()) break
            next += pageSize
        }
    }

/** Runs the call and returns its status and body. Canceling the coroutine cancels the call. */
private suspend fun Call.await(): Pair<Int, String> = suspendCancellableCoroutine { continuation ->
    continuation.invokeOnCancellation { cancel() }
    enqueue(object : Callback {
        override fun onFailure(call: Call, e: IOException) = continuation.resumeWithException(e)

        override fun onResponse(call: Call, response: Response) {
            val result = try {
                response.use { it.code to it.body?.string().orEmpty() }
            } catch (e: IOException) {
                continuation.resumeWithException(e)
                return
            }
            continuation.resume(result)
        }
    })
}
