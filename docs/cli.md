# Comandos do `pierrot`

```sh
pierrot --version     # pierrot version 0.0.1
pierrot --help
pierrot <comando> --help
```

| Comando | O que faz |
|---|---|
| [`init`](#pierrot-init-nome) | Cria um projeto novo |
| [`dev`](#pierrot-dev-arquivopierrot) | Servidor de desenvolvimento com recarga |
| [`build`](#pierrot-build-arquivopierrot) | Gera a pasta estática |
| [`check`](#pierrot-check-caminho) | Aponta erros de sintaxe, sem compilar |
| [`test`](#pierrot-test-caminho) | Roda os `*_test.pierrot` |
| [`get`](#pierrot-get-pacoteversão) | Instala libs npm |
| [`download`](#pierrot-download) | Instala o que está em `settings.lib` |
| [`tauri`](#pierrot-tauri) | App desktop com Tauri |

Todos os comandos que dependem de projeto procuram o `settings.json` na pasta onde você roda o comando. Todos saem com código `0` quando dão certo e `1` quando falham (erro de compilação, teste que falhou, rede, argumento inválido).

---

## `pierrot init <nome>`

Cria a pasta `<nome>` com um projeto mínimo: `settings.json`, `.gitignore` (já exclui `build/`, `.env` e chaves), `src/main.pierrot` (layout), uma página `home`, uma página `errors` (404) e `src/assets/robots.txt`.

```sh
pierrot init meu-site
cd meu-site
```

O `init` nunca sobrescreve: se algum dos arquivos já existe, ele para com um erro sem gravar nada. `pierrot init .` usa a pasta atual e o nome dela como título.

---

## `pierrot dev [arquivo.pierrot]`

Servidor de desenvolvimento (porta `3000` por padrão). Recompila ao salvar, recarrega a página, troca só o CSS quando só ele mudou e mostra os erros de compilação por cima da página.

| Opção | Faz |
|---|---|
| `--no-open` | Não abre o navegador. |
| `--strict-port` | Falha se a porta estiver ocupada, em vez de usar a próxima (até 20 portas). |

Com um arquivo, roda só ele como site de uma página (veja [arquivo único](#arquivo-único)). As portas e o host vêm do [`settings.json`](./metodos.md#settingsjson) (`dev.port`, `dev.host`, `dev.open`).

---

## `pierrot build [arquivo.pierrot]`

Gera `./build` (ou `prd.build`), só arquivos estáticos, e mostra o tamanho de cada um.

| Opção | Faz |
|---|---|
| `--tauri` | Build para app desktop: sem `404.html`, sitemap, regras de hospedagem nem `.gz`/`.br`. Veja [Tauri](./tauri.md). |

O build baixa as fontes do Google uma vez e as guarda em `~/pierrot/cache/fonts` (`prd.selfHostFonts`). Para publicar, veja [Publicar o site](./deploy.md).

### Arquivo único

`pierrot dev pagina.pierrot` e `pierrot build pagina.pierrot` tratam um `.pierrot` com qualquer nome como o site inteiro (rota `/`), sem `main.pierrot`, pastas nem `settings.json`. O `build` grava em `build/` ao lado do arquivo. Sem rotas e sem i18n.

---

## `pierrot check [caminho...]`

Aponta erros de estrutura e de sintaxe do `<script>` com a linha e a coluna **do seu arquivo**, sem compilar o projeto.

```sh
pierrot check                           # todos os .pierrot do projeto
pierrot check src/pages/home            # uma pasta ou um arquivo
pierrot check --json                    # saída em JSON
pierrot check --stdin --json a.pierrot  # lê o conteúdo da entrada padrão
```

Sai com `1` quando há erros (com `--stdin` sempre sai com `0`: o erro vai no JSON). É o comando que a extensão do VS Code usa para sublinhar erros enquanto você digita.

---

## `pierrot test [caminho...]`

Roda os arquivos `*_test.pierrot` num Chromium sem janela. Precisa de Chrome, Chromium, Edge ou Brave instalado.

| Opção | Faz |
|---|---|
| `--browser caminho` | Navegador a usar (também: `PIERROT_BROWSER`). |
| `--headed` | Abre a janela do navegador. |
| `-t, --filter regex` | Roda só os testes cujo nome casa. |
| `--wait ms` | Quanto as ações e `expect()` esperam (padrão 5000). |
| `--timeout ms` | Máximo por teste (padrão 60000). |
| `--seed n` | Semente dos valores de `Gen()`. |
| `-u, --update-snapshots` | Regrava os baselines de `toMatchScreenshot`. |
| `--keep-screenshots` | Guarda a captura e o diff das falhas. |

Tudo sobre como escrever testes está em [Testes](./testes.md).

---

## `pierrot get [pacote[@versão]...]`

Instala libs npm **com as dependências** em `~/pierrot/pkg/mod` (nada de `node_modules` no projeto) e anota versão e hash em `settings.lib`.

```sh
pierrot get chart.js
pierrot get chart.js@4
pierrot get                # sem argumentos: reresolve e instala o que está em settings.lib
```

Depois, `import { Chart } from "chart.js";` no `<script>`. Importar uma lib que não está em `settings.lib` dá erro de build.

---

## `pierrot download`

Instala **exatamente** o que `settings.lib` anota, nas versões e com os hashes de lá, sem resolver nada de novo e sem mexer no `settings.json`. Libs que já estão no cache não usam a rede. Rode depois de clonar o projeto ou trocar de máquina (`get` adiciona e atualiza; `download` reproduz).

---

## `pierrot tauri`

App desktop com Tauri. Precisa de Rust, `cargo install tauri-cli --version '^2'` e, no Linux, `libwebkit2gtk-4.1-dev`.

| Subcomando | Faz |
|---|---|
| `tauri init` | Cria `src-tauri/src/main.rs` (em pasta vazia, cria o projeto Pierrot também). Não sobrescreve. |
| `tauri dev` | Serve o site e abre a janela com hot reload. |
| `tauri build` | Gera o instalador (`build --tauri` + `cargo tauri build`). |
| `tauri types` | Escreve em JSON as declarações TypeScript dos comandos Rust (usado pela extensão). |

`-v, --verbose` mostra a saída completa do `cargo tauri`. Veja [Tauri](./tauri.md).

---

## Variáveis de ambiente

| Variável | Faz |
|---|---|
| `PIERROT_HOME` | Raiz do cache e das libs (padrão `~/pierrot`). |
| `PIERROT_BROWSER` | Navegador do `pierrot test`. |
| `CI` | Faz o `toMatchScreenshot` falhar quando não há baseline. |

## Autocompletar do shell

`pierrot completion bash|zsh|fish|powershell` gera o script de autocompletar (veja `pierrot completion --help`).
