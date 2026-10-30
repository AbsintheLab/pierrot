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
Como o build é estático, o servidor precisa reescrever `/post/42` para `post/[id]/index.html`. Quando o projeto tem rotas dinâmicas, o build gera as regras prontas:

- `_redirects` — Netlify e Cloudflare Pages.
- `nginx.pierrot.conf` — nginx; coloque `include` dele dentro do bloco `server { ... }`.

Arquivos e pastas que existem de verdade (`/post/new/`) têm prioridade sobre a reescrita.

Limitação: o conteúdo que depende de `get.Param` só aparece depois que o JS roda; o HTML estático dessas páginas sai sem ele.

## Desenvolvimento

```sh
make test    # go test ./...
make check   # gofmt
```
