# Otimizações de tamanho no build (mínimo de KB)

Data: 2026-07-09. Aprovado pelo usuário (agressividade máxima, purge com scan de HTML+JS).

## Objetivo

Pierrot quer ser o framework mais otimizado; o build estático deve sair com o
mínimo de bytes possível sem mudar o comportamento das páginas.

## Escopo (6 otimizações)

1. **Minificador de HTML** (Go puro, `internal/compiler`): remove indentação,
   linhas em branco e comentários `<!-- -->`. Preserva na íntegra o conteúdo de
   `<pre>`, `<textarea>`, `<script>`, `<style>`. Não colapsa espaço inline
   (só runs de whitespace contendo newline viram um `\n`), então espaçamento
   visual entre elementos inline não muda. Só no build com `minify: true`.
2. **Runtime JS por seção**: `runtimeJS` emite apenas as seções usadas —
   arrays/loops de blocks, exprs, bindvals e o state de bindings só aparecem
   quando têm conteúdo; `__pierrotEsc` só quando há blocks. Página só com
   `@click` ganha um `__pierrotUpdate` mínimo.
3. **Minify do bundle.js completo**: o bundle final (prelude + chunks +
   runtime) passa uma vez pelo esbuild (whitespace + syntax; nunca
   `MinifyIdentifiers` — bindings dependem dos nomes de topo).
4. **Assets com hash compartilhado**: `/pagina/bundle.js|css` viram
   `/p.<hash8>.js|css` na raiz do dist (hash sha1 do conteúdo, 8 hex).
   Páginas com conteúdo idêntico referenciam o mesmo arquivo — 1 download por
   site, cache eterno. `bundleCSS` sai do worker de build para o `renderPage`,
   que devolve `map[nome]conteúdo` para o build gravar.
5. **CSS purge** (flag `build.purgeCss` no settings, default ligado): regra é
   descartada se alguma classe do seletor não aparece como substring no HTML
   da página nem no JS final. Direção segura: substring match gera falso
   positivo que MANTÉM a regra. Sempre preservados: seletores sem classe,
   `@keyframes`, `@font-face`, `@import`, `@charset`, `:root`. Limitação
   conhecida: classe montada por concatenação no JS (`"abert"+"o"`) é
   removida — desligar com `"purgeCss": false`.
6. **Inline de CSS pequeno**: CSS final < 1024 bytes vai em `<style>` no head
   em vez de arquivo (request custa mais que o conteúdo).

## O que não muda

- Dev server: sem minify, css linkado separado, script inline, live reload.
- Semântica de layout (JS do main.pierrot em toda página) e tree-shaking de
  prelude já existente.
- `www/build` versionado não é regenerado.

## Verificação

`go test ./...` (testes novos: MinifyHTML, purgeCSS, runtimeJS seções) e build
fim a fim do projeto de teste comparando bytes antes/depois por artefato.
