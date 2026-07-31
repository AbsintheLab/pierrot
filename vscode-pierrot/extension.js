const vscode = require("vscode");

// import { Name } from "./path.pierrot";  — mesmo formato aceito pelo compilador (compRe em parser.go)
const COMPONENT_IMPORT_RE = /^[ \t]*import\s*\{\s*(\w+)\s*\}\s*from\s*"(.+?\.pierrot)";?[ \t]*\r?$/gm;

let diagnostics;

/**
 * Encontra imports de componente não utilizados no documento.
 * Um componente conta como usado se o nome aparece como tag (<Nome ... />)
 * ou referenciado em qualquer lugar fora da própria linha de import
 * (ex.: set.Default(Home)).
 *
 * @returns {{ name: string, start: number, end: number }[]}
 *          offsets cobrindo a linha inteira do import (incluindo o \n final)
 */
function findUnusedImports(text) {
    const imports = [];
    let m;
    COMPONENT_IMPORT_RE.lastIndex = 0;
    while ((m = COMPONENT_IMPORT_RE.exec(text)) !== null) {
        imports.push({ name: m[1], start: m.index, end: m.index + m[0].length });
    }
    if (imports.length === 0) return [];

    // texto sem nenhuma linha de import: o que sobrar é template + script
    let rest = "";
    let last = 0;
    for (const imp of imports) {
        rest += text.slice(last, imp.start);
        last = imp.end;
    }
    rest += text.slice(last);

    const unused = [];
    for (const imp of imports) {
        const usedAsTag = new RegExp("<" + imp.name + "\\b").test(rest);
        const usedInScript = new RegExp("\\b" + imp.name + "\\b").test(rest);
        if (usedAsTag || usedInScript) continue;
        // estende até o fim da linha (consome o \n para a remoção não deixar linha vazia)
        let end = imp.end;
        if (text[end] === "\r") end++;
        if (text[end] === "\n") end++;
        unused.push({ name: imp.name, start: imp.start, end });
    }
    return unused;
}

/**
 * Acha os offsets de conteúdo (sem as tags) de cada bloco <script>...</script>
 * do documento. Mesma varredura sequencial do SplitScript em Go — tolera
 * múltiplos blocos, ignora <script> sem </script> correspondente depois.
 *
 * @returns {[number, number][]}
 */
function findScriptRanges(text) {
    const ranges = [];
    let searchFrom = 0;
    while (true) {
        const start = text.indexOf("<script>", searchFrom);
        if (start < 0) break;
        const contentStart = start + "<script>".length;
        const end = text.indexOf("</script>", contentStart);
        if (end < 0) break;
        ranges.push([contentStart, end]);
        searchFrom = end + "</script>".length;
    }
    return ranges;
}

function isInScript(text, offset) {
    return findScriptRanges(text).some(([start, end]) => offset >= start && offset <= end);
}

function refreshDiagnostics(doc) {
    if (doc.languageId !== "pierrot") return;
    const text = doc.getText();
    const diags = findUnusedImports(text).map((imp) => {
        const range = new vscode.Range(doc.positionAt(imp.start), doc.positionAt(imp.end));
        const d = new vscode.Diagnostic(
            range,
            `Not used.`,
            vscode.DiagnosticSeverity.Warning
        );
        d.source = "pierrot";
        d.tags = [vscode.DiagnosticTag.Unnecessary];
        return d;
    });
    diagnostics.set(doc.uri, diags);
}

/**
 * Nomes de componente importados no próprio documento
 * (import { Nome } from "...pierrot";), pra sugerir como tag <Nome />.
 */
function importedComponentNames(text) {
    const names = [];
    let m;
    COMPONENT_IMPORT_RE.lastIndex = 0;
    while ((m = COMPONENT_IMPORT_RE.exec(text)) !== null) {
        names.push(m[1]);
    }
    return names;
}

function provideCompletionItems(document, position) {
    const text = document.getText();
    const offset = document.offsetAt(position);
    if (isInScript(text, offset)) {
        return [];
    }
    return importedComponentNames(text).map((name) => {
        const item = new vscode.CompletionItem(name, vscode.CompletionItemKind.Class);
        item.insertText = new vscode.SnippetString(`${name} />`);
        item.detail = `Componente importado: <${name} />`;
        return item;
    });
}

/**
 * Troca cada caractere de text[start:end) por espaço, preservando \n e \r
 * (quebra de linha intacta = linha/coluna do resultado batem 1:1 com o
 * original). Usado pros documentos virtuais: mascarar em vez de recortar
 * evita qualquer tradução de posição entre o .pierrot real e o documento
 * virtual — a resposta do language service nativo já serve direto.
 */
function maskSpan(text, start, end) {
    let out = "";
    for (let i = start; i < end; i++) {
        const c = text[i];
        out += c === "\n" || c === "\r" ? c : " ";
    }
    return out;
}

/**
 * Documento virtual TypeScript: mantém o conteúdo de cada <script>...</script>
 * intacto, mascara o resto (tags incluídas). O que sobra fora do script é só
 * template/HTML — não é TS válido, mascarar evita erro de parse contaminando
 * o autocomplete do bloco real.
 */
function maskOutsideScript(text) {
    const ranges = findScriptRanges(text);
    let out = "";
    let last = 0;
    for (const [start, end] of ranges) {
        out += maskSpan(text, last, start);
        out += text.slice(start, end);
        last = end;
    }
    out += maskSpan(text, last, text.length);
    return out;
}

/**
 * Documento virtual HTML: mantém tudo, mascara só o conteúdo interno de
 * <script>...</script> (as tags <script>/</script> continuam, HTML entende
 * elas). Evita o serviço de HTML tropeçar em TypeScript solto no meio do
 * template.
 */
function maskScriptContents(text) {
    const ranges = findScriptRanges(text);
    let out = text;
    for (let i = ranges.length - 1; i >= 0; i--) {
        const [start, end] = ranges[i];
        out = out.slice(0, start) + maskSpan(text, start, end) + out.slice(end);
    }
    return out;
}

/**
 * Delega autocomplete pro language service nativo do VS Code (typescript ou
 * html) via um documento virtual em memória. Como o texto mascarado preserva
 * o layout de linha/coluna do documento real 1:1, a mesma `position` vale
 * pros dois lados — nenhuma tradução de offset necessária.
 */
async function delegateCompletion(text, position, language) {
    const masked = language === "typescript" ? maskOutsideScript(text) : maskScriptContents(text);
    const virtualDoc = await vscode.workspace.openTextDocument({ content: masked, language });
    const list = await vscode.commands.executeCommand(
        "vscode.executeCompletionItemProvider",
        virtualDoc.uri,
        position
    );
    return list ? list.items : [];
}

// autocomplete de TypeScript de verdade (do typescript-language-features
// nativo) dentro de <script>...</script>
function provideScriptCompletions(document, position) {
    const text = document.getText();
    const offset = document.offsetAt(position);
    if (!isInScript(text, offset)) {
        return undefined;
    }
    return delegateCompletion(text, position, "typescript");
}

// autocomplete de HTML de verdade (do html-language-features nativo) no
// template — tag, atributo, etc. Fora do <script>
function provideTemplateCompletions(document, position) {
    const text = document.getText();
    const offset = document.offsetAt(position);
    if (isInScript(text, offset)) {
        return undefined;
    }
    return delegateCompletion(text, position, "html");
}

function activate(context) {
    diagnostics = vscode.languages.createDiagnosticCollection("pierrot");
    context.subscriptions.push(diagnostics);

    context.subscriptions.push(
        vscode.languages.registerCompletionItemProvider(
            "pierrot",
            { provideCompletionItems },
            "<"
        ),
        vscode.languages.registerCompletionItemProvider(
            "pierrot",
            { provideCompletionItems: provideScriptCompletions },
            ".", "\"", "'", "`", "/", "@", "<"
        ),
        vscode.languages.registerCompletionItemProvider(
            "pierrot",
            { provideCompletionItems: provideTemplateCompletions },
            "<", " ", "\"", "'", "=", "/"
        )
    );

    vscode.workspace.textDocuments.forEach(refreshDiagnostics);

    context.subscriptions.push(
        vscode.workspace.onDidOpenTextDocument(refreshDiagnostics),
        vscode.workspace.onDidChangeTextDocument((e) => refreshDiagnostics(e.document)),
        vscode.workspace.onDidCloseTextDocument((doc) => diagnostics.delete(doc.uri)),

        // remove imports não utilizados ao salvar
        vscode.workspace.onWillSaveTextDocument((e) => {
            if (e.document.languageId !== "pierrot") return;
            const doc = e.document;
            const edits = findUnusedImports(doc.getText()).map((imp) =>
                vscode.TextEdit.delete(new vscode.Range(doc.positionAt(imp.start), doc.positionAt(imp.end)))
            );
            if (edits.length > 0) e.waitUntil(Promise.resolve(edits));
        })
    );
}

function deactivate() {}

module.exports = {
    activate,
    deactivate,
    findUnusedImports,
    findScriptRanges,
    isInScript,
    maskOutsideScript,
    maskScriptContents,
};
