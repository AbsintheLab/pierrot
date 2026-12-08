'use strict';

const test = require('node:test');
const assert = require('node:assert');
const { complete } = require('../complete');

// The cursor is the `|` marker in each source.
function at(src, file) {
  const off = src.indexOf('|');
  return complete(src.replace('|', ''), off, file);
}

const labels = (items) => items.map((i) => i.label).sort();
const has = (items, label) => items.some((i) => i.label === label);

test('set. lists the metadata keys', () => {
  const got = labels(at('<script>\n  set.|\n</script>', 'main.pierrot'));
  assert.deepStrictEqual(got, ['Charset', 'Default', 'Description', 'Fallback', 'I18N', 'Icon', 'Llms', 'Robots', 'Sitemap', 'Title']);
});

test('set.Title inserts a quoted argument snippet', () => {
  const it = at('set.|', 'main.pierrot').find((i) => i.label === 'Title');
  assert.strictEqual(it.insert, 'Title("$1")');
});

test('get. lists the request functions', () => {
  assert.deepStrictEqual(labels(at('get.|', 'page.pierrot')), ['Dotenv', 'Param', 'Path', 'Status']);
});

test('client.Redirect(...). offers newTab', () => {
  assert.deepStrictEqual(labels(at('client.Redirect("/a").|', 'page.pierrot')), ['newTab']);
});

test('time.Sleep(n). offers the units', () => {
  const got = labels(at('await time.Sleep(1).|', 'page.pierrot'));
  assert.deepStrictEqual(got, ['day', 'hr', 'min', 'month', 'msec', 'sec', 'week', 'year']);
});

test('time. offers Sleep', () => {
  assert.deepStrictEqual(labels(at('time.|', 'page.pierrot')), ['Sleep']);
});

test('i18n. gives nothing (keys come from the JSON files)', () => {
  assert.deepStrictEqual(at('i18n.|', 'page.pierrot'), []);
});

test('@ at line start offers directives', () => {
  const got = labels(at('<main>\n@|\n</main>', 'page.pierrot'));
  assert.deepStrictEqual(got, ['break', 'else', 'end', 'endif', 'for', 'if']);
});

test('@click={ offers functions declared in the file', () => {
  const src = '<script>\n  let n = 0;\n  function add(): void { n++; }\n</script>\n<button @click={|}>x</button>';
  const got = labels(at(src, 'page.pierrot'));
  assert.deepStrictEqual(got, ['add']);
});

test('@bind={ offers variables', () => {
  const src = '<script>\n  let name = "";\n  function f() {}\n</script>\n<input @bind={|}>';
  assert.deepStrictEqual(labels(at(src, 'page.pierrot')), ['name']);
});

test('an attribute space offers events', () => {
  const got = labels(at('<button @|>', 'page.pierrot'));
  assert.ok(has(at('<button @|>', 'page.pierrot'), 'click'));
  assert.ok(got.includes('input'));
});

test('< offers imported components and Page', () => {
  const src = '<script>\n  import { Card } from "./card.pierrot";\n</script>\n<|';
  const got = labels(at(src, 'layout.pierrot'));
  assert.deepStrictEqual(got, ['Card', 'Page']);
});

test('test file: top level offers the test API and declared tests', () => {
  const src = '<script>\n  function opensHome(target) {}\n  function _helper() {}\n  |\n</script>';
  const got = labels(at(src, 'home_test.pierrot'));
  assert.ok(has(at(src, 'home_test.pierrot'), 'expect'));
  assert.ok(got.includes('opensHome'));
  assert.ok(!got.includes('_helper'));
});

test('expect() offers page checks', () => {
  const got = labels(at('expect().|', 'home_test.pierrot'));
  assert.ok(got.includes('toBeVisible') && got.includes('toMatchScreenshot'));
});

test('expect(value). offers value matchers', () => {
  const got = labels(at('expect(total).|', 'home_test.pierrot'));
  assert.ok(got.includes('toBe') && got.includes('not'));
});

test('a page check offers selectors after it', () => {
  const got = labels(at('expect().toHaveText("Hi").|', 'home_test.pierrot'));
  assert.deepStrictEqual(got, ['OnClass', 'OnId', 'OnName', 'OnPlaceholder', 'OnSelector', 'OnTag', 'OnText']);
});

test('click() offers selectors and click modifiers', () => {
  const got = labels(at('click().|', 'home_test.pierrot'));
  assert.ok(got.includes('Real') && got.includes('ClickEnter') && got.includes('OnText'));
});

test('target. offers Goto and Resize', () => {
  assert.deepStrictEqual(labels(at('target.|', 'home_test.pierrot')), ['Goto', 'Resize', 'file', 'kind', 'url']);
});

test('regex variable offers Gen and Validate', () => {
  const src = 'var email: regex = "/a/";\nemail.|';
  assert.deepStrictEqual(labels(at(src, 'home_test.pierrot')), ['Gen', 'Validate']);
});

test('get.Env is only in test files', () => {
  assert.deepStrictEqual(labels(at('get.|', 'home_test.pierrot')), ['Env']);
});

test('settings.json top level offers the sections', () => {
  assert.deepStrictEqual(labels(at('{\n  |\n}', 'settings.json')), ['app', 'dev', 'lib', 'prd', 'tauri']);
});

test('settings.json dev block offers dev keys', () => {
  const got = labels(at('{\n  "dev": {\n    "|\n  }\n}', 'settings.json'));
  assert.ok(got.includes('port') && got.includes('strictPort') && !got.includes('build'));
});

test('settings.json prd block offers prd keys', () => {
  const got = labels(at('{"prd": {"|}}', 'settings.json'));
  assert.ok(got.includes('minify') && got.includes('fontSubset') && !got.includes('port'));
});

test('settings.json value of a boolean offers true and false', () => {
  assert.deepStrictEqual(labels(at('{"prd": {"minify": |}}', 'settings.json')), ['false', 'true']);
});

test('settings.json value of fontSubset offers its values', () => {
  assert.deepStrictEqual(labels(at('{"prd": {"fontSubset": "|"}}', 'settings.json')), ['auto', 'latin', 'text']);
});

test('settings.yaml uses indentation for the path', () => {
  const src = 'dev:\n  port: "3000"\n  |';
  const got = labels(at(src, 'settings.yaml'));
  assert.ok(got.includes('strictPort') && !got.includes('build'));
});

test('i18n keys come from the project context', () => {
  const src = '<p>${i18n.|</p>';
  const got = complete(src.replace('|', ''), src.indexOf('|'), 'page.pierrot', { i18nKeys: ['home.title'] });
  assert.deepStrictEqual(got.map((i) => i.label), ['home.title']);
});

test('tauri. offers Invoke', () => {
  assert.deepStrictEqual(labels(at('tauri.|', 'page.pierrot')), ['Invoke']);
});

test('unknown file falls back to pierrot completions', () => {
  assert.ok(has(at('set.|', ''), 'Title'));
});
