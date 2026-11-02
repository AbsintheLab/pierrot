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
const GLOBALS = {
  set: "Metadados da página, resolvidos em tempo de compilação.",
  get: "Informações da requisição (`Path`, `Status`, `Dotenv`).",
  client: "Navegação no navegador (`Redirect`).",
  time: "Espera assíncrona (`Sleep`)."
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
    }).concat(pathItems(doc, imp[2], new vscode.Range(from, pos)));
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
  const member = /\b(set|get|client|time)\.\w*$/.exec(linePrefix);
  if (member) {
    const table = { set: SET, get: GET, client: CLIENT, time: TIME }[member[1]];
    return members(table, K.Method);
  }
  if (/\.\w*$/.test(linePrefix)) return [];
  const imported = importedSymbols(doc.uri, text).map((i) => {
    const item = new vscode.CompletionItem(i.name, i.kind);
    item.detail = i.sig;
    item.documentation = md(`importado de \`${i.file}\``);
    return item;
  });
  const globals = Object.entries(GLOBALS).map(([name, d]) => {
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
declare const set: { Title(v: string): void; Description(v: string): void; Charset(v: string): void; Icon(path: string): void; Robots(path: string): void; Llms(path: string): void; I18N(dir: string): void; Default(c: unknown): void; Fallback(c: unknown): void };
declare const get: { Path(n: number): string; Param(name: string): string; Status(): string; Dotenv(name: string): string };
declare const client: { Redirect(url: string): { newTab(): void } };
declare const time: { Sleep(n: number): { msec(): Promise<void>; sec(): Promise<void>; min(): Promise<void>; hr(): Promise<void>; day(): Promise<void>; week(): Promise<void>; month(): Promise<void>; year(): Promise<void> } };
`;
function blank(s) {
  return s.replace(/[^\n\r]/g, " ");
}
function tsView(text) {
  const b = scriptBounds(text);
  if (!b) return blank(text) + TS_DECLS;
  return blank(text.slice(0, b.start)) + text.slice(b.start, b.end) + blank(text.slice(b.end)) + TS_DECLS;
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
const TS_DIR = path.join(require("os").tmpdir(), "pierrot-ts-view");
const tsDocs = /* @__PURE__ */ new Map();
const tsBusy = /* @__PURE__ */ new Map();
function tsFile(doc) {
  const key = doc.uri.toString();
  const hash = require("crypto").createHash("sha1").update(key).digest("hex").slice(0, 12);
  return path.join(TS_DIR, hash + ".ts");
}
async function tsDocNow(doc) {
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
  return /\bimport\s+(?:\{[^}]*\}\s+from\s+)?["'][^"']*$/.test(linePrefix) || /\bimport\s*\{[^}]*$/.test(linePrefix) || /\b(client\.Redirect|time\.Sleep)\([^)]*\)\.\w*$/.test(linePrefix) || /\bset\.(?:Default|Fallback)\(\s*\w*$/.test(linePrefix) || /\b(set|get|client|time)\.\w*$/.test(linePrefix);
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
function activate(context) {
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
        const own2 = completeScript(doc, pos, linePrefix, text);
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
    vscode.languages.registerHoverProvider({ language: "pierrot" }, hover)
  );
}
function deactivate() {
  try {
    fs.rmSync(TS_DIR, { recursive: true, force: true });
  } catch {
  }
}
module.exports = { activate, deactivate };
