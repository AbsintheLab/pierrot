# Editores

| Pasta | Editor | O que tem |
|---|---|---|
| `vscode/` | VS Code, VSCodium | Extensão original: cores, autocompletar, snippets, erros (`pierrot check`), tipos Rust do Tauri. |
| `zed/` | Zed | Autocompletar e erros pelo servidor de linguagem `shared/lsp.js`. |
| `jetbrains/` | IntelliJ IDEA e outras IDEs JetBrains | Autocompletar em `.pierrot` e `*_test.pierrot`. |
| `shared/` | Zed (copiado) e JetBrains | Catálogo (`catalog.json`), motor (`complete.js`), servidor LSP (`lsp.js`) e testes. |

## O que é completado

Os dados seguem a referência de `docs/` e as tabelas de `vscode/extension.js`.

- **Metadados e rotas:** `set.*`, `get.*`, `client.Redirect(...).newTab()`, `time.Sleep(n).unidade()`, `tauri.Invoke`.
- **Template:** diretivas `@if`, `@else`, `@end`, `@endif`, `@for`, `@break`; eventos `@click`, `@input`...; `@bind` e `@click` com as variáveis e funções do arquivo; `<` com os componentes importados e `Page`; `${i18n.chave}` com as chaves do idioma padrão.
- **Testes:** `expect()` e `expect(valor)`, seletores `.On*`, `click()` com `.Real()` e `Click*`, `writte`, `press`, `hover`, `focus`, `target.Goto/Resize`, `get.Env`, `var x: regex` com `Gen()`/`Validate()`.
- **settings.json / .yaml / .yml:** chaves de `app`, `dev`, `prd`, `lib` e `tauri`, com tipo e padrão, e valores de booleanos, `csp` e `fontSubset`. XML não é completado.

Zed mostra também os erros de `pierrot check` enquanto você digita. Ele usa o binário `pierrot` do PATH; para outro caminho, defina `PIERROT_BIN`.

## Build e instalação

Depois de mudar `shared/`, rode:

```bash
node extension/sync.js
node --test extension/shared/test/
```

### Zed

Em Zed, abra a paleta de comandos e rode `zed: install dev extension`. Escolha a pasta `extension/zed`. Zed compila a parte Rust e roda `node server/lsp.js`, então é preciso ter Node disponível.

### JetBrains

```bash
cd extension/jetbrains
gradle wrapper          # uma vez, se ainda não houver o wrapper
./gradlew buildPlugin   # o zip sai em build/distributions/
```

Instale o zip em *Settings → Plugins → ⚙ → Install Plugin from Disk*.

Limitação: o plugin JetBrains não tem i18n nem erros do `pierrot check`, e ainda não foi compilado aqui.

## Manter em sincronia

Quando um método, chave de `settings.json` ou matcher de teste mudar no Pierrot, atualize `shared/catalog.json` e, se for uma regra nova, `shared/complete.js` e o port em `jetbrains/src/main/kotlin/dev/pierrot/PierrotCompletionContributor.kt`. Depois rode `node extension/sync.js`.
