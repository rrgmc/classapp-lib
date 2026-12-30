package com.rrgmc.classapp.triage

import com.rrgmc.classapp.Message
import kotlinx.serialization.Serializable
import kotlinx.serialization.SerializationException
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.File

/** Runs the shared rules and cases of spec/triage (see spec/README.md). */
class TriageTest {
    @Serializable
    private data class Case(
        val name: String,
        val rules: JsonObject? = null,
        val message: Message,
        val category: String,
        val rule: String?,
    )

    @Serializable
    private data class InvalidRules(val name: String, val rules: JsonObject)

    private fun spec(name: String) = File(System.getProperty("classapp.spec"), "triage/$name").readText()

    @Test
    fun cases() {
        val cases = Json.decodeFromString<List<Case>>(spec("cases.json"))
        assertTrue(cases.isNotEmpty())
        for (case in cases) {
            val config = case.rules?.let { Config.fromJson(it.toString()) } ?: Config.default()
            val want = Result(Category.valueOf(case.category.uppercase()), case.rule)
            assertEquals(case.name, want, config.classify(case.message))
        }
    }

    @Test
    fun invalidRules() {
        val cases = Json.decodeFromString<List<InvalidRules>>(spec("invalid-rules.json"))
        assertTrue(cases.isNotEmpty())
        for (case in cases) {
            assertThrows(case.name, SerializationException::class.java) { Config.fromJson(case.rules.toString()) }
        }
    }

    @Test
    fun defaultRulesMatchTheSpec() {
        val text = spec("default-rules.json")
        assertEquals(Config.default(), Config.fromJson(text))
        assertEquals(Json.parseToJsonElement(text), Json.parseToJsonElement(Config.default().toJson()))
    }

    @Test
    fun emptyListsAreWritten() {
        assertEquals(
            Json.parseToJsonElement("""{"important":[],"routine":[{"name":""}]}"""),
            Json.parseToJsonElement(Config(routine = listOf(Rule())).toJson()),
        )
    }
}
