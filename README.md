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
pierrot dev pagina.pierrot   # um arquivo solto, com qualquer nome, sem projeto
pierrot build pagina.pierrot # gera build/index.html ao lado do arquivo
pierrot get chart.js      # instala uma lib npm (fica em ~/pierrot, registrada em settings.json)
pierrot download          # instala o que está anotado em settings.lib
pierrot test              # roda os arquivos *_test.pierrot
pierrot check             # aponta erros de sintaxe nos .pierrot, sem compilar
pierrot tauri dev         # abre como app desktop (Tauri); antes: pierrot tauri init
```

O resultado de `pierrot build` é uma pasta de arquivos: copie para qualquer hospedagem estática.

## Testes

Um arquivo `<nome>_test.pierrot` testa o `<nome>.pierrot` (ou `.html`, `.css`...) ao lado dele: abre a página num navegador sem janela, clica, escreve, confere o resultado e também testa funções TypeScript. O tipo `regex` (com `Gen()` e `Validate()`) existe nesses arquivos. Veja [docs/testes.md](docs/testes.md).

## Rotas dinâmicas

Uma pasta `src/pages/post/[id]/` vira a rota `/post/:id`; o valor é lido com `get.Param("id")`.

Como o build é estático, `/post/42` não existe como arquivo. Quem resolve é o `404.html`: ele reconhece a rota, manda para `post/[id]/` e a URL original é restaurada antes de `get.Param` ler. Esse trecho só entra no `404.html` quando o projeto tem rota dinâmica.

Para isso funcionar, o servidor precisa entregar o `404.html` quando a URL não existe:

- **GitHub Pages, Cloudflare Pages, Vercel, Netlify:** já fazem isso sozinhos. Não precisa configurar nada.
- **nginx:** precisa de uma regra (receitas abaixo).
- **Caddy e outros servidores:** precisam do equivalente (servir o `404.html` quando o arquivo não existe). O pierrot ainda não gera nem documenta uma receita testada para eles.

### nginx

O `root` aponta para a pasta que o `pierrot build` gerou, que pode ficar em qualquer lugar do disco. O site precisa estar na raiz do domínio, porque os caminhos do build são absolutos (`/_pierrot/...`).

**Receita mínima.** Qualquer URL que não é arquivo cai no `404.html`, e o JS dele leva até a página certa:

```nginx
server {
    listen 80;
    root /var/www/meusite/build;
    index index.html;

    location / { try_files $uri $uri/ /404.html; }
}
```

O servidor responde HTTP 200 inclusive para URLs que não existem (o "soft 404"). Serve bem para telas de CRUD, onde SEO não importa.

**Receita completa.** Usa o `nginx.conf` que o build gera, com uma regra para cada rota dinâmica. A rota com id abre direto a página certa, e as URLs que não existem recebem 404 de verdade:

```nginx
server {
    listen 80;
    root /var/www/meusite/build;
    index index.html;

    include /var/www/meusite/build/nginx.conf;     # rotas com [param]

    location / { try_files $uri $uri/ =404; }
    error_page 404 /404.html;
}
```

O `nginx.conf` é gerado de novo a cada `pierrot build`. Use o `include` com o caminho do arquivo, sem copiar o conteúdo, e dê `nginx -s reload` depois de cada deploy. Para chamar uma API no mesmo domínio, acrescente um `location /api/ { proxy_pass ...; }` antes dos outros.

Para Netlify e Cloudflare Pages o build também gera o `_redirects` (automático). Arquivos e pastas que existem de verdade (`/post/new/`) têm prioridade sobre a rota dinâmica.

Limitações: o conteúdo que depende de `get.Param` só aparece depois que o JS roda. Sem as regras acima, a hospedagem responde HTTP 404 nesses acessos, mesmo que o visitante veja a página normalmente. No GitHub Pages, publique com GitHub Actions ou inclua um arquivo `.nojekyll`, senão a pasta `_pierrot/` é ignorada. Os caminhos do build são absolutos (`/_pierrot/...`), então o site precisa estar na raiz do domínio (domínio próprio ou `usuario.github.io`).

## Desenvolvimento

```sh
make test    # go test ./...
make check   # gofmt
```
