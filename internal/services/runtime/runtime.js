let cfg;
const binds = [];
export const init = (c) => {
  cfg = c;
};
let restored;
const segs = () => {
  if (!restored) {
    restored = 1;
    const m = /[?&]_p=([^&]*)/.exec(location.search);
    if (m) {
      try {
        const p = decodeURIComponent(m[1]);
        if (/^\/(?![\/\\])/.test(p)) history.replaceState(null, "", p);
      } catch {}
    }
  }
  return location.pathname.split("/").filter(Boolean);
};
const dec = (s) => {
  try {
    return decodeURIComponent(s);
  } catch {
    return s;
  }
};
export const gPath = (n) => dec(segs()[n - 1] ?? "");
export const gParam = (name) => {
  const i = cfg.route.indexOf("[" + name + "]");
  return i < 0 ? "" : dec(segs()[i] ?? "");
};
export const gStatus = () => cfg.status;
const safeUrl = (u) => {
  u = String(u ?? "").trim();
  const probe = u.replace(/[\u0000- \u007f-\u009f]/g, "");
  const m = /^([a-z][a-z0-9+.-]*):/i.exec(probe);
  return !m || /^(https?|mailto|tel)$/i.test(m[1]) ? u : "#";
};
const URL_ATTRS = /^(href|src|action|formaction|xlink:href|poster|data|cite)$/;
const langUrl = (u) => {
  if (!cfg || !cfg.langs || !/^\/(?![\/\\])/.test(u)) return u;
  const seg = u.slice(1).split(/[\/?#]/)[0];
  const last = u.split(/[?#]/)[0].split("/").pop();
  return cfg.langs.includes(seg) || last.includes(".") ? u : "/" + cfg.lang + u;
};
export const cRedirect = (url) => {
  const u = langUrl(safeUrl(url));
  let tab = false;
  queueMicrotask(() => {
    if (!tab) location.assign(u);
  });
  return {
    newTab: () => {
      tab = true;
      open(u, "_blank", "noopener,noreferrer");
    }
  };
};
const UNITS = { msec: 1, sec: 1e3, min: 6e4, hr: 36e5, day: 864e5, week: 6048e5, month: 2592e6, year: 31536e6 };
export const sleep = (ms) => new Promise(
  (res) => setTimeout(() => {
    res();
    setTimeout(update, 0);
  }, ms)
);
export const tSleep = (n) => {
  const o = {};
  for (const k in UNITS) o[k] = () => sleep(n * UNITS[k]);
  return o;
};
export const tInvoke = (cmd, args) => {
  const t = window.__TAURI__;
  if (!t) return Promise.reject(new Error("tauri.Invoke só funciona dentro do Tauri (pierrot tauri dev)"));
  return t.core.invoke(cmd, args).finally(() => setTimeout(update, 0));
};
const GUARD = {
  string: (v) => typeof v === "string",
  number: (v) => typeof v === "number",
  int: (v) => Number.isInteger(v),
  uint: (v) => Number.isInteger(v) && v >= 0,
  boolean: (v) => typeof v === "boolean",
  array: (v) => Array.isArray(v),
  object: (v) => typeof v === "object" && !Array.isArray(v),
  any: () => true
};
export const tGuard = (cmd, args, spec) => {
  try {
    for (const k in spec) {
      let t = spec[k];
      const opt = t.endsWith("?");
      if (opt) t = t.slice(0, -1);
      const v = args[k];
      if (v == null) {
        if (opt || t === "any") continue;
        throw new TypeError(cmd + "(" + k + "): faltou o argumento (" + t + ")");
      }
      if (!GUARD[t](v)) throw new TypeError(cmd + "(" + k + "): esperado " + t + ", recebeu " + (Array.isArray(v) ? "array" : typeof v) + " (" + JSON.stringify(v) + ")");
    }
  } catch (e) {
    return Promise.reject(e);
  }
  return tInvoke(cmd, args);
};
export const update = () => {
  for (const b of binds) b();
};
const q = (id) => document.getElementById(id);
const str = (x) => x == null ? "" : String(x);
export const v = (fn) => {
  try {
    return str(fn());
  } catch {
    return "";
  }
};
const setAttr = (el, name, value) => {
  if (/^on|^srcdoc$/i.test(name)) return;
  if (URL_ATTRS.test(name.toLowerCase())) value = safeUrl(value);
  if (el.getAttribute(name) !== value) el.setAttribute(name, value);
};
const run = (fn) => (e) => {
  const r = fn(e);
  update();
  if (__ASYNC__ && r && typeof r.then === "function") r.then(update, update);
};
export const after = (p) => {
  if (__ASYNC__ && p && typeof p.then === "function") p.then(update, update);
  return p;
};
export const bindText = (id, fn) => {
  const el = q(id);
  binds.push(() => {
    const s = v(fn);
    if (el.textContent !== s) el.textContent = s;
  });
};
export const bindAttr = (id, name, fn) => {
  const el = q(id);
  binds.push(() => setAttr(el, name, v(fn)));
};
export const on = (id, name, fn) => {
  q(id).addEventListener(name, run(fn));
};
export const bindValue = (id, getter, setter) => {
  const el = q(id);
  binds.push(() => {
    const s = v(getter);
    if (el !== document.activeElement && el.value !== s) el.value = s;
  });
  el.addEventListener("input", () => {
    setter(el.value);
    update();
  });
};
export const t = (s) => document.createTextNode(s);
export const tv = (fn) => t(v(fn));
export const h = (tag, attrs, kids) => {
  const el = document.createElement(tag);
  for (const k in attrs) setAttr(el, k, attrs[k]);
  if (kids) el.append(...kids);
  return el;
};
export const ev = (el, list) => {
  for (const [n, f] of list) el.addEventListener(n, run(f));
  return el;
};
export const bnd = (el, getter, setter) => {
  el.value = v(getter);
  el.addEventListener("input", () => {
    setter(el.value);
    update();
  });
  return el;
};
const fields = (ns) =>
  ns.flatMap((n) => n.nodeType === 1 ? [...(n.matches("input,textarea,select") ? [n] : []), ...n.querySelectorAll("input,textarea,select")] : []);
export const block = (id, fn, inside) => {
  const el = q(id);
  let sig = null;
  let nodes = [];
  binds.push(() => {
    let next;
    try {
      next = fn();
    } catch {
      next = [];
    }
    const s = next.map((n) => n.nodeType === 1 ? n.outerHTML : n.textContent).join("\0");
    if (s === sig) return;
    sig = s;
    const a = document.activeElement;
    const i = fields(inside ? [...el.childNodes] : nodes).indexOf(a);
    const sel = i < 0 ? null : [a.selectionStart, a.selectionEnd];
    if (inside) el.replaceChildren(...next);
    else {
      for (const n of nodes) n.remove();
      nodes = next;
      el.before(...next);
    }
    const f = i < 0 ? null : fields(next)[i];
    if (!f) return;
    f.focus();
    try {
      f.setSelectionRange(...sel);
    } catch {}
  });
};
