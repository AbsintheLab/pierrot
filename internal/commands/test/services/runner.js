// Runtime do `pierrot test`: roda no navegador, na página do runner. Os arquivos _test.pierrot
// já compilados são importados como módulos; a página testada fica num iframe
// do mesmo servidor, então o runner lê e comanda o DOM dela diretamente.

const S = {
  cfg: null,
  suite: null,
  frame: document.getElementById("app"),
  q: null,
  nav: null,
  loadWaiters: [],
  wait: 5000,
  rnd: Math.random,
  current: "",
  posting: Promise.resolve(),
  pointer: false, // o mouse foi movido por hover()
};
const J = (globalThis.__test = {});

class TestError extends Error {
  constructor(message, fatal) {
    super(message);
    this.fatal = !!fatal;
  }
}

const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const q = (v) => (typeof v === "string" ? JSON.stringify(v) : v instanceof RegExp ? String(v) : fmt(v));

function fmt(v) {
  if (v && typeof v.Validate === "function") return String(v.source);
  if (typeof v === "string") return JSON.stringify(v);
  if (typeof v === "function") return "[função]";
  if (v === undefined) return "undefined";
  if (typeof v === "bigint") return v + "n";
  try {
    const s = JSON.stringify(v);
    return s === undefined ? String(v) : s.length > 200 ? s.slice(0, 200) + "…" : s;
  } catch {
    return String(v);
  }
}

function mulberry32(a) {
  return function () {
    a |= 0;
    a = (a + 0x6d2b79f5) | 0;
    let t = Math.imul(a ^ (a >>> 15), 1 | a);
    t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t;
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}
const rint = (n) => Math.floor(S.rnd() * n);

// ---------------------------------------------------------------- comunicação

function post(ev) {
  S.posting = S.posting.then(() =>
    fetch("/__test/event", { method: "POST", body: JSON.stringify(ev) }).catch(() => {}),
  );
  return S.posting;
}

for (const level of ["log", "info", "warn", "error"]) {
  const orig = console[level].bind(console);
  console[level] = (...args) => {
    orig(...args);
    post({ type: "log", level, file: S.suite && S.suite.file, name: S.current, text: args.map((a) => (typeof a === "string" ? a : fmt(a))).join(" ") });
  };
}
addEventListener("unhandledrejection", (e) => e.preventDefault());

// ---------------------------------------------------------------------- regex

const REP_EXTRA = 8;

function genNode(n) {
  switch (n.t) {
    case "lit":
      return n.f ? [...n.s].map((c) => (S.rnd() < 0.5 ? c.toLowerCase() : c.toUpperCase())).join("") : n.s;
    case "cls":
      return genClass(n.r);
    case "cat":
      return n.a.map(genNode).join("");
    case "alt":
      return genNode(n.a[rint(n.a.length)]);
    case "rep": {
      const max = n.max < 0 ? n.min + REP_EXTRA : n.max;
      const times = n.min + rint(max - n.min + 1);
      let out = "";
      for (let i = 0; i < times; i++) out += genNode(n.a[0]);
      return out;
    }
  }
  return "";
}

function genClass(r) {
  const pick = (ranges) => {
    let total = 0;
    for (let i = 0; i < ranges.length; i += 2) total += ranges[i + 1] - ranges[i] + 1;
    let k = rint(total);
    for (let i = 0; i < ranges.length; i += 2) {
      const size = ranges[i + 1] - ranges[i] + 1;
      if (k < size) return ranges[i] + k;
      k -= size;
    }
    return 0x20;
  };
  // prefere caracteres ASCII imprimíveis
  const ascii = [];
  for (let i = 0; i < r.length; i += 2) {
    const lo = Math.max(r[i], 0x20);
    const hi = Math.min(r[i + 1], 0x7e);
    if (lo <= hi) ascii.push(lo, hi);
  }
  if (ascii.length) return String.fromCodePoint(pick(ascii));
  let c = pick(r.map((x, i) => (i % 2 ? Math.min(x, r[i - 1] + 0xfff) : x)));
  if (c >= 0xd800 && c <= 0xdfff) c = 0xe000;
  return String.fromCodePoint(c);
}

function splitLiteral(src) {
  const m = /^\/(.*)\/([dgimsuvy]*)$/s.exec(src);
  return m ? { pattern: m[1], flags: m[2] } : { pattern: src, flags: "" };
}

J.regex = function (src, ast, reason) {
  const { pattern, flags } = splitLiteral(src);
  const re = new RegExp(pattern, flags.replace(/[gy]/g, ""));
  const validate = (v) => {
    if (typeof v === "number" || typeof v === "bigint" || typeof v === "boolean") v = String(v);
    return typeof v === "string" && re.test(v);
  };
  return {
    source: src,
    Validate: validate,
    Gen() {
      if (!ast) throw new TestError(`${src}.Gen(): ${reason}`, true);
      for (let i = 0; i < 200; i++) {
        const v = genNode(ast);
        if (re.test(v)) return v;
      }
      throw new TestError(`${src}.Gen(): não consegui gerar um valor que satisfaça o regex`, true);
    },
    toString: () => src,
  };
};

// ---------------------------------------------------------------------- target

function makeTarget(info) {
  return {
    file: info.file,
    kind: info.kind,
    url: info.url,
    Goto(path) {
      return thenable(enqueue(() => `target.Goto(${q(path)})`, () => navigate(path)));
    },
    Resize(width, height) {
      checkSize(width, height);
      const desc = height === undefined ? `target.Resize(${width})` : `target.Resize(${width}, ${height})`;
      return thenable(enqueue(() => desc, () => resizeFrame(width, height)));
    },
    toString: () => info.url,
  };
}

function thenable(task) {
  return { then: (res, rej) => task.done.then(res, rej) };
}

// ------------------------------------------------------------- fila de ações
// Ações de página (writte, click, expect(), time.Sleep) entram numa fila e
// rodam em ordem, esperando a página quando precisam. Os expect(valor) rodam na
// hora, dentro da função de teste.

function enqueue(desc, run) {
  const queue = S.q;
  const task = { desc, run };
  task.done = new Promise((res, rej) => {
    task.res = res;
    task.rej = rej;
  });
  task.done.catch(() => {});
  queue.tasks.push(task);
  if (!queue.draining) {
    queue.draining = true;
    queueMicrotask(() => drain(queue));
  }
  return task;
}

async function drain(queue) {
  while (queue.tasks.length) {
    const t = queue.tasks.shift();
    if (queue.failed) {
      t.rej(queue.failed);
      continue;
    }
    try {
      await t.run();
      t.res();
    } catch (e) {
      if (e && typeof e === "object" && !e.step) e.step = t.desc();
      queue.failed = e;
      t.rej(e);
    }
  }
  queue.draining = false;
  queue.waiters.splice(0).forEach((f) => f());
}

function idle(queue) {
  return queue.draining || queue.tasks.length ? new Promise((r) => queue.waiters.push(r)) : Promise.resolve();
}

// -------------------------------------------------------------------- página

function frameDoc() {
  const d = S.frame.contentDocument;
  if (!d || S.frame.getAttribute("src") === "about:blank") {
    throw new TestError("não há página aberta: só as funções de teste que recebem o target (function nome(target) { ... }) abrem a página", true);
  }
  return d;
}

function absURL(u) {
  const base = location.origin;
  if (/^[a-z][a-z0-9+.-]*:/i.test(u)) {
    for (const o of S.cfg.origins) if (u === o || u.startsWith(o + "/") || u.startsWith(o + "?") || u.startsWith(o + "#")) return base + u.slice(o.length);
    return u;
  }
  return new URL(u, base + "/").href;
}

function loadFrame(url) {
  return new Promise((resolve, reject) => {
    const timer = setTimeout(() => {
      S.loadWaiters = S.loadWaiters.filter((w) => w !== done);
      reject(new TestError(`a página não terminou de carregar: ${url}`));
    }, Math.max(S.wait * 2, 10000));
    const done = () => {
      clearTimeout(timer);
      resolve();
    };
    S.loadWaiters.push(done);
    S.frame.src = url;
  });
}

// Redimensionar a página é redimensionar o <iframe>: os @media da página
// respondem à largura dele, como responderiam à da janela.
function checkSize(width, height) {
  const ok = (n) => Number.isInteger(n) && n >= 1 && n <= 10000;
  if (!ok(width)) throw new TestError(`target.Resize: a largura tem que ser um número inteiro de 1 a 10000, recebi ${fmt(width)}`, true);
  if (height !== undefined && !ok(height)) throw new TestError(`target.Resize: a altura tem que ser um número inteiro de 1 a 10000, recebi ${fmt(height)}`, true);
}

function resetFrameSize() {
  S.frame.style.width = "";
  S.frame.style.height = "";
}

async function resizeFrame(width, height) {
  S.frame.style.width = width + "px";
  if (height !== undefined) S.frame.style.height = height + "px";
  // deixa o layout e os @media da página se acertarem antes da próxima ação
  await new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r)));
  await sleep(20);
}

async function navigate(path) {
  await loadFrame(absURL(path));
  await sleep(20);
}

S.frame.addEventListener("load", () => {
  const w = S.frame.contentWindow;
  try {
    // diálogos nativos travariam o teste
    w.alert = () => {};
    w.confirm = () => true;
    w.prompt = () => null;
    w.addEventListener("beforeunload", () => {
      S.nav = new Promise((r) => (S.navDone = r));
    });
  } catch {}
  if (S.navDone) {
    S.navDone();
    S.navDone = null;
    S.nav = null;
  }
  S.loadWaiters.splice(0).forEach((f) => f());
});

// depois de uma ação, espera uma navegação que ela tenha iniciado
async function settle() {
  await sleep(40);
  if (S.nav) {
    await Promise.race([S.nav, sleep(Math.max(S.wait * 2, 10000))]);
    await sleep(20);
  }
}

// ---------------------------------------------------------------- seletores

const SELECTORS = {
  OnClass: "class",
  OnId: "id",
  OnTag: "tag",
  OnName: "name",
  OnPlaceholder: "placeholder",
  OnText: "text",
  OnSelector: "selector",
};

const attrStr = (v) => String(v).replace(/\\/g, "\\\\").replace(/"/g, '\\"');
const norm = (s) => String(s ?? "").replace(/\s+/g, " ").trim();

function cssFor(sel) {
  switch (sel.kind) {
    case "class":
      return sel.value.trim().split(/\s+/).map((c) => "." + CSS.escape(c)).join("");
    case "id":
      return "#" + CSS.escape(sel.value);
    case "tag":
      return sel.value;
    case "name":
      return `[name="${attrStr(sel.value)}"]`;
    case "placeholder":
      return `[placeholder="${attrStr(sel.value)}"]`;
  }
  return sel.value;
}

function selDesc(b) {
  if (!b.sel) return "";
  const m = { class: "OnClass", id: "OnId", tag: "OnTag", name: "OnName", placeholder: "OnPlaceholder", text: "OnText", selector: "OnSelector" }[b.sel.kind];
  return `.${m}(${q(b.sel.value)})`;
}

function selLabel(b) {
  const s = b.sel;
  return { class: `.${s.value}`, id: `#${s.value}`, tag: `<${s.value}>`, name: `[name=${s.value}]`, placeholder: `[placeholder=${s.value}]`, text: `texto ${q(s.value)}`, selector: s.value }[s.kind];
}

function queryAll(b) {
  if (!b.sel) throw new TestError("falta dizer em qual elemento: use .OnClass(...), .OnId(...), .OnTag(...), .OnName(...), .OnPlaceholder(...), .OnText(...) ou .OnSelector(...)", true);
  const d = frameDoc();
  if (b.sel.kind === "text") {
    const want = norm(b.sel.value);
    const hit = [...d.body.querySelectorAll("*")].filter((e) => !/^(SCRIPT|STYLE)$/.test(e.tagName) && norm(e.textContent).includes(want));
    return hit.filter((e) => ![...e.children].some((c) => hit.includes(c)));
  }
  try {
    return [...d.querySelectorAll(cssFor(b.sel))];
  } catch {
    throw new TestError(`seletor inválido: ${selLabel(b)}`, true);
  }
}

function isVisible(el) {
  if (!el.isConnected || !el.getClientRects().length) return false;
  const cs = el.ownerDocument.defaultView.getComputedStyle(el);
  if (cs.visibility !== "visible" || cs.display === "none") return false;
  const r = el.getBoundingClientRect();
  return r.width > 0 && r.height > 0;
}

function pick(b) {
  const all = queryAll(b);
  return all.find(isVisible) || all[0] || null;
}

// repete check() até devolver algo verdadeiro (ou o tempo acabar)
async function waitFor(check, timeoutMsg) {
  const end = performance.now() + S.wait;
  let last = "";
  for (;;) {
    try {
      const r = check();
      if (r && typeof r !== "string") return r;
      if (typeof r === "string") last = r;
    } catch (e) {
      if (e && e.fatal) throw e;
      last = e && e.message;
    }
    if (performance.now() > end) throw new TestError(`${last || timeoutMsg} (esperei ${S.wait}ms)`);
    await sleep(40);
  }
}

function actionable(b) {
  return waitFor(() => {
    const el = pick(b);
    if (!el) return `não encontrei ${selLabel(b)}`;
    if (!isVisible(el)) return `${selLabel(b)} existe mas não está visível`;
    if (el.disabled) return `${selLabel(b)} está desabilitado`;
    return el;
  });
}

// ------------------------------------------------------------------- teclado

const KEYS = {
  Enter: { code: "Enter", keyCode: 13 },
  Tab: { code: "Tab", keyCode: 9 },
  Escape: { code: "Escape", keyCode: 27 },
  " ": { code: "Space", keyCode: 32 },
};
const TEXTY = new Set(["", "text", "search", "url", "tel", "email", "password", "number"]);
const isTextArea = (el) => el.tagName === "TEXTAREA";
const isInput = (el) => el.tagName === "INPUT";
const isTextual = (el) => isTextArea(el) || (isInput(el) && !["button", "submit", "reset", "image", "checkbox", "radio", "file", "hidden"].includes(el.type)) || el.isContentEditable;

function kev(el, type, key, extra) {
  const w = el.ownerDocument.defaultView;
  const k = KEYS[key] || { code: key.length === 1 ? "Key" + key.toUpperCase() : key, keyCode: key.length === 1 ? key.toUpperCase().charCodeAt(0) : 0 };
  return new w.KeyboardEvent(type, { key, code: k.code, keyCode: k.keyCode, which: k.keyCode, bubbles: true, cancelable: true, composed: true, view: w, ...extra });
}

function setValue(el, v) {
  if (el.isContentEditable && !isInput(el) && !isTextArea(el)) {
    el.textContent = v;
    return;
  }
  const w = el.ownerDocument.defaultView;
  const proto = isTextArea(el) ? w.HTMLTextAreaElement.prototype : w.HTMLInputElement.prototype;
  Object.getOwnPropertyDescriptor(proto, "value").set.call(el, v);
}
const getValue = (el) => (isInput(el) || isTextArea(el) ? el.value : el.textContent);

function inputEvent(el, type, data, inputType) {
  const w = el.ownerDocument.defaultView;
  return new w.InputEvent(type, { data, inputType, bubbles: true, cancelable: type === "beforeinput", composed: true });
}

function focusEl(el) {
  try {
    el.ownerDocument.defaultView.focus();
  } catch {}
  el.focus();
}

function typeChar(el, ch) {
  if (!el.dispatchEvent(kev(el, "keydown", ch))) return;
  el.dispatchEvent(kev(el, "keypress", ch));
  if (el.dispatchEvent(inputEvent(el, "beforeinput", ch, "insertText"))) {
    const max = el.maxLength;
    const cur = getValue(el);
    if (!(max >= 0 && cur.length >= max)) {
      setValue(el, cur + ch);
      el.dispatchEvent(inputEvent(el, "input", ch, "insertText"));
    }
  }
  el.dispatchEvent(kev(el, "keyup", ch));
}

async function typeInto(el, text) {
  focusEl(el);
  if (getValue(el) !== "") {
    setValue(el, "");
    el.dispatchEvent(inputEvent(el, "input", null, "deleteContentBackward"));
  }
  if (isInput(el) && !TEXTY.has(el.type)) {
    // date, color, range...: não dá para digitar caractere a caractere
    setValue(el, text);
    el.dispatchEvent(inputEvent(el, "input", text, "insertText"));
  } else {
    for (const ch of text) typeChar(el, ch);
  }
  el.dispatchEvent(new (el.ownerDocument.defaultView.Event)("change", { bubbles: true }));
}

function tabbables(d) {
  const sel = 'a[href],area[href],button,input,select,textarea,summary,iframe,[tabindex],[contenteditable=""],[contenteditable="true"]';
  const all = [...d.querySelectorAll(sel)].filter((e) => !e.disabled && e.tabIndex >= 0 && !(isInput(e) && e.type === "hidden") && isVisible(e));
  return all.filter((e) => e.tabIndex > 0).sort((a, b) => a.tabIndex - b.tabIndex).concat(all.filter((e) => e.tabIndex === 0));
}

async function pressKey(el, key) {
  const d = el.ownerDocument;
  const proceed = el.dispatchEvent(kev(el, "keydown", key));
  if (proceed) {
    if (key === "Enter") el.dispatchEvent(kev(el, "keypress", key));
    if (key === "Tab") {
      const list = tabbables(d);
      const next = list[list.indexOf(el) + 1] || list[0];
      if (next) focusEl(next);
    } else if (key === "Enter") {
      if (isTextArea(el)) {
        if (el.dispatchEvent(inputEvent(el, "beforeinput", null, "insertLineBreak"))) {
          setValue(el, el.value + "\n");
          el.dispatchEvent(inputEvent(el, "input", null, "insertLineBreak"));
        }
      } else if (el.matches("a[href],button,summary,[role=button],input[type=button],input[type=submit],input[type=reset],input[type=image]")) {
        el.click();
      } else if (isInput(el) && el.form && !["checkbox", "radio"].includes(el.type)) {
        const form = el.form;
        const submit = form.querySelector("button:not([type]),button[type=submit],input[type=submit],input[type=image]");
        if (submit) {
          if (!submit.disabled) submit.click();
        } else if ([...form.elements].filter((x) => isInput(x) && TEXTY.has(x.type)).length <= 1) {
          form.requestSubmit();
        }
      }
    } else if (key === " ") {
      if (isTextual(el)) {
        setValue(el, getValue(el) + " ");
        el.dispatchEvent(inputEvent(el, "input", " ", "insertText"));
      } else {
        el.click();
      }
    }
  }
  el.dispatchEvent(kev(el, "keyup", key));
  await settle();
}

// ------------------------------------------------------------------- builders

function mk(b, methods) {
  const lower = {};
  for (const k of Object.keys(methods)) lower[k.toLowerCase()] = methods[k];
  const p = new Proxy(
    {},
    {
      get(_, prop) {
        if (prop === "then") return (res, rej) => b.task.done.then(res, rej);
        if (typeof prop !== "string") return undefined;
        const f = lower[prop.toLowerCase()];
        if (f) return (...a) => (f(...a), p);
        return () => {
          throw new TestError(`${b.name}(...) não tem o método .${prop}(); use: ${Object.keys(methods).map((m) => "." + m + "()").join(" ")}`, true);
        };
      },
    },
  );
  return p;
}

function selMethods(b) {
  const m = {};
  for (const [name, kind] of Object.entries(SELECTORS)) m[name] = (v) => void (b.sel = { kind, value: String(v) });
  return m;
}

const keyDesc = (b) => b.keys.map(([k, n]) => `.Click${k === " " ? "Space" : k === "Escape" ? "Esc" : k}(${n === 1 ? "" : n})`).join("");

globalThis.writte = function writte(text) {
  if (typeof text !== "string" && typeof text !== "number") {
    throw new TestError(`writte(...) espera um texto, recebeu ${fmt(text)}`, true);
  }
  const b = { name: "writte", sel: null, keys: [], text: String(text) };
  b.task = enqueue(
    () => `writte(${q(b.text)})${selDesc(b)}${keyDesc(b)}`,
    async () => {
      let el;
      if (b.sel) {
        el = await actionable(b);
      } else {
        el = frameDoc().activeElement;
        if (!el || el === el.ownerDocument.body) throw new TestError("writte(...) sem .OnClass/.OnId/...: nenhum campo está focado", true);
      }
      if (!isTextual(el)) {
        throw new TestError(`writte só funciona em <input> e <textarea> de texto, mas ${b.sel ? selLabel(b) : "o elemento focado"} é <${el.tagName.toLowerCase()}${isInput(el) ? " type=" + el.type : ""}>`);
      }
      await typeInto(el, b.text);
      for (const [key, n] of b.keys) {
        for (let i = 0; i < n; i++) await pressKey(frameDoc().activeElement || el, key);
      }
    },
  );
  const key = (k) => (n) => void b.keys.push([k, n === undefined ? 1 : Number(n)]);
  return mk(b, {
    ...selMethods(b),
    ClickEnter: key("Enter"),
    ClickTab: key("Tab"),
    ClickEsc: key("Escape"),
    ClickSpace: key(" "),
    ClickKey: (k, n) => b.keys.push([String(k), n === undefined ? 1 : Number(n)]),
  });
};

// Clique de verdade: o mouse do navegador (hit-test, foco e eventos como os de uma
// pessoa). Falha se outro elemento estiver na frente, como o clique real cairia nele.
async function realClick(b, el) {
  el.scrollIntoView({ block: "center", inline: "center" });
  const d = el.ownerDocument;
  const pt = await waitFor(() => {
    const r = el.getBoundingClientRect();
    const x = r.left + r.width / 2;
    const y = r.top + r.height / 2;
    const hit = d.elementFromPoint(x, y);
    if (!hit) return `${selLabel(b)} está fora da área visível`;
    if (hit !== el && !el.contains(hit)) {
      const cls = typeof hit.className === "string" && hit.className.trim() ? "." + hit.className.trim().split(/\s+/).join(".") : "";
      return `${selLabel(b)} está coberto por <${hit.tagName.toLowerCase()}${hit.id ? "#" + hit.id : ""}${cls}>: o clique de verdade cairia nele`;
    }
    return { x, y };
  });
  const f = S.frame.getBoundingClientRect();
  await bridge("/__test/click", { x: f.left + pt.x, y: f.top + pt.y });
  S.pointer = true;
  await nextFrames();
  await settle();
  await settleAnimations();
}

globalThis.click = function click() {
  const b = { name: "click", sel: null, real: false };
  b.task = enqueue(
    () => `click()${selDesc(b)}${b.real ? ".Real()" : ""}`,
    async () => {
      const el = await actionable(b);
      if (b.real) return realClick(b, el);
      el.scrollIntoView({ block: "center", inline: "center" });
      const w = el.ownerDocument.defaultView;
      const r = el.getBoundingClientRect();
      const o = { bubbles: true, cancelable: true, composed: true, view: w, clientX: r.left + r.width / 2, clientY: r.top + r.height / 2, button: 0 };
      el.dispatchEvent(new w.PointerEvent("pointerdown", { ...o, pointerType: "mouse", isPrimary: true }));
      el.dispatchEvent(new w.MouseEvent("mousedown", o));
      const focusable = el.closest("a[href],button,input,select,textarea,[tabindex],[contenteditable]");
      if (focusable) focusEl(focusable);
      else if (el.ownerDocument.activeElement) el.ownerDocument.activeElement.blur();
      el.dispatchEvent(new w.PointerEvent("pointerup", { ...o, pointerType: "mouse", isPrimary: true }));
      el.dispatchEvent(new w.MouseEvent("mouseup", o));
      el.click();
      await settle();
    },
  );
  return mk(b, { ...selMethods(b), Real: () => void (b.real = true) });
};

// ------------------------------------------------------- mouse e captura (CDP)
// O DOM não consegue ativar :hover nem tirar screenshot: para isso o runner
// pede ao servidor de teste (cdp.go), que fala com o navegador.

async function bridge(path, body) {
  let r;
  try {
    r = await fetch(path, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) });
  } catch (e) {
    throw new TestError(`não consegui falar com o servidor de teste (${e && e.message})`, true);
  }
  const j = await r.json().catch(() => ({}));
  if (!r.ok) throw new TestError(j.error || `o servidor de teste respondeu HTTP ${r.status}`, true);
  return j;
}

const nextFrames = () => new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r)));

// Espera as transições e animações finitas da página terminarem. Um menu que
// abre com `transition: visibility` só é focável depois dela; uma pessoa nunca
// aperta Tab 16ms depois de abrir o menu, o teste também não deve. Animações
// infinitas (um fundo que pulsa) não contam. O limite é o --wait, no máximo 2s.
async function settleAnimations() {
  let doc;
  try {
    doc = frameDoc();
  } catch {
    return;
  }
  const end = performance.now() + Math.min(S.wait, 2000);
  for (;;) {
    let pending = [];
    try {
      pending = doc.getAnimations().filter((a) => {
        if (a.playState !== "running") return false;
        const t = a.effect && a.effect.getComputedTiming();
        return t && Number.isFinite(t.endTime);
      });
    } catch {}
    if (!pending.length || performance.now() > end) return;
    await Promise.race([Promise.allSettled(pending.map((a) => a.finished)), sleep(50)]);
  }
}

async function movePointer(x, y) {
  await bridge("/__test/hover", { x, y });
  S.pointer = true;
  await nextFrames();
  await sleep(40);
  await settleAnimations();
}

// o elemento do hover precisa existir e estar visível; desabilitado pode (tooltips)
function visibleEl(b) {
  return waitFor(() => {
    const el = pick(b);
    if (!el) return `não encontrei ${selLabel(b)}`;
    if (!isVisible(el)) return `${selLabel(b)} existe mas não está visível`;
    return el;
  });
}

globalThis.hover = function hover() {
  const b = { name: "hover", sel: null };
  b.task = enqueue(
    () => `hover()${selDesc(b)}`,
    async () => {
      const el = await visibleEl(b);
      el.scrollIntoView({ block: "center", inline: "center" });
      const r = el.getBoundingClientRect();
      const f = S.frame.getBoundingClientRect();
      await movePointer(f.left + r.left + r.width / 2, f.top + r.top + r.height / 2);
    },
  );
  return mk(b, selMethods(b));
};

// tira o mouse de cima dos elementos: leva o ponteiro para fora da janela
globalThis.unhover = function unhover() {
  return thenable(enqueue(() => "unhover()", () => movePointer(-1, -1)));
};

// ------------------------------------------------------------- foco e teclado

globalThis.focus = function focus() {
  const b = { name: "focus", sel: null };
  b.task = enqueue(
    () => `focus()${selDesc(b)}`,
    async () => {
      const el = await actionable(b);
      el.scrollIntoView({ block: "center", inline: "center" });
      focusEl(el);
      if (el.ownerDocument.activeElement !== el) {
        throw new TestError(`${selLabel(b)} não pode receber foco (um <div> precisa de tabindex)`);
      }
      await nextFrames();
      await settleAnimations();
    },
  );
  return mk(b, selMethods(b));
};

// tira o foco do elemento que o tem
globalThis.unfocus = function unfocus() {
  return thenable(
    enqueue(
      () => "unfocus()",
      async () => {
        const el = frameDoc().activeElement;
        if (el && el !== el.ownerDocument.body) el.blur();
        await nextFrames();
        await settleAnimations();
      },
    ),
  );
};

const NAMED_KEYS = {
  Tab: { code: "Tab", vk: 9 },
  Enter: { code: "Enter", vk: 13, text: "\r" },
  Escape: { code: "Escape", vk: 27 },
  Space: { key: " ", code: "Space", vk: 32, text: " " },
  Backspace: { code: "Backspace", vk: 8 },
  Delete: { code: "Delete", vk: 46 },
  ArrowLeft: { code: "ArrowLeft", vk: 37 },
  ArrowUp: { code: "ArrowUp", vk: 38 },
  ArrowRight: { code: "ArrowRight", vk: 39 },
  ArrowDown: { code: "ArrowDown", vk: 40 },
  Home: { code: "Home", vk: 36 },
  End: { code: "End", vk: 35 },
  PageUp: { code: "PageUp", vk: 33 },
  PageDown: { code: "PageDown", vk: 34 },
};
const MODIFIERS = { alt: 1, ctrl: 2, control: 2, meta: 4, cmd: 4, shift: 8 };

// "Shift+Tab", "Enter", "ArrowDown", "a", "Ctrl+a" → o que o protocolo espera
function parseKey(spec) {
  if (typeof spec !== "string" || spec === "") throw new TestError(`press(...) espera o nome de uma tecla, recebeu ${fmt(spec)}`, true);
  const parts = spec === "+" ? ["+"] : spec.split("+");
  let key = parts.pop();
  let mods = 0;
  for (const m of parts) {
    const bit = MODIFIERS[m.toLowerCase()];
    if (!bit) throw new TestError(`press(${q(spec)}): modificador desconhecido ${q(m)} (use Shift, Ctrl, Alt ou Meta)`, true);
    mods |= bit;
  }
  if (key === " ") key = "Space";
  const named = NAMED_KEYS[key] || NAMED_KEYS[Object.keys(NAMED_KEYS).find((k) => k.toLowerCase() === key.toLowerCase())];
  if (named) return { key: named.key || Object.keys(NAMED_KEYS).find((k) => NAMED_KEYS[k] === named), code: named.code, vk: named.vk, text: mods & 6 ? "" : named.text || "", modifiers: mods };
  if ([...key].length !== 1) {
    throw new TestError(`press(${q(spec)}): tecla desconhecida ${q(key)}. Use um caractere ou: ${Object.keys(NAMED_KEYS).join(", ")}`, true);
  }
  const shifted = mods & 8 ? key.toUpperCase() : key;
  const isLetter = /^[a-z]$/i.test(key);
  const isDigit = /^[0-9]$/.test(key);
  return {
    key: shifted,
    code: isLetter ? "Key" + key.toUpperCase() : isDigit ? "Digit" + key : "",
    vk: isLetter ? key.toUpperCase().charCodeAt(0) : isDigit ? key.charCodeAt(0) : 0,
    // com Ctrl/Alt/Meta é atalho, não digitação
    text: mods & 7 ? "" : shifted,
    modifiers: mods,
  };
}

// Tecla de verdade: vai para o elemento que tem o foco, como um teclado faria.
globalThis.press = function press(spec, times) {
  const k = parseKey(spec);
  const n = times === undefined ? 1 : times;
  if (!Number.isInteger(n) || n < 1 || n > 1000) throw new TestError(`press(${q(spec)}, n): n tem que ser um inteiro de 1 a 1000, recebi ${fmt(times)}`, true);
  return thenable(
    enqueue(
      () => `press(${q(spec)}${times === undefined ? "" : ", " + n})`,
      async () => {
        frameDoc();
        for (let i = 0; i < n; i++) {
          try {
            S.frame.contentWindow.focus(); // o teclado vai para a página, não para o runner
          } catch {}
          await settleAnimations();
          await bridge("/__test/key", k);
          await nextFrames();
          await settle();
          await settleAnimations();
        }
      },
    ),
  );
};

const FREEZE_CSS = "*,*::before,*::after{animation:none!important;transition:none!important;caret-color:transparent!important;scroll-behavior:auto!important}";

async function shot(b, name, opts) {
  const doc = frameDoc();
  const win = doc.defaultView;
  const saved = { w: S.frame.style.width, h: S.frame.style.height };
  const freeze = doc.createElement("style");
  freeze.textContent = FREEZE_CSS;
  doc.head.appendChild(freeze);
  try {
    await nextFrames();
    try {
      await doc.fonts.ready;
    } catch {}
    await Promise.all([...doc.images].map((img) => (img.complete ? 0 : img.decode().catch(() => {}))));

    let el = null;
    if (b.sel) {
      el = await visibleEl(b);
      el.scrollIntoView({ block: "center", inline: "center" });
    }
    const f = () => S.frame.getBoundingClientRect();
    // a região tem que caber na janela: se não couber, a janela cresce só durante a captura
    let region = () => {
      if (el) {
        const r = el.getBoundingClientRect();
        return { x: f().left + r.left, y: f().top + r.top, width: r.width, height: r.height };
      }
      return { x: f().left, y: f().top, width: f().width, height: f().height };
    };
    let rg = region();
    const needW = Math.max(innerWidth, Math.ceil(rg.x + rg.width));
    let needH = Math.max(innerHeight, Math.ceil(rg.y + rg.height));
    let resize = needW > innerWidth || needH > innerHeight;
    if (resize && el) {
      // a página dentro do iframe também precisa de espaço para o elemento inteiro
      const abs = el.getBoundingClientRect().top + win.scrollY;
      const h = Math.ceil(abs + el.getBoundingClientRect().height);
      if (h > S.frame.getBoundingClientRect().height) {
        S.frame.style.height = h + "px";
        await nextFrames();
      }
      win.scrollTo(0, 0);
      await nextFrames();
      el.scrollIntoView({ block: "start", inline: "start" });
      rg = region();
      needH = Math.max(innerHeight, Math.ceil(rg.y + rg.height));
    }
    if (rg.width < 1 || rg.height < 1) throw new TestError(`${b.sel ? selLabel(b) : "a página"} não tem tamanho (${rg.width}x${rg.height}): não há o que capturar`);
    return await bridge("/__test/snapshot", {
      suite: S.suite.file,
      name,
      x: rg.x,
      y: rg.y,
      width: rg.width,
      height: rg.height,
      resize,
      viewportWidth: needW,
      viewportHeight: needH,
      maxDiffRatio: opts.maxDiffRatio,
    });
  } finally {
    freeze.remove();
    S.frame.style.width = saved.w;
    S.frame.style.height = saved.h;
  }
}

function shotFailure(b, name, r) {
  const where = b.sel ? selLabel(b) : "a página";
  const files = [r.baseline && `baseline: ${r.baseline}`, r.actual && `atual:    ${r.actual}`, r.diffFile && `diff:     ${r.diffFile}`].filter(Boolean);
  // sem --keep-screenshots a captura e o diff não são gravados: diz como vê-los
  const seeDiff = r.kept ? "" : "\n      para ver a diferença: pierrot test --keep-screenshots";
  let head;
  if (r.status === "missing") head = `${where} não tem baseline "${name}". ${r.message}`;
  else if (r.message) head = `${where} difere do baseline "${name}": ${r.message}`;
  else head = `${where} difere do baseline "${name}": ${r.diff} de ${r.total} pixels (${(r.ratio * 100).toFixed(2)}%), o limite é ${(r.limit * 100).toFixed(2)}%`;
  return new TestError(`${head}\n      ${files.join("\n      ")}${seeDiff}\n      se a mudança é intencional: pierrot test -u`);
}

// ------------------------------------------------------------------- expect()

const kebab = (s) => s.replace(/[A-Z]/g, (c) => "-" + c.toLowerCase());

function cssOf(el, prop) {
  const w = el.ownerDocument.defaultView;
  return w.getComputedStyle(el).getPropertyValue(kebab(prop));
}

// "red" e "rgb(255, 0, 0)" são o mesmo valor: o navegador normaliza os dois
function cssNormalized(el, prop, value) {
  const d = el.ownerDocument;
  const probe = d.createElement("div");
  probe.style.setProperty(kebab(prop), value);
  if (probe.style.getPropertyValue(kebab(prop)) === "") return value;
  (el.parentElement || d.body).appendChild(probe);
  const v = d.defaultView.getComputedStyle(probe).getPropertyValue(kebab(prop));
  probe.remove();
  return v;
}

function urlMatches(expected) {
  const want = new URL(absURL(expected instanceof URL ? expected.href : expected));
  const have = new URL(S.frame.contentWindow.location.href);
  const trim = (p) => (p.length > 1 ? p.replace(/\/+$/, "") : p);
  return want.origin === have.origin && trim(want.pathname) === trim(have.pathname) && (!want.search || want.search === have.search) && (!want.hash || want.hash === have.hash);
}

const textOf = (el) => norm(el.textContent);
const matchText = (got, want) => (want instanceof RegExp ? want.test(got) : got === norm(want));

// cada matcher devolve null (passou) ou o motivo da falha
const PAGE = {
  toBeVisible: (b) => {
    const el = pick(b);
    return !el ? `não encontrei ${selLabel(b)}` : isVisible(el) ? null : `${selLabel(b)} existe mas não está visível`;
  },
  toBeHidden: (b) => (queryAll(b).some(isVisible) ? `${selLabel(b)} está visível` : null),
  toExist: (b) => (queryAll(b).length ? null : `${selLabel(b)} não existe`),
  toNotExist: (b) => {
    const n = queryAll(b).length;
    return n ? `${selLabel(b)} existe (${n})` : null;
  },
  toHaveText: (b, [want]) => {
    const el = pick(b);
    if (!el) return `não encontrei ${selLabel(b)}`;
    const got = textOf(el);
    return matchText(got, want) ? null : `${selLabel(b)} tem o texto ${q(got)}, esperado ${q(want instanceof RegExp ? want : norm(want))}`;
  },
  toContainText: (b, [want]) => {
    const el = pick(b);
    if (!el) return `não encontrei ${selLabel(b)}`;
    const got = textOf(el);
    return (want instanceof RegExp ? want.test(got) : got.includes(norm(want))) ? null : `${selLabel(b)} tem o texto ${q(got)}, que não contém ${q(want)}`;
  },
  toHaveValue: (b, [want]) => {
    const el = pick(b);
    if (!el) return `não encontrei ${selLabel(b)}`;
    return el.value === String(want) ? null : `${selLabel(b)} tem o valor ${q(el.value)}, esperado ${q(String(want))}`;
  },
  toHaveAttribute: (b, [name, want]) => {
    const el = pick(b);
    if (!el) return `não encontrei ${selLabel(b)}`;
    const got = el.getAttribute(name);
    if (got === null) return `${selLabel(b)} não tem o atributo ${name}`;
    return want === undefined || got === String(want) ? null : `${selLabel(b)} tem ${name}=${q(got)}, esperado ${q(String(want))}`;
  },
  toHaveCSS: (b, [prop, want]) => {
    const el = pick(b);
    if (!el) return `não encontrei ${selLabel(b)}`;
    const got = cssOf(el, prop);
    return got === String(want) || got === cssNormalized(el, prop, String(want)) ? null : `${selLabel(b)} tem ${prop}: ${got}, esperado ${want}`;
  },
  toHaveCount: (b, [n]) => {
    const got = queryAll(b).length;
    return got === n ? null : `${selLabel(b)} aparece ${got} vez(es), esperado ${n}`;
  },
  toBeEnabled: (b) => {
    const el = pick(b);
    return !el ? `não encontrei ${selLabel(b)}` : el.disabled ? `${selLabel(b)} está desabilitado` : null;
  },
  toBeDisabled: (b) => {
    const el = pick(b);
    return !el ? `não encontrei ${selLabel(b)}` : el.disabled ? null : `${selLabel(b)} está habilitado`;
  },
  toBeFocused: (b) => {
    const el = pick(b);
    return !el ? `não encontrei ${selLabel(b)}` : el.ownerDocument.activeElement === el ? null : `${selLabel(b)} não está com o foco`;
  },
  toBeOnUrl: (b, [want]) => {
    const have = S.frame.contentWindow.location.href;
    return (want instanceof RegExp ? want.test(have) : urlMatches(want)) ? null : `a página está em ${have}, esperado ${want instanceof RegExp ? want : absURL(want)}`;
  },
  // Toda <img> carregou e nenhum recurso da página (imagem, CSS, fonte, máscara...) deu erro HTTP.
  toHaveNoBrokenAssets: () => {
    const d = frameDoc();
    const w = d.defaultView;
    const broken = [];
    const brokenPaths = new Set();
    for (const img of d.images) {
      if (!img.currentSrc && !img.getAttribute("src")) continue;
      // ainda carregando: tenta de novo; terminou sem largura: quebrada
      if (!img.complete) return `a imagem ${img.getAttribute("src")} ainda está carregando`;
      if (img.naturalWidth === 0) {
        broken.push(img.getAttribute("src"));
        try {
          brokenPaths.add(new URL(img.src).pathname);
        } catch {}
      }
    }
    for (const e of w.performance.getEntriesByType("resource")) {
      // responseStatus é 0 quando o servidor não informa (ex.: data:), então só conta 4xx e 5xx
      if (e.responseStatus < 400) continue;
      const path = new URL(e.name).pathname;
      if (!brokenPaths.has(path)) broken.push(`${path} (HTTP ${e.responseStatus})`); // a <img> já foi contada
    }
    const uniq = [...new Set(broken)];
    return uniq.length ? `${uniq.length} recurso(s) quebrado(s): ${uniq.join(", ")}` : null;
  },
  toHaveTitle: (b, [want]) => {
    const got = norm(frameDoc().title);
    return matchText(got, want) ? null : `o título é ${q(got)}, esperado ${q(want instanceof RegExp ? want : norm(want))}`;
  },
};
const NO_SELECTOR = new Set(["toBeOnUrl", "toHaveTitle", "toHaveNoBrokenAssets"]);

function pageExpect() {
  const out = {};
  for (const [name, check] of Object.entries(PAGE)) {
    out[name] = (...args) => {
      const b = { name: "expect()", sel: null };
      b.task = enqueue(
        () => `expect().${name}(${args.map(q).join(", ")})${selDesc(b)}`,
        async () => {
          if (!NO_SELECTOR.has(name) && !b.sel) queryAll(b);
          await waitFor(() => {
            frameDoc();
            return check(b, args) ?? { ok: true };
          }, "a condição não foi atendida");
        },
      );
      return mk(b, selMethods(b));
    };
  }
  out.toMatchScreenshot = (name, opts) => {
    const b = { name: "expect()", sel: null };
    const o = opts && typeof opts === "object" ? opts : {};
    b.task = enqueue(
      () => `expect().toMatchScreenshot(${[name, opts].filter((v) => v !== undefined).map(q).join(", ")})${selDesc(b)}`,
      async () => {
        if (typeof name !== "string" || !/^[A-Za-z0-9][A-Za-z0-9._-]{0,79}$/.test(name)) {
          throw new TestError(`toMatchScreenshot espera um nome só com letras, números, ponto, hífen e _ (até 80 caracteres), recebeu ${fmt(name)}`, true);
        }
        if (o.maxDiffRatio !== undefined && !(o.maxDiffRatio >= 0 && o.maxDiffRatio <= 1)) {
          throw new TestError(`toMatchScreenshot: maxDiffRatio tem que estar entre 0 e 1, recebi ${fmt(o.maxDiffRatio)}`, true);
        }
        frameDoc();
        // repete enquanto difere: imagens e fontes podem terminar de carregar
        const end = performance.now() + S.wait;
        for (;;) {
          const r = await shot(b, name, o);
          if (r.status === "created") console.log(`baseline criado: ${r.baseline}`);
          if (r.status === "updated") console.log(`baseline atualizado: ${r.baseline}`);
          if (r.status !== "mismatch" && r.status !== "missing") return;
          if (r.status === "missing" || performance.now() > end) throw shotFailure(b, name, r);
          await sleep(150);
        }
      },
    );
    return mk(b, selMethods(b));
  };
  return out;
}

// -------------------------------------------------------------- expect(valor)

function deepEqual(a, b) {
  if (Object.is(a, b)) return true;
  if (typeof a !== "object" || typeof b !== "object" || a === null || b === null) return false;
  if (a instanceof Date && b instanceof Date) return a.getTime() === b.getTime();
  if (a instanceof RegExp && b instanceof RegExp) return String(a) === String(b);
  if (Array.isArray(a) !== Array.isArray(b)) return false;
  const ka = Object.keys(a);
  const kb = Object.keys(b);
  return ka.length === kb.length && ka.every((k) => Object.prototype.hasOwnProperty.call(b, k) && deepEqual(a[k], b[k]));
}

function valueExpect(actual, negate) {
  const check = (name, args, pass, what) => {
    if (pass === negate) {
      const e = new TestError(`esperava ${fmt(actual)} ${negate ? "não " : ""}${what}`);
      e.step = `expect(${fmt(actual)}).${negate ? "not." : ""}${name}(${args.map(fmt).join(", ")})`;
      throw e;
    }
  };
  const m = {
    toBe: (v) => check("toBe", [v], Object.is(actual, v), `ser ${fmt(v)}`),
    toEqual: (v) => check("toEqual", [v], deepEqual(actual, v), `ser igual a ${fmt(v)}`),
    toBeTrue: () => check("toBeTrue", [], actual === true, "ser true"),
    toBeFalse: () => check("toBeFalse", [], actual === false, "ser false"),
    toBeTruthy: () => check("toBeTruthy", [], !!actual, "ser verdadeiro"),
    toBeFalsy: () => check("toBeFalsy", [], !actual, "ser falso"),
    toBeNull: () => check("toBeNull", [], actual === null, "ser null"),
    toBeUndefined: () => check("toBeUndefined", [], actual === undefined, "ser undefined"),
    toBeDefined: () => check("toBeDefined", [], actual !== undefined, "estar definido"),
    toBeGreaterThan: (v) => check("toBeGreaterThan", [v], actual > v, `ser maior que ${fmt(v)}`),
    toBeLessThan: (v) => check("toBeLessThan", [v], actual < v, `ser menor que ${fmt(v)}`),
    toBeGreaterThanOrEqual: (v) => check("toBeGreaterThanOrEqual", [v], actual >= v, `ser maior ou igual a ${fmt(v)}`),
    toBeLessThanOrEqual: (v) => check("toBeLessThanOrEqual", [v], actual <= v, `ser menor ou igual a ${fmt(v)}`),
    toHaveLength: (n) => check("toHaveLength", [n], actual != null && actual.length === n, `ter tamanho ${n}`),
    toContain: (v) => check("toContain", [v], actual != null && (typeof actual === "string" ? actual.includes(v) : Array.from(actual).some((x) => deepEqual(x, v))), `conter ${fmt(v)}`),
    toBeInstanceOf: (c) => check("toBeInstanceOf", [c], actual instanceof c, `ser instância de ${c && c.name}`),
    toMatch: (re) => {
      const pass = re && typeof re.Validate === "function" ? re.Validate(actual) : re instanceof RegExp ? typeof actual === "string" && re.test(actual) : typeof actual === "string" && actual.includes(String(re));
      check("toMatch", [re], pass, `casar com ${re && re.source !== undefined ? (re instanceof RegExp ? re : re.source) : fmt(re)}`);
    },
    toThrow: (want) => {
      if (typeof actual !== "function") throw new TestError("expect(...).toThrow() espera uma função: expect(() => f())", true);
      let thrown = false;
      let err;
      try {
        actual();
      } catch (e) {
        thrown = true;
        err = e;
      }
      const msg = err && err.message !== undefined ? String(err.message) : String(err);
      const pass = thrown && (want === undefined || (typeof want === "string" ? msg.includes(want) : want instanceof RegExp ? want.test(msg) : typeof want === "function" ? err instanceof want : true));
      const what = want === undefined ? "lançar um erro" : `lançar um erro com ${typeof want === "function" ? want.name : q(want)}`;
      const e = pass === negate ? new TestError(`esperava a função ${negate ? "não " : ""}${what}${thrown ? `, mas lançou ${q(msg)}` : negate ? "" : ", mas ela não lançou nada"}`) : null;
      if (e) {
        e.step = `expect(função).${negate ? "not." : ""}toThrow(${want === undefined ? "" : q(want)})`;
        throw e;
      }
    },
  };
  Object.defineProperty(m, "not", { get: () => valueExpect(actual, !negate) });
  return m;
}

globalThis.expect = function expect(...args) {
  return args.length === 0 ? pageExpect() : valueExpect(args[0], false);
};

// ---------------------------------------------------------------------- time

const UNITS = { msec: 1, sec: 1e3, min: 6e4, hr: 36e5, day: 864e5, week: 6048e5, month: 2592e6, year: 31536e6 };
globalThis.time = {
  Sleep(n) {
    n = Number(n);
    if (!(n >= 0)) throw new TestError(`time.Sleep(${fmt(n)}): precisa de um número`, true);
    const out = {};
    for (const [unit, factor] of Object.entries(UNITS)) {
      out[unit] = () =>
        thenable(
          enqueue(
            () => `time.Sleep(${n}).${unit}()`,
            async () => {
              for (let left = n * factor; left > 0; left -= 2 ** 30) await sleep(Math.min(left, 2 ** 30));
            },
          ),
        );
    }
    return out;
  },
};

// -------------------------------------------------------------------- execução

function resetBrowserState() {
  try {
    localStorage.clear();
    sessionStorage.clear();
    for (const c of document.cookie.split(";")) {
      const name = c.split("=")[0].trim();
      if (name) document.cookie = `${name}=; expires=Thu, 01 Jan 1970 00:00:00 GMT; path=/`;
    }
  } catch {}
}

function serialize(e) {
  if (e instanceof TestError) return { message: e.message, step: e.step };
  const message = e && e.message !== undefined ? `${e.name || "Error"}: ${e.message}` : String(e);
  return { message, step: e && e.step, stack: e && e.stack ? String(e.stack).split("\n").slice(1, 5).join("\n") : "" };
}

async function runTest(suite, mod, t) {
  S.current = t.name;
  S.q = { tasks: [], draining: false, failed: null, waiters: [] };
  const queue = S.q;
  const started = performance.now();
  let error = null;
  let timer;
  try {
    const fn = mod.__tests[t.name];
    const args = [];
    if (t.target) {
      resetBrowserState();
      resetFrameSize();
      if (S.pointer) {
        // o hover do teste anterior não pode valer neste
        await bridge("/__test/hover", { x: -1, y: -1 }).catch(() => {});
        S.pointer = false;
      }
      const info = suite.target;
      if (!info.dynamic) await navigate(info.url);
      args.push(makeTarget(info));
    }
    await Promise.race([
      (async () => {
        let thrown = null;
        try {
          await fn(...args);
        } catch (e) {
          thrown = e;
        }
        await idle(queue);
        if (thrown) throw thrown;
        if (queue.failed) throw queue.failed;
      })(),
      new Promise((_, rej) => {
        timer = setTimeout(() => {
          const e = new TestError(`o teste passou de ${S.cfg.timeout}ms`);
          queue.failed = e;
          rej(e);
        }, S.cfg.timeout);
      }),
    ]);
  } catch (e) {
    error = serialize(e);
  } finally {
    clearTimeout(timer);
    if (t.target) {
      S.frame.src = "about:blank";
      resetFrameSize();
    }
  }
  S.current = "";
  await post({ type: "test", file: suite.file, name: t.name, status: error ? "fail" : "pass", ms: Math.round(performance.now() - started), error });
}

async function main() {
  const cfg = await (await fetch("/__test/manifest.json")).json();
  S.cfg = cfg;
  S.wait = cfg.wait;
  S.rnd = mulberry32(cfg.seed);
  const filter = cfg.filter ? new RegExp(cfg.filter, "i") : null;
  for (const suite of cfg.suites) {
    S.suite = suite;
    await post({ type: "suite", file: suite.file });
    let mod;
    try {
      mod = await import(suite.bundle);
    } catch (e) {
      await post({ type: "suite-error", file: suite.file, error: serialize(e) });
      continue;
    }
    for (const t of suite.tests) {
      if (!filter || filter.test(t.name)) await runTest(suite, mod, t);
    }
  }
  await post({ type: "done" });
}

main().catch((e) => post({ type: "fatal", error: serialize(e) }));
