# Pierrot + Tauri (app desktop)

O Tauri abre a janela (webview do sistema) e roda o backend em Rust. O Pierrot continua sendo a UI. No projeto só existe **um** arquivo Rust, o `src-tauri/src/main.rs`: o `tauri.conf.json`, o `Cargo.toml`, o `build.rs`, as capabilities, o ícone e o `target/` são gerados no cache (`~/pierrot/cache/tauri/<projeto>/`, ou `$PIERROT_HOME`) a partir do `settings.json`. Nada disso entra no git.

## Começar

Pré-requisitos: Rust (`rustup`), `cargo install tauri-cli --version '^2'` e, no Linux, `libwebkit2gtk-4.1-dev`.

```sh
pierrot tauri init     # cria src-tauri/src/main.rs (em pasta vazia, cria o projeto Pierrot também)
pierrot tauri dev      # abre a janela, com hot reload
pierrot tauri build    # gera o instalador
```

A saída do `cargo tauri` é limpa: some o ruído conhecido (`Running DevCommand`, `Info Watching ... for changes`, o aviso `Gtk-WARNING ... cache version is different`), o cache aparece como `<cache do pierrot>` e os caminhos do projeto saem relativos (`src-tauri/src/main.rs:12:14`). Erros e avisos do Rust passam inteiros. Use `pierrot tauri dev -v` para ver tudo como vem.

`pierrot tauri dev` serve o site no próprio processo (sem abrir navegador, sem trocar de porta) e roda `cargo tauri dev` apontando para ele. Editar um `.pierrot` recarrega a janela; editar o `main.rs` recompila o Rust.

## Configurar: seção `tauri` do settings.json

Tudo é opcional:

```json
{
  "tauri": {
    "name": "Meu App",
    "identifier": "com.empresa.meuapp",
    "version": "1.2.0",
    "width": 1200,
    "height": 800,
    "icon": "./assets/icon.png",
    "dependencies": { "rusqlite": "0.31" }
  }
}
```

Os padrões vêm de `app.name`, `app.version` e `dev.host`/`dev.port`; `identifier` é `com.pierrot.<nome>`. `icon` é um PNG quadrado com transparência; sem ele vai um ícone provisório. `dependencies` são crates extras para o seu `main.rs`: `"0.12"` é só a versão, `"0.12 +json +stream"` liga features, e um texto que começa com `{` é uma tabela TOML completa. O `Cargo.toml` gerado já vem com perfil de release enxuto (`opt-level = "s"`, `lto`, `strip`), então o binário sai menor e o `build` demora mais.

## Chamar o Rust: import de `.rs`

Importe a função direto do arquivo Rust, como num import de TypeScript. `@tauri/` aponta para `src-tauri/src/`.

```rust
// src-tauri/src/commands.rs
#[tauri::command]
pub fn ola(nome: String, vezes: u32) -> String { format!("Olá, {nome}! ").repeat(vezes as usize) }

#[tauri::command]
pub async fn ler(caminho: String, limite: Option<usize>) -> Result<String, String> { /* ... */ }

// src-tauri/src/main.rs: mod commands; ... generate_handler![commands::ola, commands::ler]
```

```pierrot
<script>
    import { ola, ler as lerArquivo } from "@tauri/commands.rs";

    let texto = "";
    async function abrir() { texto = await ola("mundo", 3); }
</script>
<button @click={abrir}>chamar</button>
<p>${texto}</p>
```

O compilador lê os `.rs` de `src-tauri/src/` (ignora comentários e strings; entende assinaturas em várias linhas, `pub`, `async`, genéricos e `rename_all`), remove o import e troca cada chamada por um `invoke` com os nomes dos parâmetros. `State`, `AppHandle` e `Window` não contam como argumentos. Parâmetros `Option<T>` podem ser omitidos, e `Result<T, E>` vira uma Promise que rejeita com o `E`.

**O que o `pierrot build` e o `pierrot dev` conferem:**

- o arquivo `.rs`, a função e o `#[tauri::command]` existem, e o comando está em `generate_handler![...]`;
- o número de argumentos;
- o tipo do que você passa, quando o compilador consegue provar: literais, variáveis com `let x: tipo` ou valor inicial, props, parâmetros anotados, o retorno de outra função Rust, e operadores simples (`a + 1`, `a > b`, ``` `oi ${x}` ```). Esquecer o `await` também é erro;
- literais numéricos contra o tipo Rust (`-1` em `u32`, `1.5` em `u32`, `300` em `u8`);
- variáveis anotadas (`let n: number = "x"`, `n = await ola(...)`) e props tipadas de componentes (`<Card titulo={n} />` com `let titulo: string;`).

Tipos do Pierrot e do Rust se encontram assim: `string` ↔ `String`/`&str`/`PathBuf`/`char` (o tipo `regex` conta como texto); `number` ↔ inteiros e floats; `boolean` ↔ `bool`; `T[]` ↔ `Vec<T>`, arrays e slices; `Ref<T>` tem o tipo T. 
## Structs e enums do Rust

Os tipos que você cria no Rust (com `#[derive(Serialize, Deserialize)]`) podem ser importados do mesmo jeito e usados como tipo no `<script>` e nas props:

```rust
// src-tauri/src/models.rs
#[derive(Serialize, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct Usuario { pub id: u32, pub nome_completo: String, pub email: Option<String>, pub papel: Papel }

#[derive(Serialize, Deserialize)]
#[serde(rename_all = "lowercase")]
pub enum Papel { Admin, Membro }
```

```pierrot
<script>
    import { buscar, salvar } from "@tauri/commands.rs";
    import { Usuario } from "@tauri/models.rs";   // import de tipo: não vai para o JS

    let u: Usuario;
    async function carregar() { u = await buscar(1); }     // buscar devolve Usuario
    async function gravar() {
        await salvar({ id: 1, nomeCompleto: "Ana", papel: "admin" });
    }
</script>
<p>${u.nomeCompleto}</p>
```

- O retorno dos comandos tem o tipo do Rust (`Result<Usuario, String>` dá `Usuario`; `Vec<Usuario>` dá uma lista de `Usuario`), então `u.nomeCompleto` é um texto e `u.nomee` é erro (`o campo "nomee" não existe em Usuario (campos: ...)`), inclusive dentro do template.
- Um objeto literal passado a um parâmetro `Usuario` é conferido: campo que falta (`um objeto sem o campo "nomeCompleto"`), campo que não existe e tipo errado (`um objeto em que id é um texto`). `{ ...resto }` desliga a conferência dos campos que faltam.
- Enums só de variantes simples viram texto restrito: `"dono"` onde só existe `"admin" | "membro"` é erro.
- Os nomes seguem o serde: `rename_all`, `rename`, `skip`, `default`, `skip_serializing_if` (o campo vira opcional) e `Option<T>`. Os nomes são os do JSON (`nomeCompleto`), não os do Rust.
- Fora do que o compilador lê, o tipo fica desconhecido e nada é conferido: tipos genéricos próprios, enums com dados, `tag`/`untagged`/`flatten`/`transparent`, e tipos de outras crates (`chrono::DateTime`, `uuid::Uuid`). Importar um desses dá um erro explicando o motivo; use o tipo sem anotação. O `serde` continua conferindo tudo em execução.

**Regra de garantia:** só dá erro o que o compilador *prova* errado. Se o tipo de uma expressão não é conhecido (`let x;`, retorno de uma função sua sem anotação, `JSON.parse(...)`), a chamada passa sem erro. Nesse caso, no `pierrot dev` cada chamada confere os tipos em execução e rejeita com uma mensagem clara (`ola(vezes): esperado uint, recebeu string ("a")`); no build de produção quem confere é o `serde`, que rejeita o valor e rejeita a Promise. Os tipos dentro do Rust (structs, enums) quem confere é o `rustc`.

`tauri.Invoke("nome", { ... })` continua existindo para comandos gerados por macro (que o compilador não enxerga) ou nomes dinâmicos. Dentro dele nada é conferido.

Quando a página chama funções Rust (por import ou por `tauri.Invoke`), a CSP ganha `connect-src ipc: http://ipc.localhost`. Fora do Tauri (num navegador) a chamada é rejeitada.

## Editor (extensão do VS Code)

Com a extensão do Pierrot e o `pierrot` no PATH (`make install`), o editor entende o Tauri:

- **Erros ao digitar:** `pierrot check` agora também roda a análise do projeto (imports de `@tauri/`, número e tipo dos argumentos, campos de struct, props tipadas) sobre o texto do editor, mesmo sem salvar, para os arquivos que o `main.pierrot` alcança. Salvar um `.rs` reconfere as páginas abertas.
- **Tipos das funções Rust:** a extensão chama `pierrot tauri types`, que gera declarações TypeScript dos `#[tauri::command]` e dos structs/enums. Com elas, `import { ola } from "@tauri/commands.rs"` ganha hover com a assinatura, autocompletar dos nomes dentro das chaves e dos arquivos `.rs` depois do `@tauri/`, e ir para a definição (F12 abre o `fn` ou o `struct` no `.rs`).
- **`tauri.Invoke`** aparece no autocompletar, e há os snippets `tauri-import` e `tauri-page`.
- O schema do `settings.json` conhece a seção `tauri`.

As declarações ficam em uma pasta temporária e são refeitas quando um `.rs` muda. Os erros do `pierrot check` apontam a linha 1 do arquivo quando o compilador não tem a posição exata.

## O que o build do Tauri muda

`pierrot tauri build` compila com `pierrot build --tauri` (a flag também funciona direto). Não há servidor web, então o build deixa de gerar o que só serve hospedagem: `404.html`, `_redirects`, `nginx.conf`, `_headers`, `sitemap.xml` e os `.gz`/`.br` (o Tauri já comprime o que embute). A CSP fica sempre no `<meta>`. O roteador das rotas dinâmicas e do i18n passa do `404.html` para o `index.html` da raiz: o Tauri entrega esse arquivo para caminhos desconhecidos, e ele escolhe o idioma (`/post/42` → `/pt-br/post/42`) e leva `/pt-br/post/42` para `pt-br/post/[id]/`. Um caminho desconhecido já com idioma (`/pt-br/nada`) fica na página inicial em vez de mostrar uma página 404.

## Limites

- Os imports de `@tauri/` são de uma linha só, como os de componentes. Comandos gerados por macro não são vistos; use `tauri.Invoke`.
- As mensagens de tipo apontam o arquivo (linha 1), não a linha exata.
- `cargo tauri icon` e outros comandos do tauri-cli rodam dentro do cache, não do projeto; use `tauri.icon` no settings.
- O primeiro `cargo tauri dev` compila o Tauri inteiro e demora; o `target/` fica no cache e é reaproveitado.
