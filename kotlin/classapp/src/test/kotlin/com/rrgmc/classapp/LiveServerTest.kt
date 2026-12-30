package com.rrgmc.classapp

import kotlinx.coroutines.flow.take
import kotlinx.coroutines.flow.toList
import kotlinx.coroutines.runBlocking
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import okhttp3.Interceptor
import okhttp3.OkHttpClient
import okio.Buffer
import org.junit.Assert.assertEquals
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Assume.assumeTrue
import org.junit.Before
import org.junit.Test
import java.io.File
import java.io.IOException

/**
 * Runs the read operations against the real server, with the token file of the
 * Gradle property `tokenFile`. Without it, these tests are skipped.
 *
 * They must not change anything, and their messages must not contain names, ids or
 * message text.
 */
class LiveServerTest {
    private lateinit var client: ClassAppClient
    private val documents = mutableSetOf<String>()

    /** Refuses everything that is not a query. */
    private val onlyQueries = Interceptor { chain ->
        val body = Buffer().also { chain.request().body!!.writeTo(it) }.readUtf8()
        val document = Json.parseToJsonElement(body).jsonObject["query"]!!.jsonPrimitive.content
        if (!document.startsWith("query ") || "mutation" in document) throw IOException(REFUSED)
        documents += document
        chain.proceed(chain.request())
    }

    @Before
    fun setUp() {
        val file = System.getProperty("classapp.tokenFile")
        assumeTrue("no token file", file != null)
        client = ClassAppClient(File(file).readText().trim(), OkHttpClient.Builder().addInterceptor(onlyQueries).build())
    }

    @Test
    fun mutationsAreRefused() {
        val error = assertThrows(ClassAppException::class.java) {
            runBlocking { client.setMessagesStatus(1, listOf(1), MessageStatus.READ) }
        }
        assertEquals(REFUSED, error.cause?.message)
    }

    @Test
    fun readOperations(): Unit = runBlocking {
        val viewer = client.viewer()
        assertTrue("the user has no inbox", viewer.entities.isNotEmpty())
        for (inbox in viewer.entities.map { it.id }) {
            assertTrue("a label has no title", client.labels(inbox).all { it.id != 0L && it.title.isNotEmpty() })

            val unread = client.unreadMessageIds(inbox)
            val messages = client.messages(inbox, pageSize = 50).take(200).toList()
            assertTrue("a message has no id or date", messages.all { it.id != 0L && it.created != null })
            assertEquals("messages without repetitions", messages.size, messages.distinctBy { it.id }.size)
            MessageFolder.entries.forEach { client.messagesPage(inbox, limit = 1, folder = it) }

            val read = messages.filter { it.id !in unread }
            val samples = listOfNotNull(
                read.firstOrNull(),
                read.firstOrNull { it.imagesCount > 0 },
                read.firstOrNull { it.filesCount > 0 },
                read.firstOrNull { it.reportsCount > 0 },
                read.firstOrNull { it.surveysCount > 0 },
            ).distinctBy { it.id }
            for (listed in samples) {
                val detail = client.message(listed.id, inbox)
                assertTrue("another message was opened", detail.id == listed.id)
                assertTrue("an attachment is missing", detail.medias.size >= listed.imagesCount + listed.filesCount)
                assertTrue("an attachment has no address", detail.medias.all { !it.displayUri.isNullOrEmpty() })
                assertTrue("a report is missing", listed.reportsCount == 0 || detail.reports.any { it.results.isNotEmpty() })
            }
            val polls = read.filter { it.surveysCount > 0 }.take(5).map { client.polls(it.id, inbox) }
            assertTrue("a poll is missing", polls.all { it.isNotEmpty() })
            assertTrue(
                "a poll is incomplete",
                polls.flatten().all { poll ->
                    poll.name.isNotEmpty() && poll.options.isNotEmpty() && poll.chosen.all { id -> poll.options.any { it.id == id } }
                },
            )
            val moments = client.momentsPage(inbox, limit = 40).moments
            assertTrue("a moment is incomplete", moments.all { m -> m.id != 0L && m.medias.all { !it.displayUri.isNullOrEmpty() } })

            assertTrue("a message is no longer unread", client.unreadMessageIds(inbox).containsAll(unread))
            println(
                "live: ${messages.size} messages, ${unread.size} unread, ${samples.size} opened, " +
                    "${polls.size} with a poll, ${moments.size} moments",
            )
        }
        assertTrue("the server rejected the extra message fields", Operations.ENTITY_MESSAGES.document !in documents)
    }

    private companion object {
        const val REFUSED = "refused: only queries are allowed"
    }
}
