package dev.pierrot

import com.intellij.openapi.fileTypes.LanguageFileType
import com.intellij.lang.Language
import javax.swing.Icon

object PierrotLanguage : Language("Pierrot")

class PierrotFileType private constructor() : LanguageFileType(PierrotLanguage) {
    override fun getName(): String = "Pierrot"
    override fun getDescription(): String = "Pierrot template, script and test file"
    override fun getDefaultExtension(): String = "pierrot"
    override fun getIcon(): Icon? = null

    companion object {
        @JvmField
        val INSTANCE = PierrotFileType()
    }
}
