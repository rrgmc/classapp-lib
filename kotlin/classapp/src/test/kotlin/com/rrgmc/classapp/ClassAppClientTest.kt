package com.rrgmc.classapp

import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.cancelAndJoin
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.toList
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.test.runTest
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import okhttp3.OkHttpClient
import okhttp3.mockwebserver.MockResponse
import okhttp3.mockwebserver.MockWebServer
import okhttp3.mockwebserver.SocketPolicy
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test
import java.io.IOException
import java.net.InetAddress
import java.util.concurrent.TimeUnit

/** What the shared cases of [SpecCasesTest] can't express. */
class ClassAppClientTest {
    private lateinit var server: MockWebServer

    @Before
    fun setUp() {
        server = MockWebServer().apply { start(InetAddress.getByName("127.0.0.1"), 0) }
    }

    @After
    fun tearDown() = server.shutdown()

    private fun client(token: String? = "tok-test", http: OkHttpClient = ClassAppClient.defaultHttpClient) =
        // Not "localhost": it has two addresses, and the server listens on one of them.
        ClassAppClient(token, http, "http://127.0.0.1:${server.port}/graphql")

    private fun enqueue(body: String) = server.enqueue(MockResponse().setBody(body))

    private fun page(ids: IntRange, more: Boolean) =
        """{"data":{"node":{"messages":{"nodes":[${ids.joinToString(",") { """{"id":$it}""" }}],"pageInfo":{"hasNextPage":$more}}}}}"""

    private fun variable(name: String): String {
        val body = Json.parseToJsonElement(server.takeRequest().body.readUtf8()).jsonObject
        return body["variables"]!!.jsonObject[name]!!.jsonPrimitive.content
    }

    @Test
    fun configuration() = runTest {
        enqueue("""{"data":{"viewer":{"id":1}}}""")
        ClassAppClient(
            endpoint = server.url("/graphql?extra=1").toString(), clientId = "id", locale = "en", tzOffset = 60,
            userAgent = "test-agent",
        ).withToken("other").viewer()
        val request = server.takeRequest()
        assertEquals("/graphql?extra=1&client_id=id&tz_offset=60&locale=en", request.path)
        assertEquals("test-agent", request.getHeader("User-Agent"))
        assertEquals("Bearer other", request.getHeader("Authorization"))
    }

    @Test
    fun emptyTokenIsRejected() {
        assertThrows(IllegalArgumentException::class.java) { ClassAppClient("") }
    }

    @Test
    fun networkFailureKeepsTheExtraFields() = runTest {
        server.enqueue(MockResponse().setSocketPolicy(SocketPolicy.DISCONNECT_AFTER_REQUEST))
        val http = OkHttpClient.Builder().retryOnConnectionFailure(false).build()
        val client = client(http = http)
        val error = runCatching { client.messagesPage(7) }.exceptionOrNull()
        assertTrue("$error", error is ClassAppException && error.cause is IOException)
        server.takeRequest()

        enqueue(page(1..1, more = false))
        client.messagesPage(7)
        assertTrue(server.takeRequest().body.readUtf8().contains("surveysCount"))
    }

    @Test
    fun cancelingTheCoroutineCancelsTheCall() = runBlocking {
        server.enqueue(MockResponse().setSocketPolicy(SocketPolicy.NO_RESPONSE))
        val http = OkHttpClient()
        val job = launch(Dispatchers.Default) { client(http = http).viewer() }
        server.takeRequest() // the call is under way
        val start = System.nanoTime()
        job.cancelAndJoin()
        assertTrue("canceling waited for the response", System.nanoTime() - start < TimeUnit.SECONDS.toNanos(5))
        val ended = CompletableDeferred<Unit>()
        http.dispatcher.idleCallback = Runnable { ended.complete(Unit) }
        if (http.dispatcher.runningCallsCount() > 0) ended.await()
        assertEquals(0, http.dispatcher.runningCallsCount())
    }

    @Test
    fun recentMessagesStopsAtMax() = runTest {
        enqueue(page(1..2, more = true))
        enqueue(page(3..3, more = true))
        val result = client().recentMessages(entityId = 7, max = 3, pageSize = 2)
        assertEquals(listOf(1L, 2L, 3L), result.messages.map { it.id })
        assertTrue(result.pageInfo.hasNextPage)
        assertEquals("2", variable("limit"))
        assertEquals("1", variable("limit"))
        assertEquals(2, server.requestCount)
    }

    @Test
    fun flowReadsOnlyThePagesItNeeds() = runTest {
        enqueue(page(1..2, more = true))
        assertEquals(2L, client().messages(7, pageSize = 2).first { it.id == 2L }.id)
        assertEquals(1, server.requestCount)
    }

    @Test
    fun momentsFollowThePages() = runTest {
        fun moments(id: Int, more: Boolean) =
            """{"data":{"node":{"moments":{"nodes":[{"id":$id}],"pageInfo":{"hasNextPage":$more}}}}}"""
        enqueue(moments(1, more = true))
        enqueue(moments(2, more = false))
        assertEquals(listOf(1L, 2L), client().moments(7, pageSize = 1).toList().map { it.id })
        assertEquals("0", variable("offset"))
        assertEquals("1", variable("offset"))
    }

    @Test
    fun contactParse() {
        assertEquals(Contact(email = "ana@example.com"), Contact.parse(" ana@example.com "))
        assertEquals(Contact(phone = "+55 11 99999-0000"), Contact.parse("+55 11 99999-0000"))
        assertThrows(IllegalArgumentException::class.java) { Contact.parse(" ") }
    }

    @Test
    fun pollChoices() {
        val poll = Poll(1, "Class?", emptyList(), 2, null, expired = false, deleted = false, chosen = listOf(11))
        assertTrue(poll.canChoose(12))
        assertFalse("already chosen", poll.canChoose(11))
        assertFalse("no choice left", poll.copy(chosen = listOf(11, 12)).canChoose(13))
        assertFalse(poll.copy(expired = true).canChoose(12))
        assertFalse(poll.copy(deleted = true).canChoose(12))
    }

    @Test
    fun displayUri() {
        assertEquals("wide", Media(type = "IMAGE", uri = "low", original = "wide").displayUri)
        assertEquals("low", Media(type = "IMAGE", uri = "low").displayUri)
        assertEquals("doc", Media(type = "FILE", uri = "doc", original = "wide").displayUri)
        assertEquals("wide", MomentMedia(mimetype = "image/jpeg", uri = "low", original = "wide").displayUri)
        assertEquals("video", MomentMedia(mimetype = "video/mp4", uri = "video", original = "wide").displayUri)
    }

    @Test
    fun webUrls() {
        assertEquals("https://classapp.com.br/entities/7/messages/42", ClassAppClient.messageWebUrl(7, 42))
        assertEquals("https://classapp.com.br/entities/7/moments", ClassAppClient.momentsWebUrl(7))
    }
}
