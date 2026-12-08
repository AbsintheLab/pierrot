package dev.pierrot

import com.intellij.codeInsight.completion.CompletionContributor
import com.intellij.codeInsight.completion.CompletionParameters
import com.intellij.codeInsight.completion.CompletionProvider
import com.intellij.codeInsight.completion.CompletionResultSet
import com.intellij.codeInsight.completion.CompletionType
import com.intellij.codeInsight.lookup.LookupElement
import com.intellij.codeInsight.lookup.LookupElementBuilder
import com.intellij.patterns.PlatformPatterns
import com.intellij.util.ProcessingContext

// Kotlin port of extension/shared/complete.js for .pierrot files. Settings
// files, i18n keys and `pierrot check` errors are not in JetBrains yet.
class PierrotCompletionContributor : CompletionContributor() {
    init {
        extend(
            CompletionType.BASIC,
            PlatformPatterns.psiElement().withLanguage(PierrotLanguage),
            object : CompletionProvider<CompletionParameters>() {
                override fun addCompletions(
                    parameters: CompletionParameters,
                    context: ProcessingContext,
                    result: CompletionResultSet,
                ) {
                    val document = parameters.editor.document.charsSequence
                    val before = document.subSequence(0, parameters.editor.caretModel.offset).toString()
                    val fileName = parameters.originalFile.name
                    result.addAllElements(PierrotCompletion.items(before, fileName))
                }
            },
        )
    }
}

object PierrotCompletion {
    private val callArgs = Regex("""\((?:[^()]|\([^()]*\))*\)""")
    private val chain = Regex(
        """(?:^|[^\w$.])([A-Za-z_$][\w$]*(?:\((?:[^()]|\([^()]*\))*\))?(?:\.[A-Za-z_$][\w$]*(?:\((?:[^()]|\([^()]*\))*\))?)*)\.(\w*)$""",
    )
    private val directive = Regex("""^\s*@\w*$""")
    private val event = Regex("""(?:^|[\s>])@\w*$""")
    private val bindValue = Regex("""@bind=\{\w*$""")
    private val anyValue = Regex("""@\w+=\{\w*$""")
    private val component = Regex("""<\w*$""")
    private val dotAfter = Regex("""\.\w*$""")

    fun items(before: String, fileName: String): List<LookupElement> {
        if (fileName.startsWith("settings.")) return emptyList()
        val line = before.substringAfterLast('\n')
        val test = fileName.endsWith("_test.pierrot")
        val decl = declared(before)

        if (directive.containsMatchIn(line)) return PierrotCatalog.table(PierrotCatalog.obj("directives"), "directive")
        if (bindValue.containsMatchIn(line)) return decl.vars.map { LookupElementBuilder.create(it) }
        if (anyValue.containsMatchIn(line)) return decl.fns.map { LookupElementBuilder.create(it) }
        if (event.containsMatchIn(line)) {
            return PierrotCatalog.root.getAsJsonObject("events").keySet().map { LookupElementBuilder.create(it).withTypeText("event") }
        }
        if (component.containsMatchIn(line)) {
            return listOf(LookupElementBuilder.create("Page")) + decl.imports.map { LookupElementBuilder.create(it) }
        }

        val m = chain.find(line)
        if (m != null) {
            val key = m.groupValues[1].replace(callArgs) { if (it.value == "()") "()" else "(*)" }
            return if (test) testMembers(key, decl.regexes) else pierrotMembers(key)
        }
        if (dotAfter.containsMatchIn(line)) return emptyList()

        return if (test) {
            PierrotCatalog.table(PierrotCatalog.obj("testGlobals"), "function") +
                decl.fns.filter { !it.startsWith("_") }.map { LookupElementBuilder.create(it).withTypeText("test") } +
                decl.regexes.map { LookupElementBuilder.create(it).withTypeText("regex") }
        } else {
            PierrotCatalog.table(PierrotCatalog.obj("globals"), "global") +
                decl.fns.map { LookupElementBuilder.create(it).withTypeText("function") } +
                decl.vars.map { LookupElementBuilder.create(it).withTypeText("variable") }
        }
    }

    private fun pierrotMembers(key: String): List<LookupElement> = when (key) {
        "set", "get", "client", "client.Redirect(*)", "time", "tauri" -> PierrotCatalog.table(PierrotCatalog.obj(key), "function")
        "time.Sleep(*)" -> PierrotCatalog.table(PierrotCatalog.obj(key), "unit")
        else -> emptyList()
    }

    private fun testMembers(key: String, regexes: Set<String>): List<LookupElement> = when {
        key == "expect()" -> PierrotCatalog.table(PierrotCatalog.obj("pageChecks"), "method")
        key == "expect(*)" || key == "expect(*).not" -> PierrotCatalog.table(PierrotCatalog.obj("valueMatchers"), "method")
        Regex("""expect\(\)\.\w+(\(.*\))?""").matches(key) -> PierrotCatalog.table(PierrotCatalog.obj("selectors"), "property")
        key == "click()" -> PierrotCatalog.table(PierrotCatalog.obj("selectors"), "property") +
            PierrotCatalog.table(PierrotCatalog.obj("clickMembers"), "method")
        Regex("""writte\(\*\)|hover\(\)|unhover\(\)|focus\(\)|unfocus\(\)|click\(\)\.Real\(\)""").matches(key) ->
            PierrotCatalog.table(PierrotCatalog.obj("selectors"), "property")
        key == "target" -> PierrotCatalog.table(PierrotCatalog.obj("testTarget"), "method")
        key == "get" -> PierrotCatalog.table(PierrotCatalog.obj("testGet"), "method")
        key == "time" -> PierrotCatalog.table(PierrotCatalog.obj("time"), "function")
        key == "time.Sleep(*)" -> PierrotCatalog.table(PierrotCatalog.obj("time.Sleep(*)"), "unit")
        regexes.contains(key) -> PierrotCatalog.table(PierrotCatalog.obj("regexVar"), "method")
        else -> emptyList()
    }

    private class Declared(val fns: List<String>, val vars: List<String>, val imports: List<String>, val regexes: Set<String>)

    private fun declared(text: String): Declared {
        val fns = Regex("""\bfunction\s+([A-Za-z_$][\w$]*)""").findAll(text).map { it.groupValues[1] }.distinct().toList()
        val vars = Regex("""\b(?:let|const|var)\s+([A-Za-z_$][\w$]*)""").findAll(text).map { it.groupValues[1] }.distinct().toList()
        val regexes = Regex("""\bvar\s+([A-Za-z_$][\w$]*)\s*:\s*regex\b""").findAll(text).map { it.groupValues[1] }.toSet()
        val imports = Regex("""\bimport\s*\{([^}]*)\}""").findAll(text).flatMap { m ->
            m.groupValues[1].split(",").map { it.trim().substringAfterLast(" as ").trim() }.filter { it.isNotEmpty() }
        }.distinct().toList()
        return Declared(fns, vars, imports, regexes)
    }
}
