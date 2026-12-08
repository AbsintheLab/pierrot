#!/usr/bin/env node
'use strict';

// Copies the shared engine into the folders that need it, so each extension
// package is self-contained. Run it after changing shared/: `node extension/sync.js`.
// extension/vscode is the original extension and does not use shared/.

const fs = require('fs');
const path = require('path');

const SHARED = path.join(__dirname, 'shared');
const FILES = ['catalog.json', 'complete.js', 'lsp.js'];
const TARGETS = [
  { dir: path.join(__dirname, 'zed', 'server'), files: FILES },
  // The JetBrains plugin reads the catalog as a resource and has its own Kotlin port of the engine.
  { dir: path.join(__dirname, 'jetbrains', 'src', 'main', 'resources', 'pierrot'), files: ['catalog.json'] },
];

for (const { dir, files } of TARGETS) {
  fs.mkdirSync(dir, { recursive: true });
  for (const f of files) fs.copyFileSync(path.join(SHARED, f), path.join(dir, f));
  console.log(`synced ${files.length} file(s) into ${path.relative(process.cwd(), dir)}`);
}
