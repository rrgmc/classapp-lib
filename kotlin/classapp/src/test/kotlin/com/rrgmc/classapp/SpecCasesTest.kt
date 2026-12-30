package com.rrgmc.classapp

import kotlinx.coroutines.flow.toList
import kotlinx.coroutines.test.runTest
import kotlinx.serialization.Serializable
import kotlinx.serialization.SerializationException
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonNull
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.contentOrNull
import kotlinx.serialization.json.doubleOrNull
import kotlinx.serialization.json.encodeToJsonElement
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import kotlinx.serialization.json.put
import okhttp3.mockwebserver.MockResponse
import okhttp3.mockwebserver.MockWebServer
import okhttp3.mockwebserver.RecordedRequest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Assert.fail
import org.junit.Test
import org.junit.runner.RunWith
import org.junit.runners.Parameterized
import java.io.File
import java.time.OffsetDateTime
import java.time.format.DateTimeParseException

/** Runs the shared test cases of spec/cases. Their format is described in spec/README.md. */
@RunWith(Parameterized::class)
class SpecCasesTest(@Suppress("unused") private val name: String, private val case: Case) {
    @Serializable
    data class Case(val name: String, val token: String? = null, val batchSize: Int? = null, val steps: List<Step>)

    @Serializable
    data class Step(
        val call: String,
        val args: Args = Args(),
        val exchanges: List<Exchange>,
        val result: JsonElement? = null,
        val error: Failure? = null,
    )

    @Serializable
    data class Exchange(
        val operation: String,
        val variables: JsonObject = JsonObject(emptyMap()),
        val response: Response,
    )

    @Serializable
    data class Response(val status: Int = 200, val body: JsonElement? = null, val text: String = "")

    @Serializable
    data class Failure(val kind: String, val message: String? = null, val status: Int? = null)

    @Serializable
    data class ContactArg(val email: String? = null, val phone: String? = null)

    @Serializable
    data class Args(
        val entityId: Long = 0,
        val id: Long = 0,
        val ids: List<Long> = emptyList(),
        val status: MessageStatus = MessageStatus.READ,
        val limit: Int = 25,
        val offset: Int = 0,
        val folder: String? = null,
        val search: String = "",
        val labelIds: List<Long> = emptyList(),
        val recipientIds: List<Long>? = null,
        val messageId: Long = 0,
        val pollId: Long = 0,
        val optionId: Long = 0,
        val momentId: Long = 0,
        val liked: Boolean = false,
        val password: String = "",
        val code: String = "",
        val contact: ContactArg = ContactArg(),
    ) {
        fun folder() = folder?.let { wire -> MessageFolder.entries.single { it.wire == wire } }
        fun contact() = Contact(contact.email, contact.phone)
    }

    @Test
    fun runs() = runTest {
        MockWebServer().use { server ->
            server.start()
            val client = ClassAppClient(case.token, endpoint = server.url("/graphql").toString())
            case.steps.forEachIndexed { i, step -> runStep(server, client, step, "step $i") }
        }
    }

    private suspend fun runStep(server: MockWebServer, client: ClassAppClient, step: Step, at: String) {
        val before = server.requestCount
        step.exchanges.forEach { server.enqueue(mock(it.response)) }
        // An unexpected request must fail at once instead of waiting for a response.
        server.enqueue(MockResponse().setResponseCode(418))

        val outcome = runCatching { call(client, step.call, step.args) }

        val sent = server.requestCount - before
        assertEquals("$at: number of requests (${outcome.exceptionOrNull()})", step.exchanges.size, sent)
        val token = case.token.takeIf { step.call !in loginCalls }
        step.exchanges.forEach { check(server.takeRequest(), it, token, at) }
        discardSpareResponse(server)

        val error = outcome.exceptionOrNull()
        if (step.error != null) {
            if (error == null) return fail("$at: want a ${step.error.kind} error")
            assertEquals("$at: $error", step.error.kind, kind(error))
            step.error.message?.let { assertEquals(at, it, error.message) }
            step.error.status?.let { assertEquals(at, it, (error as HttpStatusException).httpStatus) }
            return
        }
        if (error != null) throw AssertionError("$at failed", error)
        step.result?.let { want ->
            val got = json.encodeToJsonElement(outcome.getOrThrow() as JsonElement)
            assertEquals("$at: differences", emptyList<String>(), differences("result", want, got))
        }
    }

    private fun mock(response: Response) = MockResponse()
        .setResponseCode(response.status)
        .setBody(response.body?.toString() ?: response.text)

    /** Takes the 418 out of the queue again, so that the next step starts with an empty one. */
    private fun discardSpareResponse(server: MockWebServer) {
        val connection = server.url("/spare").toUrl().openConnection() as java.net.HttpURLConnection
        assertEquals(418, connection.responseCode)
        server.takeRequest()
    }

    private fun check(request: RecordedRequest, want: Exchange, token: String?, at: String) {
        val url = request.requestUrl!!
        assertEquals(at, "POST", request.method)
        assertEquals(at, "application/json", request.getHeader("Content-Type"))
        assertEquals(at, token?.let { "Bearer $it" }, request.getHeader("Authorization"))
        assertEquals(at, ClassAppClient.DEFAULT_CLIENT_ID, url.queryParameter("client_id"))
        assertEquals(at, "-180", url.queryParameter("tz_offset"))
        assertEquals(at, "pt", url.queryParameter("locale"))

        val body = json.parseToJsonElement(request.body.readUtf8()).jsonObject
        val (document, name) = operation(want.operation)
        assertEquals(at, name, body["operationName"]?.jsonPrimitive?.content)
        assertEquals("$at: document of ${want.operation}", document, body["query"]?.jsonPrimitive?.content)
        assertEquals("$at: variables", want.variables, body["variables"] ?: JsonObject(emptyMap()))
    }

    /** Makes one call and returns its result in the shape that spec/README.md describes. */
    private suspend fun call(c: ClassAppClient, call: String, a: Args): JsonElement = when (call) {
        "viewer" -> json.encodeToJsonElement(c.viewer())
        "labels" -> json.encodeToJsonElement(c.labels(a.entityId))
        "messagesPage" -> json.encodeToJsonElement(
            c.messagesPage(a.entityId, a.limit, a.offset, a.folder(), a.search, a.labelIds, a.recipientIds),
        )
        "messages" -> json.encodeToJsonElement(
            c.messages(a.entityId, a.limit, a.offset, a.folder(), a.search, a.labelIds, a.recipientIds).toList(),
        )
        "unreadMessageIds" -> json.encodeToJsonElement(c.unreadMessageIds(a.entityId).sorted())
        "message" -> c.message(a.id, a.entityId).let { json.encodeToJsonElement(it).with("body", JsonPrimitive(it.body)) }
        "setMessagesStatus" -> done { c.setMessagesStatus(a.entityId, a.ids, a.status, case.batchSize ?: 50) }
        "polls" -> JsonArray(
            c.polls(a.messageId, a.entityId)
                .map { json.encodeToJsonElement(it).with("remaining", JsonPrimitive(it.remaining)) },
        )
        "votePoll" -> done { c.votePoll(a.entityId, a.pollId, a.optionId) }
        "momentsPage" -> json.encodeToJsonElement(c.momentsPage(a.entityId, a.limit, a.offset, a.search))
        "setMomentLiked" -> done { c.setMomentLiked(a.entityId, a.momentId, a.liked) }
        "authenticationMethod" -> c.authenticationMethod(a.contact()).let {
            buildJsonObject {
                put("method", it.method)
                put("isNewUser", it.isNewUser)
            }
        }
        "loginWithPassword" -> auth(c.loginWithPassword(a.contact(), a.password))
        "sendCode" -> done { c.sendCode(a.contact()) }
        "loginWithCode" -> auth(c.loginWithCode(a.contact(), a.code))
        else -> error("the runner does not know the call $call")
    }

    private inline fun done(call: () -> Unit): JsonElement {
        call()
        return JsonNull
    }

    private fun JsonElement.with(name: String, value: JsonElement) = JsonObject(jsonObject + mapOf(name to value))

    private fun auth(result: AuthResult) = buildJsonObject {
        put("token", result.token)
        put("refreshToken", result.refreshToken)
        put("requiresOtp", result.requiresOtp)
        put("userId", result.userId)
    }

    private fun kind(e: Throwable): String = when (e) {
        is UnauthorizedException -> "unauthorized"
        is GraphQLException -> "graphql"
        is HttpStatusException -> "httpStatus"
        is InvalidResponseException -> "invalidResponse"
        is DecodeException -> "decode"
        is NotFoundException -> "notFound"
        is SerializationException -> "unexpected" // also an IllegalArgumentException
        is IllegalArgumentException -> "invalidArgument"
        else -> "unexpected"
    }

    companion object {
        private val specDir = File(System.getProperty("classapp.spec"))

        /** The calls that never carry a token. */
        private val loginCalls = setOf("authenticationMethod", "loginWithPassword", "sendCode", "loginWithCode")

        /** Strict, so that a misspelled field does not weaken a case. */
        private val json = Json { encodeDefaults = true }

        @JvmStatic
        @Parameterized.Parameters(name = "{0}")
        fun cases(): List<Array<Any>> = specDir.resolve("cases").listFiles { f -> f.extension == "json" }!!
            .sorted()
            .flatMap { file ->
                json.decodeFromString<List<Case>>(file.readText())
                    .map { arrayOf<Any>("${file.nameWithoutExtension}: ${it.name}", it) }
            }

        /** Reads a document of spec/operations, without its leading comment, and its operation name. */
        private fun operation(file: String): Pair<String, String> {
            val document = specDir.resolve("operations/$file.graphql").readLines()
                .dropWhile { it.startsWith("#") }.joinToString("\n").trim()
            return document to document.substringAfter(' ').takeWhile { it.isLetterOrDigit() || it == '_' }
        }

        /** Compares as spec/README.md says: objects by the listed fields, lists whole, null as "absent". */
        private fun differences(path: String, want: JsonElement, got: JsonElement?): List<String> = when (want) {
            is JsonNull -> if (isAbsent(got)) emptyList() else listOf("$path = $got, want nothing")
            is JsonObject -> if (got !is JsonObject) {
                listOf("$path = $got, want an object")
            } else {
                want.flatMap { (key, value) ->
                    if (key in got) differences("$path.$key", value, got[key]) else listOf("$path.$key does not exist")
                }
            }
            is JsonArray -> if (got !is JsonArray || got.size != want.size) {
                listOf("$path = $got, want ${want.size} items")
            } else {
                want.indices.flatMap { differences("$path[$it]", want[it], got[it]) }
            }
            is JsonPrimitive -> if (same(want, got)) emptyList() else listOf("$path = $got, want $want")
        }

        private fun same(want: JsonPrimitive, got: JsonElement?): Boolean {
            if (want == got) return true
            if (got !is JsonPrimitive || !want.isString || !got.isString) return false
            return instant(want.content)?.let { it == instant(got.content) } == true
        }

        private fun instant(text: String) = try {
            OffsetDateTime.parse(text).toInstant()
        } catch (_: DateTimeParseException) {
            null
        }

        private fun isAbsent(e: JsonElement?): Boolean = when (e) {
            null, is JsonNull -> true
            is JsonArray -> e.isEmpty()
            is JsonObject -> false
            is JsonPrimitive -> e.contentOrNull == "" || e.content == "false" || e.doubleOrNull == 0.0
        }
    }
}
