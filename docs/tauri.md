# Pierrot + Tauri (app desktop)

O Tauri abre a janela (webview do sistema) e roda o backend em Rust. O Pierrot continua sendo a UI: o `pierrot build` gera a pasta estática que o Tauri carrega.

## Começar

Pré-requisitos: Rust (`rustup`), `cargo install tauri-cli --version '^2'` e, no Linux, `libwebkit2gtk-4.1-dev`.

```sh
cd meu-site
pierrot tauri init     # cria src-tauri/ (conf, Cargo.toml, main.rs, ícone provisório)
pierrot tauri dev      # abre a janela, com hot reload
pierrot tauri build    # gera o instalador
```

`pierrot tauri dev` roda `cargo tauri dev`; o `tauri.conf.json` gerado chama `pierrot dev --no-open --strict-port` (sem abrir navegador, sem trocar de porta). Editar um `.pierrot` recarrega a janela; editar `src-tauri/src/*.rs` recompila o Rust.

## Chamar o Rust: `tauri.Invoke`

```rust
// src-tauri/src/main.rs
#[tauri::command]
fn ola(nome: String) -> String { format!("Olá, {nome}!") }
// ... .invoke_handler(tauri::generate_handler![ola])
```

```pierrot
<script>
    let texto = "";
    async function abrir() { texto = await tauri.Invoke("ola", { nome: "mundo" }); }
</script>
<button @click={abrir}>chamar</button>
<p>${texto}</p>
```

`tauri.Invoke(comando, args)` devolve uma Promise e atualiza a tela quando ela resolve. Fora do Tauri (num navegador) a Promise é rejeitada. Quando a página usa `tauri.Invoke`, a CSP ganha `connect-src ipc: http://ipc.localhost`.

## O que o build do Tauri muda

`pierrot tauri build` roda `pierrot build --tauri` (você também pode rodar a flag direto). Não há servidor web, então o build deixa de gerar o que só serve hospedagem: `404.html`, `_redirects`, `nginx.conf`, `_headers`, `sitemap.xml` e os `.gz`/`.br` (o Tauri já comprime o que embute). A CSP fica sempre no `<meta>`. O roteador das rotas dinâmicas passa do `404.html` para o `index.html`. Resultado: pasta menor e instalador menor.

## Limites

- O nome do comando e os argumentos não são conferidos entre o Pierrot e o Rust: erro só aparece em execução.
- Rotas dinâmicas (`[id]`) e i18n: sem `404.html`, o roteador vai dentro do `index.html` da raiz (o Tauri entrega esse arquivo para caminhos desconhecidos). Ele escolhe o idioma (`/post/42` → `/pt-br/post/42`) e leva `/pt-br/post/42` para `pt-br/post/[id]/`. Um caminho desconhecido já com idioma (`/pt-br/nada`) fica na página inicial em vez de mostrar uma página 404.
- O ícone gerado é provisório: use `cargo tauri icon <png>` e liste os arquivos em `bundle.icon`.
