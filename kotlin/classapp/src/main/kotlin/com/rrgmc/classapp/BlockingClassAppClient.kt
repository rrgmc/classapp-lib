package com.rrgmc.classapp

import kotlinx.coroutines.runBlocking

/**
 * The calls of [ClassAppClient] for code without coroutines, such as Java. Each
 * one blocks the calling thread until it is done, so never use this on the main
 * thread of an Android app. Interrupting the thread cancels the call.
 */
public class BlockingClassAppClient(
    /** The client that does the work. */
    public val client: ClassAppClient,
) {
    /** Creates a client with the default configuration. [token] is null only for the login flow. */
    public constructor(token: String?) : this(ClassAppClient(token))

    /** See [ClassAppClient.viewer]. */
    @Throws(ClassAppException::class)
    public fun viewer(): Viewer = runBlocking { client.viewer() }

    /** See [ClassAppClient.labels]. */
    @Throws(ClassAppException::class)
    public fun labels(entityId: Long): List<Label> = runBlocking { client.labels(entityId) }

    /** See [ClassAppClient.messagesPage]. */
    @JvmOverloads
    @Throws(ClassAppException::class)
    public fun messagesPage(
        entityId: Long,
        limit: Int = 25,
        offset: Int = 0,
        folder: MessageFolder? = null,
        search: String = "",
        labelIds: List<Long> = emptyList(),
        recipientIds: List<Long>? = null,
    ): MessagesPage = runBlocking {
        client.messagesPage(entityId, limit, offset, folder, search, labelIds, recipientIds)
    }

    /** See [ClassAppClient.recentMessages]. */
    @JvmOverloads
    @Throws(ClassAppException::class)
    public fun recentMessages(
        entityId: Long,
        max: Int,
        pageSize: Int = 50,
        offset: Int = 0,
        folder: MessageFolder? = null,
    ): MessagesPage = runBlocking { client.recentMessages(entityId, max, pageSize, offset, folder) }

    /** See [ClassAppClient.unreadMessageIds]. */
    @JvmOverloads
    @Throws(ClassAppException::class)
    public fun unreadMessageIds(entityId: Long, max: Int = Int.MAX_VALUE): Set<Long> =
        runBlocking { client.unreadMessageIds(entityId, max) }

    /** See [ClassAppClient.message]. */
    @JvmOverloads
    @Throws(ClassAppException::class)
    public fun message(id: Long, entityId: Long = 0): MessageDetail = runBlocking { client.message(id, entityId) }

    /** See [ClassAppClient.setMessagesStatus]. */
    @JvmOverloads
    @Throws(ClassAppException::class)
    public fun setMessagesStatus(
        entityId: Long,
        ids: Collection<Long>,
        status: MessageStatus,
        batchSize: Int = 50,
    ): Unit = runBlocking { client.setMessagesStatus(entityId, ids, status, batchSize) }

    /** See [ClassAppClient.polls]. */
    @Throws(ClassAppException::class)
    public fun polls(messageId: Long, entityId: Long): List<Poll> = runBlocking { client.polls(messageId, entityId) }

    /** See [ClassAppClient.votePoll]. */
    @Throws(ClassAppException::class)
    public fun votePoll(entityId: Long, pollId: Long, optionId: Long): Unit =
        runBlocking { client.votePoll(entityId, pollId, optionId) }

    /** See [ClassAppClient.momentsPage]. */
    @JvmOverloads
    @Throws(ClassAppException::class)
    public fun momentsPage(entityId: Long, limit: Int = 20, offset: Int = 0, search: String = ""): MomentsPage =
        runBlocking { client.momentsPage(entityId, limit, offset, search) }

    /** See [ClassAppClient.setMomentLiked]. */
    @Throws(ClassAppException::class)
    public fun setMomentLiked(entityId: Long, momentId: Long, liked: Boolean): Unit =
        runBlocking { client.setMomentLiked(entityId, momentId, liked) }

    /** See [ClassAppClient.authenticationMethod]. */
    @Throws(ClassAppException::class)
    public fun authenticationMethod(contact: Contact): AuthMethod = runBlocking { client.authenticationMethod(contact) }

    /** See [ClassAppClient.loginWithPassword]. */
    @Throws(ClassAppException::class)
    public fun loginWithPassword(contact: Contact, password: String): AuthResult =
        runBlocking { client.loginWithPassword(contact, password) }

    /** See [ClassAppClient.sendCode]. */
    @Throws(ClassAppException::class)
    public fun sendCode(contact: Contact): Unit = runBlocking { client.sendCode(contact) }

    /** See [ClassAppClient.loginWithCode]. */
    @Throws(ClassAppException::class)
    public fun loginWithCode(contact: Contact, code: String): AuthResult =
        runBlocking { client.loginWithCode(contact, code) }
}
