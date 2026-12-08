'use strict';

// Completion engine shared by every editor integration. It takes the text of a
// file and the cursor offset and returns the candidates. It has no
// dependencies, so the same file runs in Node (the LSP server) and is copied
// into the VS Code extension.

const catalog = require('./catalog.json');

const QUOTED = new Set(['string', 'url', 'path', 'css', 'title', 'text', 'name', 'value', 'key']);

function item(label, kind, detail, doc, insert) {
  return { label, kind, detail: detail || '', doc: doc || '', insert: insert || label };
}

// Snippet for a function-like entry: quoted argument for text, a tab stop otherwise.
function callSnippet(name, args) {
  if (name === 'not') return name;
  if (!args) return `${name}()`;
  return QUOTED.has(args) ? `${name}("$1")` : `${name}($1)`;
}

function table(obj, kind) {
  return Object.entries(obj).map(([name, e]) =>
    item(name, kind, e.args ? `(${e.args})` : '', e.doc, callSnippet(name, e.args)));
}

function basename(p) {
  return String(p || '').split(/[\\/]/).pop();
}

// Declarations found in the file: functions, variables, imported names and
// regex variables (var x: regex). Used for identifiers and @click/@bind values.
function declared(text) {
  const fns = [], vars = [], imports = [], regexes = new Set();
  for (const m of text.matchAll(/\bfunction\s+([A-Za-z_$][\w$]*)/g)) fns.push(m[1]);
  for (const m of text.matchAll(/\b(?:let|const|var)\s+([A-Za-z_$][\w$]*)/g)) vars.push(m[1]);
  for (const m of text.matchAll(/\bvar\s+([A-Za-z_$][\w$]*)\s*:\s*regex\b/g)) regexes.add(m[1]);
  for (const m of text.matchAll(/\bimport\s*\{([^}]*)\}/g)) {
    for (const part of m[1].split(',')) {
      const name = part.trim().split(/\s+as\s+/).pop();
      if (name) imports.push(name);
    }
  }
  return { fns, vars, imports, regexes };
}

// Splits a chain such as `expect().toHaveText("x")` into its calls and members.
// Calls keep only whether their arguments are empty, which is what picks the
// completion list. Returns null when the text is not a plain chain.
function parseChain(src) {
  const segs = [];
  let i = 0;
  while (i < src.length) {
    const m = /^[A-Za-z_$][\w$]*/.exec(src.slice(i));
    if (!m) return null;
    const seg = { name: m[0], call: false, empty: false };
    i += m[0].length;
    if (src[i] === '(') {
      const end = matchParen(src, i);
      if (end < 0) return null;
      seg.call = true;
      seg.empty = src.slice(i + 1, end).trim() === '';
      i = end + 1;
    }
    segs.push(seg);
    if (i === src.length) return segs;
    if (src[i] !== '.') return null;
    i++;
  }
  return null;
}

function matchParen(src, open) {
  let depth = 0, quote = '';
  for (let j = open; j < src.length; j++) {
    const c = src[j];
    if (quote) {
      if (c === '\\') j++;
      else if (c === quote) quote = '';
      continue;
    }
    if (c === '"' || c === "'" || c === '`') quote = c;
    else if (c === '(') depth++;
    else if (c === ')' && --depth === 0) return j;
  }
  return -1;
}

// Finds the chain that ends just before the pending member, e.g. the
// `time.Sleep(1)` in `await time.Sleep(1).`. It tries each start position, so
// keywords and operators in front of the chain are skipped.
function chainBefore(stmt) {
  for (let i = 0; i < stmt.length; i++) {
    if (!/[A-Za-z_$]/.test(stmt[i]) || (i > 0 && /[\w$.]/.test(stmt[i - 1]))) continue;
    const segs = parseChain(stmt.slice(i));
    if (segs) return segs;
  }
  return null;
}

// The chain key that the rules are written against: names, with `()` for an
// empty call and `(*)` for a call with arguments.
function chainKey(segs) {
  return segs.map((s) => s.name + (s.call ? (s.empty ? '()' : '(*)') : '')).join('.');
}

// Reads the chain in front of the cursor on this line. Returns null when the
// cursor is not after a dot.
function memberContext(line) {
  const m = /\.(\w*)$/.exec(line);
  if (!m) return null;
  const segs = chainBefore(line.slice(0, m.index));
  return segs ? { key: chainKey(segs), segs } : null;
}

const PIERROT_MEMBERS = {
  set: () => table(catalog.set, 'function'),
  get: () => table(catalog.get, 'function'),
  client: () => table(catalog.client, 'function'),
  'client.Redirect(*)': () => table(catalog['client.Redirect(*)'], 'function'),
  time: () => table(catalog.time, 'function'),
  'time.Sleep(*)': () => table(catalog['time.Sleep(*)'], 'unit'),
  tauri: () => table(catalog.tauri, 'function'),
};

function testMembers(key, decl) {
  if (key === 'expect()') return table(catalog.pageChecks, 'method');
  if (key === 'expect(*)' || key === 'expect(*).not') return table(catalog.valueMatchers, 'method');
  if (/^expect\(\)\.\w+(\(.*\))?$/.test(key)) return table(catalog.selectors, 'property');
  if (key === 'click()') return [...table(catalog.selectors, 'property'), ...table(catalog.clickMembers, 'method')];
  if (/^(writte\(\*\)|hover\(\)|unhover\(\)|focus\(\)|unfocus\(\)|click\(\)\.Real\(\))$/.test(key)) {
    return table(catalog.selectors, 'property');
  }
  if (key === 'target') return table(catalog.testTarget, 'method');
  if (key === 'get') return table(catalog.testGet, 'method');
  if (key === 'time') return table(catalog.time, 'function');
  if (key === 'time.Sleep(*)') return table(catalog['time.Sleep(*)'], 'unit');
  if (decl.regexes.has(key)) return table(catalog.regexVar, 'method');
  return [];
}

// Functions for @click, variables for @bind.
function identifiers(decl, forBind) {
  if (forBind) return [...new Set(decl.vars)].map((v) => item(v, 'variable', 'variable', ''));
  return [...new Set(decl.fns)].map((f) => item(f, 'function', 'function', ''));
}

function eventItems() {
  const out = Object.entries(catalog.events).map(([name, doc]) => item(name, 'event', 'event', doc));
  out.push(item('bind', 'event', 'two-way binding', catalog.bind));
  return out;
}

function directiveItems() {
  return Object.entries(catalog.directives).map(([name, e]) => item(name, 'keyword', '@' + name, e.doc));
}

// Items for the template and script of a page or layout (.pierrot).
function pierrotItems(text, line, ctx) {
  if (/^\s*@\w*$/.test(line)) return directiveItems();
  const i18n = /(?:\$\{|=\{)\s*i18n\.([\w.-]*)$/.exec(line);
  if (i18n) return (ctx.i18nKeys || []).map((k) => item(k, 'value', 'i18n', 'Texto traduzido.', k));

  const bind = /@bind=\{(\w*)$/.test(line);
  if (bind || /@\w+=\{(\w*)$/.test(line)) return identifiers(declared(text), bind);
  if (/\s@\w*$/.test(line) || /<[^>]*\s@\w*$/.test(line)) return eventItems();
  if (/<\w*$/.test(line)) {
    const decl = declared(text);
    return [item('Page', 'class', 'layout page', 'Replaced by the current page (layout only).')]
      .concat(decl.imports.map((n) => item(n, 'class', 'component', 'Imported component.')));
  }

  const member = memberContext(line);
  if (member) {
    const rule = PIERROT_MEMBERS[member.key];
    return rule ? rule() : [];
  }
  if (/\.\w*$/.test(line)) return [];

  const decl = declared(text);
  const globals = Object.entries(catalog.globals).map(([n, doc]) => item(n, 'module', 'global', doc));
  return globals.concat(identifiers(decl, false), decl.vars.map((v) => item(v, 'variable', 'variable', '')));
}

// Items for a *_test.pierrot file.
function testItems(text, line) {
  if (/^\s*@\w*$/.test(line)) return directiveItems();
  const ctx = memberContext(line);
  const decl = declared(text);
  if (ctx) return testMembers(ctx.key, decl);
  if (/\.\w*$/.test(line)) return [];

  const globals = Object.entries(catalog.testGlobals).map(([n, doc]) => item(n, 'function', '', doc));
  const tests = decl.fns.filter((f) => !f.startsWith('_')).map((f) => item(f, 'function', 'test', ''));
  const regexes = [...decl.regexes].map((v) => item(v, 'variable', 'regex', ''));
  return globals.concat(tests, regexes);
}

// Keys of the settings files, read from the JSON nesting or the YAML indentation.
function settingsSchema(path) {
  if (path.length === 0) return catalog.settings.root;
  if (path.length === 1 && catalog.settings[path[0]]) return catalog.settings[path[0]];
  return null;
}

function schemaItems(schema) {
  return Object.entries(schema || {}).map(([name, e]) =>
    item(name, 'property', e.type + (e.default !== undefined ? ` = ${JSON.stringify(e.default)}` : ''), e.doc));
}

function valueItems(path, key) {
  const schema = path.length === 1 && catalog.settings[path[0]];
  const e = schema && key ? schema[key] : null;
  if (!e) return [];
  if (e.type === 'boolean') return ['true', 'false'].map((v) => item(v, 'value', 'boolean', ''));
  if (e.type === 'values') return e.values.map((v) => item(v, 'value', key, ''));
  return [];
}

// Scans the JSON text before the cursor and returns the object path and
// whether the cursor is in a value (after a colon) or in a key position.
function jsonState(before) {
  const stack = [];
  let inStr = false, esc = false, pending = null, currentKey = null, valueMode = false, strStart = -1;
  for (let i = 0; i < before.length; i++) {
    const c = before[i];
    if (inStr) {
      if (esc) esc = false;
      else if (c === '\\') esc = true;
      else if (c === '"') {
        inStr = false;
        pending = before.slice(strStart + 1, i);
      }
      continue;
    }
    if (c === '"') { inStr = true; strStart = i; continue; }
    if (c === ':') { if (pending !== null) currentKey = pending; pending = null; valueMode = true; }
    else if (c === ',') { currentKey = null; pending = null; valueMode = false; }
    else if (c === '{' || c === '[') {
      stack.push({ key: currentKey, array: c === '[' });
      currentKey = null; pending = null; valueMode = false;
    } else if (c === '}' || c === ']') {
      if (stack.length) stack.pop();
      currentKey = null; pending = null; valueMode = false;
    }
  }
  const top = stack[stack.length - 1] || { array: false };
  const path = stack.slice(1).map((f) => f.key);
  return { path, array: top.array, inStr, valueMode, key: currentKey };
}

function jsonItems(before) {
  const st = jsonState(before);
  if (st.array) return [];
  if (st.valueMode) return valueItems(st.path, st.key);
  return schemaItems(settingsSchema(st.path));
}

// YAML: the path is the chain of keys with smaller indentation above the cursor.
function yamlItems(before) {
  const lines = before.split('\n');
  const cur = lines.pop();
  const indent = /^ */.exec(cur)[0].length;
  const stack = [];
  for (const raw of lines) {
    const m = /^( *)([A-Za-z_][\w-]*)\s*:(\s|$)/.exec(raw);
    if (!m) continue;
    const ind = m[1].length;
    while (stack.length && stack[stack.length - 1].indent >= ind) stack.pop();
    stack.push({ indent: ind, key: m[2] });
  }
  while (stack.length && stack[stack.length - 1].indent >= indent) stack.pop();
  const path = stack.map((s) => s.key);
  const val = /^ *([A-Za-z_][\w-]*)\s*:\s*\S*$/.exec(cur);
  if (val) return valueItems(path, val[1]);
  return schemaItems(settingsSchema(path));
}

// Returns completion items for the cursor at `offset` in `text`.
// `fileName` picks the grammar: settings.json/yaml/yml, *_test.pierrot or .pierrot.
// `ctx.i18nKeys` lists the translation keys of the project (dotted, default language).
function complete(text, offset, fileName, ctx = {}) {
  const before = String(text).slice(0, offset);
  const line = before.slice(before.lastIndexOf('\n') + 1);
  const name = basename(fileName);

  if (/^settings\.json$/i.test(name)) return jsonItems(before);
  if (/^settings\.ya?ml$/i.test(name)) return yamlItems(before);
  if (/^settings\.xml$/i.test(name)) return [];  // XML settings are not completed yet
  if (/_test\.pierrot$/i.test(name)) return testItems(String(text), line);
  return pierrotItems(String(text), line, ctx);
}

module.exports = { complete };
