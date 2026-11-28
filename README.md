# Pierrot

Framework web escrito em Go. Compila arquivos `.pierrot` (HTML, CSS e um `<script>` em TypeScript) em uma pasta estática mínima: sem runtime pesado, sem `node_modules` no projeto.

**Versão atual: 0.0.1** (primeira versão estável, fora do beta). Veja a versão instalada com `pierrot --version`.

## Instalação

Precisa de [Go](https://go.dev/dl/) 1.27 ou mais novo.

```sh
git clone https://github.com/ViitoJooj/pierrot.git
cd pierrot
make install   # compila e instala `pierrot` em $GOBIN
pierrot --version
```

## Começar

```sh
pierrot init meu-site
cd meu-site
pierrot dev       # servidor de desenvolvimento com recarga (porta 3000)
pierrot build     # gera ./build, só arquivos estáticos
```

O resultado de `pierrot build` é uma pasta de arquivos: copie para qualquer hospedagem estática.

## Documentação

O site da documentação é feito com o próprio Pierrot (código em [`www/`](www/)) e gerado a partir dos arquivos de [`docs/`](docs/):

| | |
|---|---|
| [Comandos](docs/cli.md) | `init`, `dev`, `build`, `check`, `test`, `get`, `download`, `tauri` e suas opções |
| [Referência da linguagem](docs/metodos.md) | `set`, `get`, `client`, `time`, template, componentes, imports, `settings.json` |
| [Testes](docs/testes.md) | `*_test.pierrot`: clicar, escrever, conferir, screenshots |
| [i18n](docs/i18n.md) | site com vários idiomas |
| [Tauri](docs/tauri.md) | app desktop com Rust |
| [Publicar o site](docs/deploy.md) | rotas dinâmicas, nginx, GitHub Pages, Netlify... |

Para rodar o site da documentação localmente:

```sh
cd www
pierrot dev
```

## Problemas conhecidos (0.0.1)

- No template, uma linha que **começa** com `//` é tratada como comentário e some do HTML (inclusive dentro de `<pre>`). Use `&#47;/` ou indente a linha.
- `set.Title(variavel)` (e os outros `set.*`) com algo que não é texto literal é ignorado sem erro; só o texto entre aspas duplas vale.
- Erros de `dev` e `build` no `<script>` citam um arquivo interno (`index.entry.ts:1:9`) em vez do seu `.pierrot`; `pierrot check` aponta a linha certa.
- `pierrot tauri dev` não recompila o Rust ao salvar o `src-tauri/src/main.rs`; reinicie o comando.

## Editor

A extensão do VS Code (`make extension-install`) colore a linguagem, completa, sublinha erros (usa `pierrot check`) e mostra os tipos das funções Rust.

## Desenvolvimento

```sh
make test    # go test ./...
make check   # gofmt, go vet e testes
```
