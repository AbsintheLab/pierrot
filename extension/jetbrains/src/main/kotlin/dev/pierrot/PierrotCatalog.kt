package dev.pierrot

import com.google.gson.JsonObject
import com.google.gson.JsonParser
import com.intellij.codeInsight.lookup.LookupElement
import com.intellij.codeInsight.lookup.LookupElementBuilder
import java.io.InputStreamReader

// Reads resources/pierrot/catalog.json (copied from extension/shared by sync.js).
object PierrotCatalog {
    val root: JsonObject by lazy {
        val stream = PierrotCatalog::class.java.getResourceAsStream("/pierrot/catalog.json")
            ?: error("pierrot/catalog.json is missing from the plugin")
        InputStreamReader(stream, Charsets.UTF_8).use { JsonParser.parseReader(it).asJsonObject }
    }

    fun obj(name: String): JsonObject = root.getAsJsonObject(name)

    fun table(obj: JsonObject, type: String): List<LookupElement> =
        obj.entrySet().map { (name, value) ->
            val detail = value.asJsonObject.get("doc")?.asString ?: ""
            LookupElementBuilder.create(name).withTypeText(type).withTailText(" $detail", true)
        }
}
