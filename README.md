# Pierrot

Framework web escrito em Go. Compila arquivos `.pierrot` (HTML, CSS e um `<script>` em TypeScript/Go-like) em uma pasta estática mínima: sem runtime pesado, sem `node_modules` no projeto.

## Instalação

```sh
make install   # compila e instala `pierrot` em $GOBIN
```

## Uso

```sh
pierrot init meu-site     # cria o projeto
cd meu-site
pierrot dev               # servidor de desenvolvimento com recarga (porta 3000)
pierrot build             # gera ./build, só arquivos estáticos
pierrot get chart.js      # instala uma lib npm (fica em ~/pierrot, registrada em settings.json)
pierrot download          # instala o que está anotado em settings.lib
```

O resultado de `pierrot build` é uma pasta de arquivos: copie para qualquer hospedagem estática.

## Rotas dinâmicas

Uma pasta `src/pages/post/[id]/` vira a rota `/post/:id`; o valor é lido com `get.Param("id")`.

Como o build é estático, `/post/42` não existe como arquivo. Funciona em qualquer hospedagem (GitHub Pages, Cloudflare Pages, Vercel, Netlify, nginx) sem configurar nada: o `404.html` reconhece a rota, manda para `post/[id]/` e a URL original é restaurada antes de `get.Param` ler. Esse trecho só entra no `404.html` quando o projeto tem rota dinâmica.

Para servir direto, sem passar pelo 404, o build também gera as regras prontas:

- `_redirects` — Netlify e Cloudflare Pages (automático).
- `nginx.conf` — nginx; coloque `include` dele dentro do bloco `server { ... }`.

Arquivos e pastas que existem de verdade (`/post/new/`) têm prioridade sobre a rota dinâmica.

Limitações: o conteúdo que depende de `get.Param` só aparece depois que o JS roda, e sem as regras acima a hospedagem responde HTTP 404 nesses acessos (o visitante vê a página normalmente). No GitHub Pages, publique com GitHub Actions ou inclua um arquivo `.nojekyll`, senão a pasta `_pierrot/` é ignorada. Os caminhos do build são absolutos (`/_pierrot/...`), então o site precisa estar na raiz do domínio (domínio próprio ou `usuario.github.io`).

## Desenvolvimento

```sh
make test    # go test ./...
make check   # gofmt
```
