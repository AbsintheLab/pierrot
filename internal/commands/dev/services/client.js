(() => {
  let box = null;
  const hide = () => {
    if (box) box.remove();
    box = null;
  };
  const show = (message) => {
    hide();
    box = document.createElement("div");
    box.style.cssText = "position:fixed;inset:0;z-index:2147483647;background:rgba(20,10,5,.95);color:#ffd9c2;font:14px/1.5 ui-monospace,monospace;padding:32px;overflow:auto;white-space:pre-wrap";
    const title = document.createElement("div");
    title.style.cssText = "color:#ff7a59;font-weight:700;margin-bottom:12px";
    title.textContent = "Pierrot: erro de compilação (clique para fechar)";
    const body = document.createElement("div");
    body.textContent = message;
    box.append(title, body);
    box.onclick = hide;
    (document.body || document.documentElement).append(box);
  };
  let connected = false;
  const es = new EventSource("/__pierrot/events");
  es.onopen = () => {
    if (connected) location.reload();
    connected = true;
  };
  es.addEventListener("reload", () => location.reload());
  es.addEventListener("ok", hide);
  es.addEventListener("build-error", (e) => show(JSON.parse(e.data).message));
  es.addEventListener("css", (e) => {
    for (const [from, to] of JSON.parse(e.data)) {
      for (const link of document.querySelectorAll("link[rel=stylesheet]")) {
        if (new URL(link.href).pathname !== from) continue;
        const next = link.cloneNode();
        next.href = to;
        next.onload = () => link.remove();
        link.after(next);
      }
    }
    hide();
  });
})();
