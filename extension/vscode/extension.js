const vscode = require("vscode");
const fs = require("fs");
const path = require("path");
const K = vscode.CompletionItemKind;
const SET = {
  Title: ['Title("$1")', "`<title>` da página."],
  Description: ['Description("$1")', '`<meta name="description">`.'],
  Charset: ['Charset("${1:UTF-8}")', "`<meta charset>`."],
  Icon: ['Icon("${1:./assets/favicon.ico}")', 'Favicon (`<link rel="icon">`).'],
  Robots: ['Robots("${1:./assets/robots.txt}")', "Arquivo servido em `/robots.txt`."],
  Llms: ['Llms("${1:./assets/llms.txt}")', "Arquivo servido em `/llms.txt`, com instruções para LLMs."],
  Sitemap: ['Sitemap("${1:./assets/sitemap.xml}")', "Sitemap pronto a publicar como `sitemap.xml` na raiz do build; se o arquivo não existir, o sitemap é gerado. Precisa de `prd.domain` no settings."],
  I18N: ['I18N("${1:./i18n}")', "Pasta com um .json por idioma (pt-br.json, en.json). Cada idioma vira uma rota: `/pt-br/`, `/en/`. No template: `${i18n.chave}`."],
  Default: ["Default(${1:Home})", "Componente importado que atende a rota `/`."],
  Fallback: ["Fallback(${1:Errors})", "Componente servido para rotas inexistentes (404)."]
};
const GET = {
  Path: ["Path(${1:1})", 'n-ésimo segmento da URL, começando em 1. Fora do intervalo: `""`.'],
  Param: ['Param("${1:id}")', 'Valor do parâmetro de rota pelo nome da pasta. Em `pages/blog/[id]`, `get.Param("id")`.'],
  Status: ["Status()", 'Status HTTP como string: `"200"`, `"404"`.'],
  Dotenv: ['Dotenv("$1")', "Valor de uma variável do `.env`, resolvido em tempo de compilação. Só aceita string literal e fica público no HTML."]
};
const CLIENT = {
  Redirect: ['Redirect("${1:/}")', "Navega para a URL. Encadeie `.newTab()` para abrir em outra aba."]
};
const TIME = {
  Sleep: ["Sleep(${1:1})", "Espera `n` unidades. Escolha a unidade encadeando `.sec()`, `.msec()` etc."]
};
const TAURI = {
  Invoke: ['Invoke("${1:comando}", { $2 })', 'Chama um `#[tauri::command]` pelo nome (nada é conferido aqui). Prefira importar a função: `import { f } from "@tauri/arquivo.rs"`.']
};
const TIME_UNITS = {
  msec: "milissegundos",
  sec: "segundos",
  min: "minutos",
  hr: "horas",
  day: "dias",
  week: "semanas",
  month: "meses",
  year: "anos"
};
const TEST_GLOBALS = {
  writte: ["Escreve num `<input>` ou `<textarea>`: `writte(\"texto\").OnClass(\"campo\")`. Encadeie `.ClickEnter()`, `.ClickTab()`.", "writte(${1:\"texto\"}).On${2|Class,Id,Tag,Name,Placeholder,Text,Selector|}(\"$3\")"],
  click: ["Clica num elemento: `click().OnClass(\"botao\")`.", "click().On${1|Class,Id,Tag,Name,Placeholder,Text,Selector|}(\"$2\")"],
  hover: ["Passa o mouse de verdade sobre um elemento (ativa `:hover`): `hover().OnClass(\"menu\")`.", "hover().On${1|Class,Id,Tag,Name,Placeholder,Text,Selector|}(\"$2\")"],
  unhover: ["Tira o mouse de cima da página (desfaz o `hover()`): `unhover()`.", "unhover()"],
  focus: ["Foca um elemento sem clicar: `focus().OnId(\"campo\")`. Falha se ele não pode receber foco.", "focus().On${1|Class,Id,Tag,Name,Placeholder,Text,Selector|}(\"$2\")"],
  unfocus: ["Tira o foco do elemento focado: `unfocus()`.", "unfocus()"],
  press: ["Aperta uma tecla de verdade no elemento focado: `press(\"Tab\")`, `press(\"Shift+Tab\", 2)`, `press(\"Enter\")`.", "press(\"${1|Tab,Shift+Tab,Enter,Escape,Space,ArrowDown,ArrowUp,ArrowLeft,ArrowRight,Backspace|}\")"],
  expect: ["`expect()` testa a página; `expect(valor)` testa um valor.", "expect($1)"],
  time: ["Espera assíncrona (`Sleep`).", null],
  get: ["Só `get.Env(\"NOME\")` existe em arquivos de teste.", null]
};
const TEST_GET = {
  Env: ['Env("$1")', "Valor de uma variável de ambiente (ou do `dev.dotenv`), resolvido ao compilar o teste. Só aceita string literal."]
};
const TEST_SELECTORS = {
  OnClass: ['OnClass("$1")', "Elemento com essa(s) classe(s)."],
  OnId: ['OnId("$1")', "Elemento com esse `id`."],
  OnTag: ['OnTag("${1:h1}")', "Elemento com essa tag."],
  OnName: ['OnName("$1")', "Elemento com esse `name`."],
  OnPlaceholder: ['OnPlaceholder("$1")', "Elemento com esse `placeholder`."],
  OnText: ['OnText("$1")', "O elemento mais interno que contém o texto."],
  OnSelector: ['OnSelector("$1")', "Seletor CSS qualquer."]
};
const TEST_KEYS = {
  ClickEnter: ["ClickEnter(${1:1})", "Aperta Enter `n` vezes (num formulário, envia)."],
  ClickTab: ["ClickTab(${1:1})", "Aperta Tab `n` vezes (passa o foco ao próximo campo)."],
  ClickEsc: ["ClickEsc(${1:1})", "Aperta Esc `n` vezes."],
  ClickSpace: ["ClickSpace(${1:1})", "Aperta Espaço `n` vezes."],
  ClickKey: ['ClickKey("${1:ArrowDown}", ${2:1})', "Aperta uma tecla qualquer `n` vezes."]
};
const TEST_CLICK = {
  ...TEST_SELECTORS,
  Real: ["Real()", "Clique de mouse de verdade (isTrusted, cai no elemento da frente, não casa :focus-visible). Falha se o elemento está coberto."]
};
const TEST_PAGE_MATCHERS = {
  toBeVisible: ["toBeVisible()", "O elemento existe e está visível."],
  toBeHidden: ["toBeHidden()", "Não existe ou não está visível."],
  toExist: ["toExist()", "O elemento existe."],
  toNotExist: ["toNotExist()", "O elemento não existe."],
  toHaveText: ['toHaveText("$1")', "O texto do elemento é igual ao dado. Aceita RegExp."],
  toContainText: ['toContainText("$1")', "O texto do elemento contém o dado. Aceita RegExp."],
  toHaveValue: ['toHaveValue("$1")', "O `value` do campo é o dado."],
  toHaveAttribute: ['toHaveAttribute("${1:nome}", "${2:valor}")', "Tem o atributo (e o valor, se dado)."],
  toHaveCSS: ['toHaveCSS("${1:border-color}", "${2:red}")', "O estilo calculado é o dado (`red` e `rgb(255, 0, 0)` são iguais)."],
  toHaveCount: ["toHaveCount(${1:1})", "O seletor aparece `n` vezes."],
  toBeEnabled: ["toBeEnabled()", "O campo está habilitado."],
  toBeDisabled: ["toBeDisabled()", "O campo está desabilitado."],
  toBeFocused: ["toBeFocused()", "O elemento tem o foco."],
  toBeOnUrl: ['toBeOnUrl("${1:/}")', "A página está nessa URL (caminho, URL completa ou RegExp). Não usa `.On...`."],
  toHaveTitle: ['toHaveTitle("$1")', "O `<title>` é o dado. Não usa `.On...`."],
  toHaveNoBrokenAssets: ["toHaveNoBrokenAssets()", "Toda imagem carregou e nenhum recurso da página (imagem, CSS, fonte) deu erro HTTP. Não usa `.On...`."],
  toMatchScreenshot: ['toMatchScreenshot("${1:nome}")', "A captura do elemento (ou da página, sem `.On...`) é igual ao baseline em `__screenshots__/`. Opção: `{ maxDiffRatio: 0.001 }`. `pierrot test -u` regrava."]
};
const TEST_VALUE_MATCHERS = {
  toBe: ["toBe($1)", "`Object.is(valor, x)`."],
  toEqual: ["toEqual($1)", "Igual por conteúdo (objetos, listas, datas)."],
  toBeTrue: ["toBeTrue()", "É exatamente `true`."],
  toBeFalse: ["toBeFalse()", "É exatamente `false`."],
  toBeTruthy: ["toBeTruthy()", "É verdadeiro."],
  toBeFalsy: ["toBeFalsy()", "É falso."],
  toBeNull: ["toBeNull()", "É `null`."],
  toBeUndefined: ["toBeUndefined()", "É `undefined`."],
  toBeDefined: ["toBeDefined()", "Não é `undefined`."],
  toBeGreaterThan: ["toBeGreaterThan($1)", "Maior que."],
  toBeLessThan: ["toBeLessThan($1)", "Menor que."],
  toBeGreaterThanOrEqual: ["toBeGreaterThanOrEqual($1)", "Maior ou igual a."],
  toBeLessThanOrEqual: ["toBeLessThanOrEqual($1)", "Menor ou igual a."],
  toHaveLength: ["toHaveLength($1)", "`valor.length === n`."],
  toContain: ["toContain($1)", "Texto ou lista contém o item."],
  toBeInstanceOf: ["toBeInstanceOf($1)", "`valor instanceof C`."],
  toMatch: ["toMatch($1)", "Casa com um RegExp, uma variável `:regex` ou contém o texto."],
  toThrow: ['toThrow("$1")', "`valor` é uma função que lança erro: `expect(() => f()).toThrow(\"msg\")`."]
};
const TEST_REGEX_METHODS = {
  Gen: ["Gen()", "Valor aleatório que casa com o regex."],
  Validate: ["Validate(${1:valor})", "`true` se o valor casa com o regex."]
};
const TEST_TARGET_MEMBERS = {
  Goto: ['Goto("${1:/}")', "Navega para um caminho do site ou uma URL (necessário em rotas dinâmicas)."],
  Resize: ["Resize(${1:375}, ${2:812})", "Muda o tamanho da página (largura, altura opcional) para testar @media. Volta ao padrão a cada teste."],
  file: ["file", "Caminho do arquivo testado."],
  kind: ["kind", "`pierrot`, `html`, `css`, `script` ou `file`."],
  url: ["url", "URL em que o alvo foi aberto."]
};
const GLOBALS = {
  set: "Metadados da página, resolvidos em tempo de compilação.",
  get: "Informações da requisição (`Path`, `Status`, `Dotenv`).",
  client: "Navegação no navegador (`Redirect`).",
  time: "Espera assíncrona (`Sleep`).",
  tauri: "App desktop com Tauri (`Invoke`). As funções Rust vêm de `import { f } from \"@tauri/arquivo.rs\"`."
};
const DIRECTIVES = [
  ["@for", "@for ${1:item} in ${2:items}\n	$0\n@end", "Repete o bloco: `@for x in lista`, `@for i in 0...10` (inclusive) ou `@for 0...10` ou `@for n...10`. Sem lista, `@for` precisa de `@break`."],
  ["@break", "@break ${1:i >= 10}", "Primeira linha de um `@for` sem lista (`i` é o contador): encerra quando a condição é verdadeira."],
  ["@if", "@if ${1:condição}\n	$0\n@endif", "Renderiza o bloco se a condição for verdadeira."],
  ["@else", "@else", "Ramo alternativo do `@if`."],
  ["@end", "@end", "Fecha um `@for` ou `@if`."],
  ["@endif", "@endif", "Fecha um `@if` (equivale a `@end`)."]
];
const DOM_EVENTS = [
  "click",
  "dblclick",
  "input",
  "change",
  "submit",
  "keydown",
  "keyup",
  "keypress",
  "focus",
  "blur",
  "mouseover",
  "mouseout",
  "mouseenter",
  "mouseleave",
  "scroll"
];
function md(text) {
  return new vscode.MarkdownString(text);
}
function scriptBounds(text) {
  const open = /<script>/.exec(text);
  if (!open) return null;
  const start = open.index + open[0].length;
  const end = text.indexOf("<\/script>", start);
  return { start, end: end === -1 ? text.length : end };
}
function styleBlocks(text) {
  const out = [];
  const re = /<style>/g;
  let m;
  while ((m = re.exec(text)) !== null) {
    const start = m.index + m[0].length;
    const close = text.indexOf("</style>", start);
    const end = close === -1 ? text.length : close;
    out.push({ start, end });
    re.lastIndex = end;
  }
  return out;
}
function inStyle(text, offset) {
  return styleBlocks(text).some((b) => offset >= b.start && offset <= b.end);
}
function scriptSource(text) {
  const b = scriptBounds(text);
  return b ? text.slice(b.start, b.end) : "";
}
function componentImports(text) {
  const out = [];
  const re = /import\s*\{([^}]+)\}\s*from\s*["']([^"']+\.pierrot)["']/g;
  let m;
  while ((m = re.exec(scriptSource(text))) !== null) {
    for (const name of m[1].split(",").map((s) => s.trim()).filter(Boolean)) {
      out.push({ name, file: m[2] });
    }
  }
  return out;
}
function componentProps(docUri, file) {
  try {
    const abs = path.resolve(path.dirname(docUri.fsPath), file);
    const src = scriptSource(fs.readFileSync(abs, "utf8"));
    const props = [];
    const re = /^\s*let\s+(\w+)\s*(?::\s*([^=;\n]+?))?\s*(?:;|$)/gm;
    let m;
    while ((m = re.exec(src)) !== null) props.push({ name: m[1], type: (m[2] || "").trim() });
    return props;
  } catch {
    return [];
  }
}
function tsImportsOf(text) {
  const out = [];
  const re = /import\s*\{([^}]*)\}\s*from\s*["']([^"']+\.(?:ts|js|mjs))["']/g;
  let m;
  while ((m = re.exec(scriptSource(text))) !== null) {
    for (const part of m[1].split(",").map((x) => x.trim()).filter(Boolean)) {
      const [orig, alias] = part.replace(/^type\s+/, "").split(/\s+as\s+/);
      out.push({ name: alias || orig, orig, file: m[2] });
    }
  }
  return out;
}
function tsExports(docUri, file) {
  let src;
  try {
    src = fs.readFileSync(path.resolve(path.dirname(docUri.fsPath), file), "utf8");
  } catch {
    return [];
  }
  const out = /* @__PURE__ */ new Map();
  const put = (name, kind, sig) => out.set(name, { name, kind, sig });
  let m;
  const fn = /export\s+(?:async\s+)?function\s*\*?\s*(\w+)\s*(<[^>]*>)?\s*\(([^)]*)\)\s*(?::\s*([^{;\n]+))?/g;
  while ((m = fn.exec(src)) !== null) put(m[1], K.Function, `(${m[3].trim()})` + (m[4] ? `: ${m[4].trim()}` : ""));
  const cv = /export\s+(?:const|let|var)\s+(\w+)\s*(?::\s*([^=;\n]+?))?\s*=/g;
  while ((m = cv.exec(src)) !== null) {
    const rest = src.slice(cv.lastIndex, cv.lastIndex + 300);
    const arrow = /^\s*(?:async\s*)?(\([^)]*\)|\w+)\s*(?::\s*([^=]+?))?\s*=>/.exec(rest);
    const fexp = /^\s*(?:async\s*)?function\s*\*?\s*\w*\s*(\([^)]*\))\s*(?::\s*([^{]+))?/.exec(rest);
    const f = arrow || fexp;
    if (f) {
      const params = f[1].startsWith("(") ? f[1] : `(${f[1]})`;
      put(m[1], K.Function, params + (f[2] ? `: ${f[2].trim()}` : ""));
    } else {
      put(m[1], K.Variable, m[2] ? m[2].trim() : "");
    }
  }
  const cls = /export\s+(?:abstract\s+)?class\s+(\w+)/g;
  while ((m = cls.exec(src)) !== null) put(m[1], K.Class, "class");
  const ty = /export\s+(?:type|interface|enum)\s+(\w+)/g;
  while ((m = ty.exec(src)) !== null) put(m[1], K.Interface, "tipo");
  const list = /export\s*\{([^}]*)\}/g;
  while ((m = list.exec(src)) !== null) {
    for (const part of m[1].split(",").map((x) => x.trim()).filter(Boolean)) {
      const [orig, alias] = part.split(/\s+as\s+/);
      if (!out.has(alias || orig)) put(alias || orig, out.get(orig) ? out.get(orig).kind : K.Variable, out.get(orig) ? out.get(orig).sig : "");
    }
  }
  return [...out.values()];
}
function importedSymbols(docUri, text) {
  const syms = [];
  for (const imp of tsImportsOf(text)) {
    const ex = tsExports(docUri, imp.file).find((e) => e.name === imp.orig);
    syms.push({ name: imp.name, kind: ex ? ex.kind : K.Variable, sig: ex ? ex.sig : "", file: imp.file });
  }
  return syms;
}
function scriptSymbols(text, docUri) {
  const src = scriptSource(text);
  const vars = [];
  const funcs = [];
  let m;
  const varRe = /^\s*(?:let|const|var)\s+(\w+)\s*(?::\s*([^=;\n]+?))?\s*(=|;|$)/gm;
  while ((m = varRe.exec(src)) !== null) {
    vars.push({ name: m[1], type: (m[2] || "").trim(), isProp: m[3] !== "=" });
  }
  const fnRe = /^\s*(?:async\s+)?function\s+(\w+)\s*\(([^)]*)\)/gm;
  while ((m = fnRe.exec(src)) !== null) funcs.push({ name: m[1], params: m[2].trim() });
  if (docUri) {
    for (const i of importedSymbols(docUri, text)) {
      if (i.kind === K.Function) funcs.push({ name: i.name, params: i.sig.replace(/^\(|\).*$/g, ""), imported: i.file });
      else vars.push({ name: i.name, type: i.sig, isProp: false, imported: i.file });
    }
  }
  return { vars, funcs };
}
function members(table, kind) {
  return Object.entries(table).map(([name, [snippet, doc]]) => {
    const item = new vscode.CompletionItem(name, kind);
    item.insertText = new vscode.SnippetString(snippet);
    item.documentation = md(doc);
    return item;
  });
}
function varItems(syms) {
  const items = [];
  for (const v of syms.vars) {
    const item = new vscode.CompletionItem(v.name, K.Variable);
    item.detail = (v.isProp ? "prop" : "let") + (v.type ? `: ${v.type}` : "");
    items.push(item);
  }
  return items;
}
function funcItems(syms) {
  return syms.funcs.map((f) => {
    const item = new vscode.CompletionItem(f.name, K.Function);
    item.detail = `(${f.params})`;
    return item;
  });
}
function pathItems(doc, partial, range) {
  const slash = partial.lastIndexOf("/");
  const dirPart = slash === -1 ? "" : partial.slice(0, slash + 1);
  const base = path.resolve(path.dirname(doc.uri.fsPath), dirPart || ".");
  let entries;
  try {
    entries = fs.readdirSync(base, { withFileTypes: true });
  } catch {
    return [];
  }
  const wanted = /\.(pierrot|css|ts|js)$/;
  const items = [];
  for (const e of entries) {
    if (e.name === "node_modules" || e.name.startsWith(".")) continue;
    if (!e.isDirectory() && !wanted.test(e.name)) continue;
    const item = new vscode.CompletionItem(e.name, e.isDirectory() ? K.Folder : K.File);
    item.range = range;
    if (e.isDirectory()) {
      item.insertText = e.name + "/";
      item.command = { command: "editor.action.triggerSuggest", title: "" };
    }
    items.push(item);
  }
  if (slash === -1) {
    for (const [label, ins] of [["./", "./"], ["../", "../"]]) {
      const item = new vscode.CompletionItem(label, K.Folder);
      item.insertText = ins;
      item.range = range;
      item.command = { command: "editor.action.triggerSuggest", title: "" };
      items.push(item);
    }
  }
  return items;
}
function projectLibs(docUri) {
  let dir = path.dirname(docUri.fsPath);
  for (let i = 0; i < 8; i++) {
    try {
      const cfg = JSON.parse(fs.readFileSync(path.join(dir, "settings.json"), "utf8"));
      return (Array.isArray(cfg.lib) ? cfg.lib : []).filter((l) => typeof l === "string" && !/\sindirect$/.test(l)).map((l) => /^(.+)@([^@\[]+)\[/.exec(l)).filter(Boolean).map((m) => ({ name: m[1], version: m[2] }));
    } catch {
    }
    const up = path.dirname(dir);
    if (up === dir) break;
    dir = up;
  }
  return [];
}
function isTestDoc(doc) {
  return doc.uri.path.endsWith("_test.pierrot");
}
function regexVars(text) {
  const out = [];
  const re = /\b(?:var|let|const)\s+(\w+)\s*:\s*regex\b/g;
  let m;
  while ((m = re.exec(scriptSource(text))) !== null) out.push(m[1]);
  return out;
}
function testTargetParams(text) {
  const out = [];
  const re = /(?:^|\n)\s*(?:export\s+)?(?:async\s+)?function\s+\w+\s*\(\s*(\w+)/g;
  let m;
  while ((m = re.exec(scriptSource(text))) !== null) out.push(m[1]);
  return out;
}
const CALL = "(?:[^()]|\\([^()]*\\))*";
const reTestChain = new RegExp("\\b(writte|click|hover|focus|expect)\\((" + CALL + ")\\)((?:\\.\\w+\\(" + CALL + "\\))*)\\.(\\w*)$");
function methodItems(table) {
  return members(table, K.Method);
}
// Completa a API de teste (arquivos *_test.pierrot). Devolve null quando o
// contexto não é dela e o completar normal deve seguir.
function completeTest(doc, linePrefix, text) {
  if (/\bexpect\((?:[^()]|\([^()]*\))+\)\.not\.\w*$/.test(linePrefix)) return methodItems(TEST_VALUE_MATCHERS);
  const chain = reTestChain.exec(linePrefix);
  if (chain) {
    const [, root, arg, rest] = chain;
    if (root === "writte") return methodItems({ ...TEST_SELECTORS, ...TEST_KEYS });
    if (root === "click") return methodItems(TEST_CLICK);
    if (root === "hover" || root === "focus") return methodItems(TEST_SELECTORS);
    if (arg.trim() === "") return rest ? methodItems(TEST_SELECTORS) : methodItems(TEST_PAGE_MATCHERS);
    const items = methodItems(TEST_VALUE_MATCHERS);
    const not = new vscode.CompletionItem("not", K.Property);
    not.documentation = md("Nega o matcher: `expect(x).not.toBe(1)`.");
    return rest ? [] : [not, ...items];
  }
  const owner = /\b(\w+)\.\w*$/.exec(linePrefix);
  if (owner) {
    if (owner[1] === "get") return methodItems(TEST_GET);
    if (regexVars(text).includes(owner[1])) return methodItems(TEST_REGEX_METHODS);
    if (testTargetParams(text).includes(owner[1])) return methodItems(TEST_TARGET_MEMBERS);
  }
  if (/\b(?:var|let|const)\s+\w+\s*:\s*\w*$/.test(linePrefix)) {
    const item = new vscode.CompletionItem("regex", K.Keyword);
    item.detail = "tipo de arquivo de teste";
    item.documentation = md('Recebe uma string literal com o padrão e ganha os métodos `Gen()` e `Validate(valor)`: `var email:regex = "[a-z]+"`.');
    const merge = [item];
    merge.merge = true;
    return merge;
  }
  return null;
}
function completeScript(doc, pos, linePrefix, text) {
  const imp = /\bimport\s+(?:\{[^}]*\}\s+from\s+)?(["'])([^"']*)$/.exec(linePrefix);
  if (imp && !imp[2].startsWith(".")) {
    const from = pos.translate(0, -imp[2].length);
    return projectLibs(doc.uri).map(({ name, version }) => {
      const item = new vscode.CompletionItem(name, K.Module);
      item.detail = `lib ${version}`;
      item.range = new vscode.Range(from, pos);
      item.documentation = md("Instalada com `pierrot get`; fica em `~/pierrot/pkg/mod`.");
      return item;
    }).concat(pathItems(doc, imp[2], new vscode.Range(from, pos)), rustPathItems(doc, new vscode.Range(from, pos)));
  }
  if (imp) {
    const partial = imp[2];
    const from = pos.translate(0, -(partial.length - (partial.lastIndexOf("/") + 1)));
    return pathItems(doc, partial, new vscode.Range(from, pos));
  }
  const chained = /\b(client\.Redirect|time\.Sleep)\([^)]*\)\.\w*$/.exec(linePrefix);
  if (chained) {
    if (chained[1] === "client.Redirect") {
      const item = new vscode.CompletionItem("newTab", K.Method);
      item.insertText = new vscode.SnippetString("newTab()");
      item.documentation = md("Abre a URL em uma nova aba.");
      return [item];
    }
    return Object.entries(TIME_UNITS).map(([u, label]) => {
      const item = new vscode.CompletionItem(u, K.Method);
      item.insertText = new vscode.SnippetString(`${u}()`);
      item.documentation = md(`Unidade: ${label}.`);
      return item;
    });
  }
  const braces = /\bimport\s*\{[^}]*$/.exec(linePrefix);
  if (braces) {
    const after = doc.lineAt(pos).text.slice(pos.character);
    const rs = /\}\s*from\s*["']@tauri\/([^"']+\.rs)["']/.exec(after);
    if (rs) return rustExportItems(doc, rs[1]);
    const comp2 = /\}\s*from\s*["']([^"']+)\.pierrot["']/.exec(after);
    if (comp2) {
      const base = path.basename(comp2[1]);
      const name = base.replace(/(?:^|[-_ .]+)(\w)/g, (_, c) => c.toUpperCase());
      const item = new vscode.CompletionItem(name, K.Class);
      item.detail = comp2[1] + ".pierrot";
      item.documentation = md("Componente. Use como `<" + name + " />`.");
      return [item];
    }
    const from = /\}\s*from\s*["']([^"']+\.(?:ts|js|mjs))["']/.exec(after);
    if (!from) return [];
    return tsExports(doc.uri, from[1]).map((e) => {
      const item = new vscode.CompletionItem(e.name, e.kind);
      item.detail = e.sig;
      return item;
    });
  }
  const comp = /\bset\.(?:Default|Fallback)\(\s*\w*$/.exec(linePrefix);
  if (comp) {
    return componentImports(text).map((c) => {
      const item = new vscode.CompletionItem(c.name, K.Class);
      item.detail = c.file;
      return item;
    });
  }
  const member = /\b(set|get|client|time|tauri)\.\w*$/.exec(linePrefix);
  if (member) {
    const table = { set: SET, get: isTestDoc(doc) ? TEST_GET : GET, client: CLIENT, time: TIME, tauri: TAURI }[member[1]];
    return members(table, K.Method);
  }
  if (/\.\w*$/.test(linePrefix)) return [];
  const imported = importedSymbols(doc.uri, text).map((i) => {
    const item = new vscode.CompletionItem(i.name, i.kind);
    item.detail = i.sig;
    item.documentation = md(`importado de \`${i.file}\``);
    return item;
  });
  const globals = isTestDoc(doc) ? Object.entries(TEST_GLOBALS).map(([name, [d, snippet]]) => {
    const item = new vscode.CompletionItem(name, snippet ? K.Function : K.Module);
    if (snippet) item.insertText = new vscode.SnippetString(snippet);
    item.documentation = md(d);
    return item;
  }) : Object.entries(GLOBALS).map(([name, d]) => {
    const item = new vscode.CompletionItem(name, K.Module);
    item.documentation = md(d);
    return item;
  });
  return [...imported, ...globals];
}
function openTag(text, offset) {
  const lt = text.lastIndexOf("<", offset - 1);
  if (lt === -1) return null;
  const chunk = text.slice(lt, offset);
  if (/^<\w*$/.test(chunk)) return null;
  return /[>]/.test(chunk.replace(/=>/g, "").replace(/\{[^}]*\}/g, "")) ? null : chunk;
}
function projectMain(docUri) {
  let dir = path.dirname(docUri.fsPath);
  for (let i = 0; i < 8; i++) {
    try {
      const cfg = JSON.parse(fs.readFileSync(path.join(dir, "settings.json"), "utf8"));
      return path.resolve(dir, cfg && cfg.dev && cfg.dev.entry || "./src/main.pierrot");
    } catch {
    }
    const up = path.dirname(dir);
    if (up === dir) break;
    dir = up;
  }
  return null;
}
function flatI18n(v, prefix, out) {
  if (v && typeof v === "object") {
    for (const [k, x] of Object.entries(v)) flatI18n(x, prefix ? `${prefix}.${k}` : k, out);
  } else if (prefix && v !== null && v !== void 0) {
    out[prefix] = String(v);
  }
  return out;
}
function i18nLangs(docUri) {
  const main = projectMain(docUri);
  if (!main) return null;
  let src;
  try {
    src = fs.readFileSync(main, "utf8");
  } catch {
    return null;
  }
  const m = /^\s*set\.I18N\(\s*"([^"]+)"\s*\)/m.exec(src);
  if (!m) return null;
  const dir = path.resolve(path.dirname(main), m[1]);
  let files;
  try {
    files = fs.readdirSync(dir).sort();
  } catch {
    return null;
  }
  const langs = [];
  for (const f of files) {
    if (!/\.json$/i.test(f)) continue;
    try {
      langs.push({ name: f.replace(/\.json$/i, ""), table: flatI18n(JSON.parse(fs.readFileSync(path.join(dir, f), "utf8")), "", {}) });
    } catch {
    }
  }
  return langs.length ? langs : null;
}
const I18N_KEY_AT = /(?:\$\{|=\{)\s*i18n\.([\w.-]*)$/;
function i18nItems(doc, pos, linePrefix) {
  const m = I18N_KEY_AT.exec(linePrefix);
  const langs = m && i18nLangs(doc.uri);
  if (!langs) return null;
  const partial = m[1];
  const dot = partial.lastIndexOf(".");
  const prefix = dot < 0 ? "" : partial.slice(0, dot + 1);
  const typed = partial.slice(dot + 1);
  const segs = new Map();
  for (const l of langs) {
    for (const [key, value] of Object.entries(l.table)) {
      if (!key.startsWith(prefix)) continue;
      const rest = key.slice(prefix.length);
      const seg = rest.split(".")[0];
      const e = segs.get(seg) || { group: false, values: {} };
      if (rest.includes(".")) e.group = true;
      else e.values[l.name] = value;
      segs.set(seg, e);
    }
  }
  const range = new vscode.Range(pos.translate(0, -typed.length), pos);
  const code = (v) => "`" + String(v).replace(/`/g, "'").replace(/\s+/g, " ") + "`";
  const items = [];
  for (const [seg, e] of segs) {
    const item = new vscode.CompletionItem(seg, e.group ? K.Module : K.Text);
    item.range = range;
    if (e.group) {
      item.insertText = seg + ".";
      item.detail = "grupo";
      item.command = { command: "editor.action.triggerSuggest", title: "" };
    } else {
      const have = Object.keys(e.values);
      const missing = langs.map((l) => l.name).filter((n) => !have.includes(n));
      item.detail = e.values[have[0]];
      const lines = have.map((n) => `**${n}**: ${code(e.values[n])}`);
      if (missing.length) lines.push(`⚠ falta em: ${missing.map((n) => "`" + n + ".json`").join(", ")}`);
      item.documentation = md(lines.join("  \n"));
    }
    items.push(item);
  }
  return items;
}
function completeTemplate(doc, pos, linePrefix, text, offset) {
  const syms = scriptSymbols(text, doc.uri);
  const ev = /@(\w+)=\{(\w*)$/.exec(linePrefix);
  if (ev) return ev[1] === "bind" ? varItems(syms) : funcItems(syms);
  const keys = i18nItems(doc, pos, linePrefix);
  if (keys) return keys;
  if (/\$\{[^}]*$/.test(linePrefix) || /(?:^|[^$@\w])\{[^}]*$/.test(linePrefix)) {
    const extra = [];
    if (i18nLangs(doc.uri)) {
      const i18n = new vscode.CompletionItem("i18n", K.Module);
      i18n.insertText = "i18n.";
      i18n.detail = "traduções (set.I18N)";
      i18n.documentation = md("Texto do idioma da p\u00E1gina, vindo dos `.json` de `set.I18N`: `${i18n.chave}`.");
      i18n.command = { command: "editor.action.triggerSuggest", title: "" };
      extra.push(i18n);
    }
    return [...varItems(syms), ...funcItems(syms), ...extra];
  }
  if (/^\s*@\w*$/.test(linePrefix)) {
    const at = pos.translate(0, -(linePrefix.length - linePrefix.indexOf("@")));
    return DIRECTIVES.map(([label, snippet, doc2]) => {
      const item = new vscode.CompletionItem(label, K.Keyword);
      item.insertText = new vscode.SnippetString(snippet);
      item.range = new vscode.Range(at, pos);
      item.documentation = md(doc2);
      return item;
    });
  }
  const tag = openTag(text, offset);
  if (tag) {
    const items = [];
    const name = /^<(\w+)/.exec(tag);
    const wordStart = /@\w*$/.exec(linePrefix);
    if (wordStart) {
      const range = new vscode.Range(pos.translate(0, -wordStart[0].length), pos);
      for (const e of DOM_EVENTS) {
        const item = new vscode.CompletionItem(`@${e}`, K.Event);
        item.insertText = new vscode.SnippetString(`@${e}={\${1:handler}}`);
        item.range = range;
        item.documentation = md(`Evento DOM \`${e}\`. Chama a função e repinta o estado.`);
        items.push(item);
      }
      const bind = new vscode.CompletionItem("@bind", K.Event);
      bind.insertText = new vscode.SnippetString("@bind={${1:variavel}}");
      bind.range = range;
      bind.documentation = md("Binding de mão dupla em `<input>` ou `<textarea>`.");
      items.push(bind);
    }
    if (name && /^[A-Z]/.test(name[1]) && !wordStart) {
      const imp = componentImports(text).find((c) => c.name === name[1]);
      if (imp) {
        for (const p of componentProps(doc.uri, imp.file)) {
          const item = new vscode.CompletionItem(p.name, K.Property);
          item.detail = p.type ? `prop: ${p.type}` : "prop";
          item.insertText = new vscode.SnippetString(/^Ref</.test(p.type) ? `${p.name}={$1}` : `${p.name}="$1"`);
          items.push(item);
        }
      }
    }
    return items;
  }
  const lt = /<(\w*)$/.exec(linePrefix);
  if (lt) {
    const items = [];
    const page = new vscode.CompletionItem("Page", K.Class);
    page.insertText = new vscode.SnippetString("Page />");
    page.detail = "layout";
    page.documentation = md("Ponto do layout (`main.pierrot`) onde a página da rota é injetada.");
    items.push(page);
    for (const c of componentImports(text)) {
      const props = componentProps(doc.uri, c.file);
      const attrs = props.map((p, i) => /^Ref</.test(p.type) ? ` ${p.name}={$${i + 1}}` : ` ${p.name}="$${i + 1}"`).join("");
      const item = new vscode.CompletionItem(c.name, K.Class);
      item.insertText = new vscode.SnippetString(`${c.name}${attrs} />`);
      item.detail = c.file;
      item.documentation = md(props.length ? "Props: " + props.map((p) => `\`${p.name}\``).join(", ") : "Sem props.");
      items.push(item);
    }
    return items;
  }
  return [];
}
const HTML_SCHEME = "pierrot-html";
const CSS_SCHEME = "pierrot-css";
const TS_DECLS = `
type Ref<T> = T;
declare const set: { Title(v: string): void; Description(v: string): void; Charset(v: string): void; Icon(path: string): void; Robots(path: string): void; Llms(path: string): void; Sitemap(path: string): void; I18N(dir: string): void; Default(c: unknown): void; Fallback(c: unknown): void };
declare const get: { Path(n: number): string; Param(name: string): string; Status(): string; Dotenv(name: string): string };
declare const client: { Redirect(url: string): { newTab(): void } };
declare const tauri: { Invoke<T = any>(command: string, args?: Record<string, unknown>): Promise<T> };
declare const time: { Sleep(n: number): { msec(): Promise<void>; sec(): Promise<void>; min(): Promise<void>; hr(): Promise<void>; day(): Promise<void>; week(): Promise<void>; month(): Promise<void>; year(): Promise<void> } };
`;
function blank(s) {
  return s.replace(/[^\n\r]/g, " ");
}
function tsView(text) {
  const b = scriptBounds(text);
  if (!b) return blank(text) + TS_DECLS;
  // import { f } from "@tauri/x.rs" -> as declarações geradas em ./rust/x.ts (ao lado do arquivo virtual)
  const script = text.slice(b.start, b.end).replace(/(["'])@tauri\/([^"']+?)\.rs\1/g, (_m, q, p) => q + "./rust/" + p + q);
  return blank(text.slice(0, b.start)) + script + blank(text.slice(b.end)) + TS_DECLS;
}
function blankBraces(s) {
  let out = "";
  let depth = 0;
  for (let i = 0; i < s.length; i++) {
    const c = s[i];
    if (depth === 0 && c === "$" && s[i + 1] === "{") {
      out += " ";
    } else if (c === "{") {
      depth++;
      out += " ";
    } else if (c === "}" && depth > 0) {
      depth--;
      out += " ";
    } else {
      out += depth > 0 && c !== "\n" && c !== "\r" ? " " : c;
    }
  }
  return out;
}
function cssView(text) {
  let out = blank(text);
  for (const b of styleBlocks(text)) out = out.slice(0, b.start) + text.slice(b.start, b.end) + out.slice(b.end);
  return out;
}
function htmlView(text) {
  for (const b of styleBlocks(text)) text = text.slice(0, b.start) + blank(text.slice(b.start, b.end)) + text.slice(b.end);
  const b = scriptBounds(text);
  const hide = (t) => blankBraces(
    t.replace(/^[ \t]*@(?:for|if|else|endif|end|break)\b.*$/gm, (m) => blank(m)).replace(/^[ \t]*\/\/.*$/gm, (m) => blank(m)).replace(/@\w+=/g, (m) => blank(m))
  );
  if (!b) return hide(text);
  return hide(text.slice(0, b.start)) + blank(text.slice(b.start, b.end)) + hide(text.slice(b.end));
}
// ---- Rust (Tauri): `pierrot tauri types` gera as declarações dos comandos e tipos ----
function projectRoot(dir) {
  for (let i = 0; i < 8; i++) {
    for (const n of ["settings.json", "settings.yaml", "settings.yml", "settings.xml"]) {
      if (fs.existsSync(path.join(dir, n))) return dir;
    }
    const up = path.dirname(dir);
    if (up === dir) break;
    dir = up;
  }
  return null;
}
function listRs(src) {
  const out = [];
  const walk = (d, rel) => {
    let entries;
    try {
      entries = fs.readdirSync(d, { withFileTypes: true });
    } catch {
      return;
    }
    for (const e of entries) {
      if (e.isDirectory()) walk(path.join(d, e.name), rel + e.name + "/");
      else if (e.name.endsWith(".rs")) out.push(rel + e.name);
    }
  };
  walk(src, "");
  return out;
}
function rustSignature(src) {
  return listRs(src).map((rel) => {
    try {
      return rel + ":" + fs.statSync(path.join(src, rel)).mtimeMs;
    } catch {
      return rel;
    }
  }).join(";");
}
function rootKey(root) {
  return require("crypto").createHash("sha1").update(root).digest("hex").slice(0, 12);
}
const rustState = /* @__PURE__ */ new Map();
function runTypes(root) {
  return new Promise((resolve) => {
    let out = "";
    let done = false;
    const finish = (v) => {
      if (!done) {
        done = true;
        resolve(v);
      }
    };
    let child;
    try {
      child = spawn(pierrotBin(), ["tauri", "types"], { cwd: root });
    } catch {
      return finish(null);
    }
    const timer = setTimeout(() => {
      child.kill();
      finish(null);
    }, 15000);
    child.stdout.on("data", (d) => out += d);
    child.on("error", () => {
      clearTimeout(timer);
      finish(null);
    });
    child.on("close", () => {
      clearTimeout(timer);
      try {
        finish(JSON.parse(out));
      } catch {
        finish(null);
      }
    });
  });
}
const virtualFiles = /* @__PURE__ */ new Map();
async function putVirtual(file, content) {
  fs.mkdirSync(path.dirname(file), { recursive: true });
  let vd = virtualFiles.get(file);
  if (!vd || vd.isClosed) {
    fs.writeFileSync(file, content);
    vd = await vscode.workspace.openTextDocument(vscode.Uri.file(file));
    virtualFiles.set(file, vd);
  }
  if (vd.getText() !== content) {
    const edit = new vscode.WorkspaceEdit();
    edit.replace(vd.uri, new vscode.Range(vd.positionAt(0), vd.positionAt(vd.getText().length)), content);
    await vscode.workspace.applyEdit(edit);
    await vd.save();
  }
}
// Garante que as declarações dos .rs do projeto estão em TS_DIR/<projeto>/rust (refeitas quando um .rs muda).
async function ensureRust(doc) {
  try {
    const root = projectRoot(path.dirname(doc.uri.fsPath));
    if (!root) return null;
    const src = path.join(root, "src-tauri", "src");
    if (!fs.existsSync(src)) {
      rustState.delete(root);
      return null;
    }
    const sig = rustSignature(src);
    let st = rustState.get(root);
    if (!st || st.sig !== sig) {
      st = { sig, data: null };
      st.ready = (async () => {
        const data = await runTypes(root);
        if (data && data.files) {
          st.data = data;
          const dir = path.join(TS_DIR, rootKey(root), "rust");
          for (const [name, content] of Object.entries(data.files)) await putVirtual(path.join(dir, name), content);
        }
        return st;
      })();
      rustState.set(root, st);
    }
    return await st.ready;
  } catch {
    return null;
  }
}
function rustModules(doc) {
  const root = projectRoot(path.dirname(doc.uri.fsPath));
  const st = root && rustState.get(root);
  return st && st.data ? st.data.modules || {} : {};
}
function rustPathItems(doc, range) {
  const root = projectRoot(path.dirname(doc.uri.fsPath));
  if (!root) return [];
  return listRs(path.join(root, "src-tauri", "src")).map((rel) => {
    const item = new vscode.CompletionItem("@tauri/" + rel, K.File);
    item.range = range;
    item.detail = "arquivo Rust (src-tauri/src/" + rel + ")";
    return item;
  });
}
function rustExportItems(doc, rel) {
  return (rustModules(doc)[rel] || []).map((e) => {
    const item = new vscode.CompletionItem(e.name, e.kind === "function" ? K.Function : K.Interface);
    item.detail = e.kind === "function" ? e.name + e.detail : e.detail;
    item.documentation = md(e.kind === "function" ? "`#[tauri::command]` em `" + rel + "`." : "Tipo do Rust em `" + rel + "` (struct/enum com serde).");
    return item;
  });
}
const rustDefinition = {
  provideDefinition(doc, pos) {
    const range = doc.getWordRangeAtPosition(pos, /[A-Za-z_$][\w$]*/);
    const root = projectRoot(path.dirname(doc.uri.fsPath));
    if (!range || !root) return void 0;
    const word = doc.getText(range);
    const re = /import\s*\{([^}]*)\}\s*from\s*["']@tauri\/([^"']+\.rs)["']/g;
    const text = doc.getText();
    let m;
    while (m = re.exec(text)) {
      const names = m[1].split(",").map((n) => n.trim().split(/\s+as\s+/));
      const hit = names.find(([orig, local]) => (local || orig) === word);
      if (!hit) continue;
      const file = path.join(root, "src-tauri", "src", m[2]);
      let src;
      try {
        src = fs.readFileSync(file, "utf8");
      } catch {
        return void 0;
      }
      const found = new RegExp("\\b(?:fn|struct|enum)\\s+" + hit[0] + "\\b").exec(src);
      if (!found) return new vscode.Location(vscode.Uri.file(file), new vscode.Position(0, 0));
      const before = src.slice(0, found.index);
      const line = before.split("\n").length - 1;
      return new vscode.Location(vscode.Uri.file(file), new vscode.Position(line, found.index - (before.lastIndexOf("\n") + 1)));
    }
    return void 0;
  }
};
const TS_DIR = path.join(require("os").tmpdir(), "pierrot-ts-view");
const tsDocs = /* @__PURE__ */ new Map();
const tsBusy = /* @__PURE__ */ new Map();
function tsFile(doc) {
  const key = doc.uri.toString();
  const hash = require("crypto").createHash("sha1").update(key).digest("hex").slice(0, 12);
  const root = projectRoot(path.dirname(doc.uri.fsPath)) || "_solto";
  return path.join(TS_DIR, rootKey(root), hash + ".ts");
}
async function tsDocNow(doc) {
  await ensureRust(doc);
  const content = tsView(doc.getText());
  const key = doc.uri.toString();
  let vd = tsDocs.get(key);
  if (!vd || vd.isClosed) {
    const file = tsFile(doc);
    fs.mkdirSync(TS_DIR, { recursive: true });
    fs.writeFileSync(file, content);
    vd = await vscode.workspace.openTextDocument(vscode.Uri.file(file));
    tsDocs.set(key, vd);
  }
  if (vd.getText() !== content) {
    const edit = new vscode.WorkspaceEdit();
    edit.replace(vd.uri, new vscode.Range(vd.positionAt(0), vd.positionAt(vd.getText().length)), content);
    await vscode.workspace.applyEdit(edit);
    await vd.save();
  }
  return vd;
}
function tsDoc(doc) {
  const key = doc.uri.toString();
  const run = (tsBusy.get(key) || Promise.resolve()).catch(() => {}).then(() => tsDocNow(doc));
  tsBusy.set(key, run);
  return run;
}
function cssUri(doc) {
  return vscode.Uri.from({ scheme: CSS_SCHEME, path: "/" + path.basename(doc.uri.path) + ".css", query: doc.uri.toString() });
}
function htmlUri(doc) {
  return vscode.Uri.from({ scheme: HTML_SCHEME, path: "/" + path.basename(doc.uri.path) + ".html", query: doc.uri.toString() });
}
async function forwardCompletion(doc, pos, region, trigger) {
  try {
    const target = region === "ts" ? (await tsDoc(doc)).uri : region === "css" ? cssUri(doc) : htmlUri(doc);
    const list = await vscode.commands.executeCommand("vscode.executeCompletionItemProvider", target, pos, trigger);
    return list ? list.items : [];
  } catch {
    return [];
  }
}
async function forwardHover(doc, pos, region) {
  try {
    const target = region === "ts" ? (await tsDoc(doc)).uri : region === "css" ? cssUri(doc) : htmlUri(doc);
    const hovers = await vscode.commands.executeCommand("vscode.executeHoverProvider", target, pos);
    return hovers && hovers[0];
  } catch {
    return void 0;
  }
}
function pierrotOnlyScript(linePrefix) {
  return /\bimport\s+(?:\{[^}]*\}\s+from\s+)?["'][^"']*$/.test(linePrefix) || /\bimport\s*\{[^}]*$/.test(linePrefix) || /\b(client\.Redirect|time\.Sleep)\([^)]*\)\.\w*$/.test(linePrefix) || /\bset\.(?:Default|Fallback)\(\s*\w*$/.test(linePrefix) || /\b(set|get|client|time|tauri)\.\w*$/.test(linePrefix);
}
function pierrotOnlyTemplate(linePrefix) {
  return /@(\w+)=\{(\w*)$/.test(linePrefix) || /\$\{[^}]*$/.test(linePrefix) || /(?:^|[^$@\w])\{[^}]*$/.test(linePrefix) || /^\s*@\w*$/.test(linePrefix);
}
const VOID_TAGS = /* @__PURE__ */ new Set(["area", "base", "br", "col", "embed", "hr", "img", "input", "link", "meta", "param", "source", "track", "wbr"]);
function autoCloseTag(e) {
  const doc = e.document;
  if (doc.languageId !== "pierrot" || e.contentChanges.length !== 1) return;
  const ch = e.contentChanges[0];
  if (ch.text !== ">" || ch.rangeLength !== 0) return;
  const editor = vscode.window.activeTextEditor;
  if (!editor || editor.document !== doc) return;
  const text = doc.getText();
  const offset = doc.offsetAt(ch.range.start) + 1;
  const lt = text.lastIndexOf("<", offset - 2);
  if (lt === -1) return;
  const chunk = text.slice(lt, offset - 1);
  const m = /^<([a-z][\w-]*)(?=[\s/>]|$)/.exec(chunk);
  if (!m || chunk.endsWith("/") || chunk.includes(">")) return;
  const name = m[1];
  if (VOID_TAGS.has(name.toLowerCase())) return;
  const open = (chunk.match(/\{/g) || []).length, close = (chunk.match(/\}/g) || []).length;
  if (open !== close) return;
  const b = scriptBounds(text);
  if (b && name !== "script" && lt >= b.start && lt <= b.end) return;
  if (name !== "style" && inStyle(text, lt)) return;
  if (text.slice(offset).startsWith("</" + name)) return;
  editor.insertSnippet(new vscode.SnippetString("$0</" + name + ">"), doc.positionAt(offset), { undoStopBefore: false, undoStopAfter: false });
}
const { spawn } = require("child_process");
let pierrotMissingWarned = false;
function pierrotBin() {
  return vscode.workspace.getConfiguration("pierrot").get("path") || "pierrot";
}
// Roda `pierrot check --stdin --json` com o texto do editor (mesmo sem salvar).
// Devolve a lista de erros, ou null se o pierrot não pôde ser executado.
function runCheck(doc) {
  return new Promise((resolve) => {
    let out = "";
    let done = false;
    const finish = (v) => {
      if (!done) {
        done = true;
        resolve(v);
      }
    };
    let child;
    try {
      child = spawn(pierrotBin(), ["check", "--stdin", "--json", doc.uri.fsPath], { cwd: path.dirname(doc.uri.fsPath) });
    } catch {
      return finish(null);
    }
    const timer = setTimeout(() => {
      child.kill();
      finish(null);
    }, 10000);
    child.stdout.on("data", (d) => out += d);
    child.on("error", (e) => {
      clearTimeout(timer);
      if (e && e.code === "ENOENT" && !pierrotMissingWarned) {
        pierrotMissingWarned = true;
        vscode.window.showWarningMessage('Não encontrei o comando "pierrot": os erros de sintaxe não aparecem no editor. Instale-o (make install) ou aponte para ele em "pierrot.path".');
      }
      finish(null);
    });
    child.on("close", () => {
      clearTimeout(timer);
      try {
        finish(JSON.parse(out));
      } catch {
        finish(null);
      }
    });
    child.stdin.on("error", () => {
    });
    child.stdin.end(doc.getText());
  });
}
// coluna em bytes (UTF-8) -> caractere do VS Code (UTF-16)
function utf16Col(lineText, byteCol) {
  return Buffer.from(lineText, "utf8").subarray(0, byteCol).toString("utf8").length;
}
function diagnosticsFrom(doc, list) {
  return list.filter((d) => d.line >= 1 && d.line <= doc.lineCount).map((d) => {
    const line = doc.lineAt(d.line - 1);
    const start = utf16Col(line.text, Math.max(d.col - 1, 0));
    const end = d.len > 0 ? start + utf16Col(line.text.slice(start), d.len) : start;
    const range = end > start ? new vscode.Range(d.line - 1, start, d.line - 1, end) : doc.getWordRangeAtPosition(new vscode.Position(d.line - 1, start)) || new vscode.Range(d.line - 1, start, d.line - 1, Math.min(start + 1, line.text.length));
    const item = new vscode.Diagnostic(range, d.msg.replace(/^JS: /, ""), vscode.DiagnosticSeverity.Error);
    item.source = "pierrot";
    return item;
  });
}
function setupDiagnostics(context) {
  const collection = vscode.languages.createDiagnosticCollection("pierrot");
  const timers = /* @__PURE__ */ new Map();
  const runs = /* @__PURE__ */ new Map();
  const check = async (doc) => {
    if (doc.languageId !== "pierrot" || doc.uri.scheme !== "file") return;
    const key = doc.uri.toString();
    const run = (runs.get(key) || 0) + 1;
    runs.set(key, run);
    const list = await runCheck(doc);
    if (runs.get(key) !== run || list === null) return;
    collection.set(doc.uri, diagnosticsFrom(doc, list));
  };
  const later = (doc) => {
    const key = doc.uri.toString();
    clearTimeout(timers.get(key));
    timers.set(key, setTimeout(() => check(doc), 350));
  };
  context.subscriptions.push(
    collection,
    vscode.workspace.onDidOpenTextDocument(check),
    vscode.workspace.onDidChangeTextDocument((e) => later(e.document)),
    vscode.workspace.onDidSaveTextDocument((d) => {
      check(d);
      // um .rs mudou: os tipos e comandos que as páginas importam mudaram junto
      if (d.fileName.endsWith(".rs")) vscode.workspace.textDocuments.forEach(check);
    }),
    vscode.workspace.onDidCloseTextDocument((d) => {
      collection.delete(d.uri);
      runs.delete(d.uri.toString());
    }),
    vscode.workspace.onDidChangeConfiguration((e) => {
      if (e.affectsConfiguration("pierrot.path")) vscode.workspace.textDocuments.forEach(check);
    })
  );
  vscode.workspace.textDocuments.forEach(check);
}
function activate(context) {
  setupDiagnostics(context);
  const changed = new vscode.EventEmitter();
  context.subscriptions.push(
    changed,
    vscode.workspace.registerTextDocumentContentProvider(HTML_SCHEME, {
      onDidChange: changed.event,
      provideTextDocumentContent(uri) {
        const orig = vscode.workspace.textDocuments.find((d) => d.uri.toString() === uri.query);
        return orig ? htmlView(orig.getText()) : "";
      }
    }),
    vscode.workspace.registerTextDocumentContentProvider(CSS_SCHEME, {
      onDidChange: changed.event,
      provideTextDocumentContent(uri) {
        const orig = vscode.workspace.textDocuments.find((d) => d.uri.toString() === uri.query);
        return orig ? cssView(orig.getText()) : "";
      }
    }),
    vscode.workspace.onDidChangeTextDocument((e) => {
      if (e.document.languageId === "pierrot") {
        changed.fire(htmlUri(e.document));
        changed.fire(cssUri(e.document));
      }
      autoCloseTag(e);
    }),
    vscode.workspace.onDidCloseTextDocument((d) => tsDocs.delete(d.uri.toString()))
  );
  const provider = {
    async provideCompletionItems(doc, pos, _token, ctx) {
      const text = doc.getText();
      const offset = doc.offsetAt(pos);
      const linePrefix = doc.lineAt(pos).text.slice(0, pos.character);
      const trigger = ctx && ctx.triggerCharacter;
      if (inStyle(text, offset)) return forwardCompletion(doc, pos, "css", trigger);
      const b = scriptBounds(text);
      if (b && offset >= b.start && offset <= b.end) {
        await ensureRust(doc);
        const testItems = isTestDoc(doc) ? completeTest(doc, linePrefix, text) : null;
        if (testItems && !testItems.merge) return testItems;
        const own2 = [...testItems || [], ...completeScript(doc, pos, linePrefix, text)];
        if (pierrotOnlyScript(linePrefix)) return own2;
        const have = new Set(own2.map((i) => typeof i.label === "string" ? i.label : i.label.label));
        const fromTs = (await forwardCompletion(doc, pos, "ts", trigger)).filter((i) => !have.has(typeof i.label === "string" ? i.label : i.label.label));
        return [...own2, ...fromTs];
      }
      const own = completeTemplate(doc, pos, linePrefix, text, offset);
      if (pierrotOnlyTemplate(linePrefix)) return own;
      return [...own, ...await forwardCompletion(doc, pos, "html", trigger)];
    }
  };
  const hover = {
    async provideHover(doc, pos) {
      const text = doc.getText();
      const b = scriptBounds(text);
      const off = doc.offsetAt(pos);
      if (inStyle(text, off)) return forwardHover(doc, pos, "css");
      return forwardHover(doc, pos, b && off >= b.start && off <= b.end ? "ts" : "html");
    }
  };
  context.subscriptions.push(
    vscode.languages.registerCompletionItemProvider(
      { language: "pierrot" },
      provider,
      ".",
      "@",
      "<",
      "{",
      '"',
      "'",
      "/",
      "$",
      " ",
      "=",
      ":"
    ),
    vscode.languages.registerHoverProvider({ language: "pierrot" }, hover),
    vscode.languages.registerDefinitionProvider({ language: "pierrot" }, rustDefinition)
  );
}
function deactivate() {
  try {
    fs.rmSync(TS_DIR, { recursive: true, force: true });
  } catch {
  }
}
module.exports = { activate, deactivate };
