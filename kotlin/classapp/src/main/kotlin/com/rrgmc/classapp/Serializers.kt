package com.rrgmc.classapp

import kotlinx.serialization.KSerializer
import kotlinx.serialization.SerializationException
import kotlinx.serialization.builtins.ListSerializer
import kotlinx.serialization.builtins.serializer
import kotlinx.serialization.descriptors.PrimitiveKind
import kotlinx.serialization.descriptors.PrimitiveSerialDescriptor
import kotlinx.serialization.descriptors.SerialDescriptor
import kotlinx.serialization.encoding.Decoder
import kotlinx.serialization.encoding.Encoder
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonDecoder
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonNull
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.booleanOrNull
import kotlinx.serialization.json.doubleOrNull

/**
 * Decodes a flag the server may send as a boolean, a number or a string. False,
 * zero and the strings "", "0", "false" and "no" are false; everything else is
 * true, such as the time at which something was deleted.
 */
internal object LenientBooleanSerializer : KSerializer<Boolean> {
    override val descriptor: SerialDescriptor = PrimitiveSerialDescriptor("LenientBoolean", PrimitiveKind.BOOLEAN)

    override fun deserialize(decoder: Decoder): Boolean {
        val e = (decoder as? JsonDecoder)?.decodeJsonElement() ?: return decoder.decodeBoolean()
        if (e !is JsonPrimitive) throw SerializationException("cannot decode a flag from an object or a list")
        val text = e.content.trim().lowercase()
        return text !in setOf("", "false", "no") && text.toDoubleOrNull() != 0.0
    }

    override fun serialize(encoder: Encoder, value: Boolean): Unit = encoder.encodeBoolean(value)
}

/**
 * Decodes a report answer. The server sends a plain string, a list of strings for
 * SELECT and CHECK fields, or that same list JSON-encoded inside a string.
 */
internal object ReportValueSerializer : KSerializer<List<String>> {
    private val delegate = ListSerializer(String.serializer())
    override val descriptor: SerialDescriptor = delegate.descriptor

    override fun deserialize(decoder: Decoder): List<String> {
        val json = decoder as? JsonDecoder ?: return delegate.deserialize(decoder)
        return buildList { flatten(json.decodeJsonElement(), 0) }
    }

    override fun serialize(encoder: Encoder, value: List<String>): Unit = delegate.serialize(encoder, value)

    private fun MutableList<String>.flatten(e: JsonElement, depth: Int) {
        when (e) {
            is JsonNull -> {}
            is JsonArray -> if (depth < MAX_DEPTH) e.forEach { flatten(it, depth + 1) } else add(e.toString())
            is JsonPrimitive -> {
                val nested = if (e.isString && depth < MAX_DEPTH) parseArray(e.content) else null
                if (nested != null) flatten(nested, depth + 1) else if (e.content.isNotEmpty()) add(e.content)
            }
            else -> add(e.toString())
        }
    }

    private fun parseArray(text: String): JsonArray? {
        if (!text.trimStart().startsWith("[")) return null
        val array = try {
            Json.parseToJsonElement(text) as? JsonArray
        } catch (_: SerializationException) {
            null
        }
        return array?.takeIf { it.isStrict() }
    }

    /** The parser also accepts words without quotes, so "[Note]" would lose its brackets. */
    private fun JsonElement.isStrict(): Boolean = when (this) {
        is JsonArray -> all { it.isStrict() }
        is JsonPrimitive -> isString || this is JsonNull || booleanOrNull != null || doubleOrNull != null
        else -> true
    }

    /** Stops a value that keeps nesting encoded lists. */
    private const val MAX_DEPTH = 3
}
