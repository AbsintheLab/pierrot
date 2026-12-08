#!/usr/bin/env node
'use strict';

// Pierrot language server (stdio, JSON-RPC 2.0). It serves the completions of
// complete.js and the errors of `pierrot check --stdin --json`. It is used by
// the Zed extension and works with any editor that speaks LSP.

const fs = require('fs');
const path = require('path');
const { execFile } = require('child_process');
const { complete } = require('./complete');

const KIND = {
  method: 2, function: 3, variable: 6, class: 7, property: 10, unit: 11,
  value: 12, keyword: 14, module: 9, event: 23,
};

const PIERROT_BIN = process.env.PIERROT_BIN || 'pierrot';
const docs = new Map();
const timers = new Map();

function send(msg) {
  const body = Buffer.from(JSON.stringify(msg), 'utf8');
  process.stdout.write(`Content-Length: ${body.length}\r\n\r\n`);
  process.stdout.write(body);
}

function reply(id, result) {
  send({ jsonrpc: '2.0', id, result });
}

function fail(id, code, message) {
  send({ jsonrpc: '2.0', id, error: { code, message } });
}

// LSP position (line, UTF-16 character) to an offset in the text.
function offsetAt(text, pos) {
  const lines = text.split('\n');
  let off = 0;
  for (let i = 0; i < pos.line && i < lines.length; i++) off += lines[i].length + 1;
  const line = lines[pos.line] || '';
  return off + Math.min(pos.character, line.length);
}

function fileOf(uri) {
  try {
    return decodeURIComponent(new URL(uri).pathname);
  } catch {
    return uri;
  }
}

function toLSP(it) {
  const snippet = it.insert !== it.label;
  return {
    label: it.label,
    kind: KIND[it.kind] || 1,
    detail: it.detail,
    documentation: it.doc ? { kind: 'plaintext', value: it.doc } : undefined,
    insertText: it.insert,
    insertTextFormat: snippet ? 2 : 1,
  };
}

// Keys of the default translation (the first JSON in the set.I18N folder),
// flattened to dotted names. Looks for main.pierrot in this folder and above.
function i18nKeysFor(file) {
  for (let dir = path.dirname(file); ; dir = path.dirname(dir)) {
    for (const main of [path.join(dir, 'main.pierrot'), path.join(dir, 'src', 'main.pierrot')]) {
      let src;
      try {
        src = fs.readFileSync(main, 'utf8');
      } catch {
        continue;
      }
      const m = /^\s*set\.I18N\(\s*"([^"]+)"\s*\)/m.exec(src);
      if (m) return readKeys(path.resolve(path.dirname(main), m[1]));
    }
    if (path.dirname(dir) === dir) return [];
  }
}

function readKeys(folder) {
  let files;
  try {
    files = fs.readdirSync(folder).filter((f) => /\.json$/i.test(f)).sort();
  } catch {
    return [];
  }
  if (!files.length) return [];
  let table;
  try {
    table = JSON.parse(fs.readFileSync(path.join(folder, files[0]), 'utf8'));
  } catch {
    return [];
  }
  const keys = [];
  (function walk(v, prefix) {
    if (v && typeof v === 'object') {
      for (const [k, x] of Object.entries(v)) walk(x, prefix ? `${prefix}.${k}` : k);
    } else if (prefix) {
      keys.push(prefix);
    }
  })(table, '');
  return keys;
}

// Errors from `pierrot check --stdin --json`, given the editor's text.
function checkText(file, text) {
  return new Promise((resolve) => {
    const child = execFile(PIERROT_BIN, ['check', '--stdin', '--json', file],
      { cwd: path.dirname(file), timeout: 10000, maxBuffer: 4 * 1024 * 1024 },
      (err, stdout) => {
        if (err && err.code === 'ENOENT') {
          process.stderr.write(`pierrot-ls: "${PIERROT_BIN}" not found, errors are not shown\n`);
        }
        try {
          resolve(JSON.parse(stdout));
        } catch {
          resolve([]);
        }
      });
    child.on('error', () => resolve([]));
    child.stdin.on('error', () => {});
    child.stdin.end(text);
  });
}

// Converts a UTF-8 byte count within a line into UTF-16 units.
function utf16Len(line, bytes) {
  return Buffer.from(line, 'utf8').subarray(0, bytes).toString('utf8').length;
}

function diagnosticsFor(text, list) {
  const lines = text.split('\n');
  return list.filter((d) => d.line >= 1 && d.line <= lines.length).map((d) => {
    const line = lines[d.line - 1].replace(/\r$/, '');
    const start = utf16Len(line, Math.max(d.col - 1, 0));
    const end = d.len > 0 ? start + utf16Len(line.slice(start), d.len) : start + 1;
    return {
      range: { start: { line: d.line - 1, character: start }, end: { line: d.line - 1, character: end } },
      severity: 1,
      source: 'pierrot',
      message: String(d.msg).replace(/^JS: /, ''),
    };
  });
}

// Runs the check after the editor has been quiet for a moment.
function scheduleCheck(uri) {
  clearTimeout(timers.get(uri));
  timers.set(uri, setTimeout(async () => {
    const doc = docs.get(uri);
    const file = fileOf(uri);
    if (!doc || !/\.pierrot$/i.test(file)) return;
    const list = await checkText(file, doc.text);
    if (docs.get(uri) !== doc) return;
    send({ jsonrpc: '2.0', method: 'textDocument/publishDiagnostics', params: { uri, diagnostics: diagnosticsFor(doc.text, list) } });
  }, 300));
}

function onMessage(msg) {
  const { id, method, params } = msg;
  switch (method) {
    case 'initialize':
      return reply(id, {
        capabilities: {
          textDocumentSync: 1,
          completionProvider: { triggerCharacters: ['.', '@', '<', '{', '"', ' ', ':'] },
        },
        serverInfo: { name: 'pierrot-ls', version: '0.0.1' },
      });
    case 'initialized':
      return;
    case 'textDocument/didOpen':
      docs.set(params.textDocument.uri, { text: params.textDocument.text });
      scheduleCheck(params.textDocument.uri);
      return;
    case 'textDocument/didChange': {
      const change = params.contentChanges[params.contentChanges.length - 1];
      docs.set(params.textDocument.uri, { text: change.text });
      scheduleCheck(params.textDocument.uri);
      return;
    }
    case 'textDocument/didClose':
      clearTimeout(timers.get(params.textDocument.uri));
      docs.delete(params.textDocument.uri);
      send({ jsonrpc: '2.0', method: 'textDocument/publishDiagnostics', params: { uri: params.textDocument.uri, diagnostics: [] } });
      return;
    case 'textDocument/completion': {
      const uri = params.textDocument.uri;
      const doc = docs.get(uri);
      if (!doc) return reply(id, { isIncomplete: false, items: [] });
      const file = fileOf(uri);
      const offset = offsetAt(doc.text, params.position);
      const items = complete(doc.text, offset, file, { i18nKeys: i18nKeysFor(file) }).map(toLSP);
      return reply(id, { isIncomplete: false, items });
    }
    case 'shutdown':
      return reply(id, null);
    case 'exit':
      process.exit(0);
      return;
    default:
      if (id !== undefined) fail(id, -32601, `method not found: ${method}`);
  }
}

function run() {
  let buf = Buffer.alloc(0);
  process.stdin.on('data', (chunk) => {
    buf = Buffer.concat([buf, chunk]);
    for (;;) {
      const head = buf.indexOf('\r\n\r\n');
      if (head < 0) return;
      const len = Number(/Content-Length:\s*(\d+)/i.exec(buf.slice(0, head).toString('ascii'))?.[1]);
      if (!len || buf.length < head + 4 + len) return;
      const body = buf.slice(head + 4, head + 4 + len).toString('utf8');
      buf = buf.slice(head + 4 + len);
      try {
        onMessage(JSON.parse(body));
      } catch (err) {
        process.stderr.write(`pierrot-ls: ${err.stack}\n`);
      }
    }
  });
  process.stdin.on('end', () => process.exit(0));
}

if (require.main === module) run();

module.exports = { offsetAt, toLSP, diagnosticsFor, readKeys };
