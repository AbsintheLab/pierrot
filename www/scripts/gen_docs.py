#!/usr/bin/env python3
"""Gera as páginas de documentação do site (www/src/pages/doc/<slug>/index.pierrot)
a partir dos arquivos de docs/*.md. Os .md são a fonte; não edite as páginas geradas.

    python3 www/scripts/gen_docs.py

Só a biblioteca padrão. Entende o subconjunto de Markdown que os docs usam:
títulos, parágrafos, listas (com aninhamento), tabelas, citações, blocos de código,
`código`, **negrito** e [links](url).
"""
import html
import json
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
OUT = ROOT / "www" / "src" / "pages" / "doc"

# slug da página, arquivo fonte, descrição (set.Description aceita só texto literal)
PAGES = [
    ("linguagem", "docs/metodos.md", "Referência da linguagem .pierrot: set, get, client, time, template, componentes, imports e settings.json."),
    ("cli", "docs/cli.md", "Todos os comandos do pierrot: init, dev, build, check, test, get, download e tauri."),
    ("testes", "docs/testes.md", "Testes em .pierrot: clicar, escrever, conferir a página, funções TypeScript e screenshots."),
    ("i18n", "docs/i18n.md", "Site com vários idiomas usando set.I18N e ${i18n.chave}."),
    ("tauri", "docs/tauri.md", "App desktop com Tauri: comandos Rust importados direto no .pierrot, com tipos conferidos."),
    ("deploy", "docs/deploy.md", "Publicar o site: rotas dinâmicas, nginx, GitHub Pages, Netlify e Cloudflare Pages."),
]

# arquivo .md -> rota do site (para reescrever links entre docs)
LINKS = {
    "metodos.md": "/doc/linguagem", "cli.md": "/doc/cli", "testes.md": "/doc/testes",
    "i18n.md": "/doc/i18n", "tauri.md": "/doc/tauri", "deploy.md": "/doc/deploy",
}


def slug(text: str) -> str:
    """Âncora no estilo do GitHub (mantém acentos)."""
    text = re.sub(r"`", "", text).lower()
    text = re.sub(r"[^\w\s-]", "", text)
    return re.sub(r"\s", "-", text.strip())


def esc(text: str) -> str:
    """Texto seguro para o template: sem HTML, sem ${} e sem @diretivas."""
    return html.escape(text, quote=True).replace("$", "&#36;").replace("@", "&#64;")


def fix_href(url: str) -> str:
    m = re.match(r"^(?:\.{1,2}/)*(?:docs/)?([\w-]+\.md)(#.*)?$", url)
    if m and m.group(1) in LINKS:
        return LINKS[m.group(1)] + (m.group(2) or "")
    if url.startswith("../README.md#rotas-din"):
        return "/doc/deploy"
    return url


LINK = re.compile(r"\[((?:[^\]`]|`[^`]*`)+)\]\(([^)\s]+)\)")


def inline(text: str) -> str:
    """Links primeiro (o rótulo pode ter `código`); o resto em inline_plain."""
    out, pos = [], 0
    for m in LINK.finditer(text):
        out.append(inline_plain(text[pos:m.start()]))
        out.append(link(inline_plain(m.group(1)), m.group(2)))
        pos = m.end()
    out.append(inline_plain(text[pos:]))
    return "".join(out)


def inline_plain(text: str) -> str:
    out = []
    for i, part in enumerate(re.split(r"(`[^`]+`)", text)):
        if i % 2:
            out.append("<code>" + esc(part[1:-1]) + "</code>")
        else:
            out.append(re.sub(r"\*\*([^*]+)\*\*", r"<strong>\1</strong>", esc(part)))
    return "".join(out)


def link(label: str, url: str) -> str:
    url = fix_href(url)
    ext = re.match(r"https?://", url)
    attrs = ' target="_blank" rel="noopener noreferrer"' if ext else ""
    return f'<a href="{esc(url)}"{attrs}>{label}</a>'


class Page:
    def code(self, label: str, body: str) -> str:
        # O compilador lê strings do <script> (acusa "i18n." e get.Dotenv("X") em texto),
        # então o código vai no template, com entidades, nunca em constantes.
        # linha que começa em "//" some do template (comentário), até dentro de <pre>
        body = esc("\n".join(re.sub(r"^(\s*)//", "\\1\x00/", l) for l in body.split("\n"))).replace("\x00", "&#47;")
        return (
            '<figure class="codeblock"><figcaption class="codeblock-bar">'
            f'<span class="codeblock-label">{esc(label or "texto")}</span>'
            '<button class="codeblock-copy" type="button">${i18n.ui.copy}</button></figcaption>'
            f'<pre class="codeblock-pre"><code>{body}</code></pre></figure>'
        )

    def blocks(self, lines):
        out, i, n = [], 0, len(lines)
        while i < n:
            line = lines[i]
            if not line.strip():
                i += 1
                continue
            m = re.match(r"^(\s*)```(\S*)\s*$", line)
            if m:
                indent, lang = len(m.group(1)), m.group(2)
                i += 1
                body = []
                while i < n and not re.match(r"^\s*```\s*$", lines[i]):
                    body.append(lines[i][indent:] if lines[i][:indent].strip() == "" else lines[i])
                    i += 1
                i += 1
                out.append(self.code(lang, "\n".join(body)))
                continue
            m = re.match(r"^(#{1,4})\s+(.*)$", line)
            if m:
                level, title = len(m.group(1)), m.group(2).strip()
                out.append(f'<h{level} id="{esc(slug(title))}">{inline(title)}</h{level}>')
                i += 1
                continue
            if re.match(r"^-{3,}\s*$", line):
                i += 1
                continue
            if line.startswith("|") and i + 1 < n and re.match(r"^\|[\s:|-]+\|\s*$", lines[i + 1]):
                head = [c.strip() for c in line.strip().strip("|").split("|")]
                i += 2
                rows = []
                while i < n and lines[i].startswith("|"):
                    rows.append([c.strip() for c in re.split(r"(?<!\\)\|", lines[i].strip().strip("|"))])
                    i += 1
                th = "".join(f"<th>{inline(c)}</th>" for c in head)
                trs = "".join("<tr>" + "".join(f"<td>{inline(c.replace(chr(92) + '|', '|'))}</td>" for c in r) + "</tr>" for r in rows)
                out.append(f'<div class="doc-table"><table><thead><tr>{th}</tr></thead><tbody>{trs}</tbody></table></div>')
                continue
            if line.startswith(">"):
                q = []
                while i < n and lines[i].startswith(">"):
                    q.append(re.sub(r"^>\s?", "", lines[i]))
                    i += 1
                out.append("<blockquote>" + "".join(self.blocks(q)) + "</blockquote>")
                continue
            m = re.match(r"^(\s*)([-*]|\d+\.)\s+(.*)$", line)
            if m:
                base = len(m.group(1))
                ordered = m.group(2)[0].isdigit()
                items = []
                while i < n:
                    m = re.match(r"^(\s*)([-*]|\d+\.)\s+(.*)$", lines[i])
                    if not m or len(m.group(1)) != base:
                        break
                    width = base + len(m.group(2)) + 1
                    item = [m.group(3)]
                    i += 1
                    while i < n:
                        nxt = lines[i]
                        if nxt.strip() == "":
                            # linha em branco continua o item só se a seguinte estiver indentada
                            j = i
                            while j < n and lines[j].strip() == "":
                                j += 1
                            if j < n and len(lines[j]) - len(lines[j].lstrip()) > base:
                                item.extend([""] * (j - i))
                                i = j
                                continue
                            break
                        if len(nxt) - len(nxt.lstrip()) > base:
                            item.append(nxt[width:] if nxt[:width].strip() == "" else nxt.lstrip())
                            i += 1
                            continue
                        break
                    items.append(item)
                    while i < n and lines[i].strip() == "" and i + 1 < n and re.match(r"^(\s*)([-*]|\d+\.)\s+", lines[i + 1]) and len(re.match(r"^(\s*)", lines[i + 1]).group(1)) == base:
                        i += 1
                tag = "ol" if ordered else "ul"
                lis = "".join("<li>" + self.item(it) + "</li>" for it in items)
                out.append(f"<{tag}>{lis}</{tag}>")
                continue
            para = [line.strip()]
            i += 1
            while i < n and lines[i].strip() and not re.match(r"^(\s*```|#{1,4}\s|\||>|\s*([-*]|\d+\.)\s)", lines[i]):
                para.append(lines[i].strip())
                i += 1
            out.append("<p>" + inline(" ".join(para)) + "</p>")
        return out

    def item(self, lines):
        # item de uma linha só: sem <p> dentro do <li>
        parts = self.blocks(lines)
        if len(parts) == 1 and parts[0].startswith("<p>"):
            return parts[0][3:-4]
        if parts and parts[0].startswith("<p>"):
            return parts[0][3:-4] + "".join(parts[1:])
        return "".join(parts)


def convert(slug_name: str, src: Path, description: str) -> str:
    lines = src.read_text(encoding="utf-8").splitlines()
    title = next(re.sub(r"^#\s+", "", l) for l in lines if l.startswith("# "))
    page = Page()
    body = page.blocks([l for l in lines if not l.startswith("# ")][0:] if False else lines[1:])
    plain = re.sub(r"`", "", title)
    safe_title = plain.replace('"', "'")
    current = "idiomas" if slug_name == "i18n" else slug_name
    return f'''<script>
    import "../styles.css";
    import {{ DocSide }} from "../../../components/docside.pierrot";

    set.Title("{safe_title} - Pierrot");
    set.Description("{description.replace('"', "'")}");

    // botão "copiar" de todos os blocos de código da página
    document.addEventListener("click", (e) => {{
        const b = (e.target as HTMLElement).closest("button");
        const code = b && b.closest("figure")?.querySelector("code");
        if (!b || !code) return;
        navigator.clipboard.writeText(code.textContent ?? "");
        const antes = b.textContent;
        b.textContent = "ok";
        setTimeout(() => {{ b.textContent = antes; }}, 1500);
    }});
</script>

<div class="doc">
    <aside class="doc-side">
        <DocSide current="{current}" />
    </aside>

    <article class="doc-body">
        <p class="doc-kicker">${{i18n.doc.reference}}</p>
        <h1>{inline(title)}</h1>
        <p class="doc-note">${{i18n.doc.ptOnly}}</p>
        {chr(10).join("        " + b for b in body).lstrip()}
    </article>
</div>
'''


def main():
    for slug_name, rel, desc in PAGES:
        src = ROOT / rel
        target = OUT / slug_name / "index.pierrot"
        target.parent.mkdir(parents=True, exist_ok=True)
        target.write_text("<!-- gerado por www/scripts/gen_docs.py a partir de " + rel + ": não edite -->\n" + convert(slug_name, src, desc), encoding="utf-8")
        print("gerado", target.relative_to(ROOT))


if __name__ == "__main__":
    sys.exit(main())
