# Testes

Um arquivo `<nome>_test.pierrot` testa o arquivo `<nome>` que está ao lado dele. É um `<script>` TypeScript só de testes; o `pierrot test` compila cada um e roda num navegador Chromium sem janela, então funções TypeScript e páginas (`.pierrot`, `.html`, `.css`...) são testadas no mesmo lugar.

```
src/pages/login/
├── index.pierrot          a página
├── index_test.pierrot     os testes dela
└── validate.ts
```

```sh
pierrot test                                       # todos os *_test.pierrot do projeto
pierrot test src/pages/login                       # os de uma pasta
pierrot test src/pages/login/index_test.pierrot    # um arquivo
```

Precisa de um navegador baseado em Chromium (Chrome, Chromium, Edge ou Brave) instalado. Para escolher qual: `--browser` ou a variável `PIERROT_BROWSER`.

A extensão do VS Code reconhece esses arquivos (`*_test.pierrot`): colore o tipo `regex` e `writte`/`click`/`expect`, completa a API de teste (seletores, matchers, `Gen`/`Validate`, `get.Env`) e traz os snippets `testpage`, `testfn` e `regex`.

- [Exemplo](#exemplo)
- [Como o arquivo é lido](#como-o-arquivo-é-lido)
- [O tipo `regex`](#o-tipo-regex)
- [`get.Env`](#getenv)
- [Ações na página](#ações-na-página)
- [`hover()` e `unhover()`](#hover-e-unhover)
- [Foco e teclado: `focus()`, `unfocus()`, `press()`](#foco-e-teclado-focus-unfocus-press)
- [`expect()` na página](#expect-na-página)
- [Screenshots: `toMatchScreenshot`](#screenshots-tomatchscreenshot)
- [`expect(valor)`](#expectvalor)
- [Execução](#execução)
- [Opções do comando](#opções-do-comando)

---

## Exemplo

`src/pages/login/index_test.pierrot`:

```pierrot
<script>
    import { validateEmail, formatLoginPayload } from "./validate.ts";

    var endpoint:string = get.Env("ENDPOINT");
    var email:regex = "/^[a-z]{5,8}@murkio\.com$/";
    var password:regex = "[a-z]";

    function PlayWritter(target) {
        writte(email.Gen()).OnClass("emailInput").ClickEnter(3).ClickTab();
        time.Sleep(1).sec();
        writte(password.Gen()).OnID("password");
        click().OnClass("buttonEnter");

        expect().toBeVisible().onClass("welcome-badge");
        expect().toHaveText("Painel Principal").onTag("h1");
        expect().toBeOnUrl(endpoint + "/dashboard");
    }

    function TestLoginFunctions() {
        expect(validateEmail(email.Gen())).toBeTrue();
        expect(validateEmail("email-invalido")).toBeFalse();
        expect(() => validateEmail("")).toThrow("Email não pode ser vazio");
    }
</script>
```

Saída:

```
src/pages/login/index_test.pierrot
  ✓ PlayWritter (1.4s)
  ✓ TestLoginFunctions (4ms)

Testes:   2 passou(aram) (2 no total)
```

O comando sai com código 1 se algum teste falhar, o arquivo não compilar ou o navegador não responder.

---

## Como o arquivo é lido

- O arquivo tem só um bloco `<script>`; fora dele não pode haver nada (não há template). Os erros apontam a linha do arquivo.
- **O alvo é o arquivo de mesmo nome, ao lado**: `index_test.pierrot` testa `index.pierrot`. Se houver mais de um, vale o primeiro desta ordem: `.pierrot`, `.html`, `.htm`, `.css`, `.ts`, `.tsx`, `.js`, `.mjs`, `.jsx`, `.svg`.
- **Cada função de topo é um teste**, e o nome não importa. Comece o nome com `_` para uma função ser só um auxiliar. Arrow functions e funções dentro de outras funções nunca são testes.
- Uma função **com um parâmetro** (`function PlayWritter(target)`) recebe o alvo e testa a página: antes dela, o alvo é aberto do zero (sem `localStorage`, `sessionStorage` e cookies da execução anterior). O nome do parâmetro é livre; mais de um dá erro.
- Uma função **sem parâmetro** não abre página; serve para testar funções TypeScript. Um arquivo só com esse tipo de teste nem precisa de alvo ao lado.
- Os testes rodam na ordem do arquivo. O primeiro erro de um teste o encerra.
- `import` funciona como em qualquer TypeScript: `./arquivo.ts` relativo ao arquivo de teste (e libs de `settings.lib`).
- `console.log` dentro do teste aparece na saída, abaixo do arquivo.
- Um `_test.pierrot` nunca vira página do site: só `index.pierrot` em `src/pages/` vira rota.
- **Um arquivo de teste vazio é ignorado**, não é erro: serve de espaço reservado para testes futuros. O `pierrot test` avisa (`aviso: src/pages/x/index_test.pierrot está vazio, ignorado`), conta no resumo (`Ignorados: 1 arquivo(s) vazio(s)`) e roda os outros normalmente. O `pierrot check` e o editor também não marcam erro. "Vazio" é só espaços, linhas em branco ou BOM: qualquer outro conteúdo é conferido como sempre, e um `<script>` sem nenhuma função de teste continua sendo erro, porque costuma ser engano. Se **todos** os arquivos pedidos estiverem vazios, aí sim o comando falha (`nenhum teste para rodar`), já que nada foi testado.

### O que o alvo abre

| Alvo | O que o teste abre |
|---|---|
| `.pierrot` | A rota dessa página no site compilado (o projeto inteiro é compilado com o `settings.json`). Vale página de `src/pages/*/index.pierrot`, o fallback (`/404.html`) e o layout (`/`). Componentes não viram rota e dão erro. |
| `.html` e outros (`.svg`...) | O arquivo direto, servido a partir da pasta dele (`./estilo.css` e `/estilo.css` resolvem). |
| `.css` | Uma página em branco com a folha carregada. |
| `.js`, `.ts` | Uma página em branco que executa o script (empacotado com o esbuild). |

Uma página de rota dinâmica (`pages/post/[id]/index.pierrot`) não é aberta sozinha: use `target.Goto("/post/42")` no teste.

O parâmetro recebido tem `file`, `kind`, `url`, `Goto(caminho)` (navega para um caminho do site ou uma URL) e `Resize(largura, altura?)` (veja abaixo).

### Tamanho da janela

`target.Resize(largura, altura?)` muda o tamanho da área da página, em pixels (inteiros de 1 a 10000; sem `altura`, mantém a atual). Os `@media` e a `innerWidth` da página respondem na hora, então dá para testar o layout responsivo:

```ts
function PlayMobile(target) {
    expect().toBeVisible().onClass("login");
    target.Resize(560);
    expect().toBeHidden().onClass("login");
    expect().toHaveCSS("height", "96px").onClass("header");
}
```

A largura padrão é 1280 (a altura útil fica um pouco abaixo de 800, por causa da barra do navegador). Como as demais ações, `Resize` entra na fila e roda em ordem. O tamanho volta ao padrão a cada teste, então um `Resize` nunca vaza para o teste seguinte.

> O site de teste é compilado com `prd.mangleNames` desligado, para que `.OnClass("campo")` funcione mesmo com `minify` ligado.

---

## O tipo `regex`

Só vale em arquivos de teste. O valor tem que ser uma **string literal** (sem variável ou `${}`), como nos `set.*` do Pierrot; qualquer outra coisa dá erro de compilação.

```ts
var email:regex = "/^[a-z]{5,8}@murkio\.com$/";
var senha:regex = "[a-z]";
```

A string é o regex. Pode vir com barras e flags (`"/^oi$/i"`) ou só o padrão (`"[a-z]"`). Ela é lida **como está**: `"\d+"` é o regex `\d+` (sem dobrar a barra invertida).

| Método | Faz |
|---|---|
| `email.Gen()` | Devolve um valor aleatório que casa com o regex. |
| `email.Validate(valor)` | `true` se o valor casa. Aceita texto, número e booleano; qualquer outra coisa dá `false`. |

- `Validate` usa o `RegExp` do JavaScript (`test`): sem `^...$`, basta o padrão aparecer em algum lugar do valor.
- `Gen` entende a sintaxe comum: classes (`[a-z]`, `\d`, `\w`), grupos, alternância (`a|b`), quantificadores (`*`, `+`, `?`, `{n,m}`) e `i`. Lookahead (`(?=...)`) e backreference (`\1`) não são suportados por `Gen`: ele dá erro dizendo o motivo, e `Validate` continua funcionando. `*` e `+` geram até 8 repetições a mais que o mínimo.
- Os valores vêm de uma semente (`--seed`), então uma execução pode ser repetida.
- Também funciona como argumento: `expect(valor).toMatch(email)`.

---

## `get.Env`

`get.Env("NOME")` troca a chamada pelo valor da variável **na hora de compilar o teste**. Procura primeiro no ambiente do processo e depois no arquivo `dev.dotenv` do `settings.json`. O argumento tem que ser uma string literal; se a variável não existe, o teste não compila.

```ts
var endpoint:string = get.Env("ENDPOINT");
```

Se o valor for uma URL (`http://localhost:3000`), qualquer URL que comece com ela, em `toBeOnUrl` e `Goto`, aponta para o servidor de teste. Assim `expect().toBeOnUrl(endpoint + "/dashboard")` funciona sem o site estar rodando em outro lugar.

---

## Ações na página

As ações entram numa fila e rodam **em ordem**, depois que o código síncrono da função termina. Elas esperam sozinhas (até `--wait` ms) o elemento existir, ficar visível e habilitado. Todas podem ser usadas com `await`, que espera aquela ação terminar.

Os nomes dos métodos não diferenciam maiúsculas de minúsculas: `.OnClass`, `.onClass` e `.OnID`/`.onId` valem igual.

### Escolher o elemento

| Método | Elemento |
|---|---|
| `.OnClass("a b")` | Com as classes `a` e `b`. |
| `.OnId("x")` / `.OnID("x")` | Com `id="x"`. |
| `.OnTag("h1")` | Com a tag. |
| `.OnName("email")` | Com `name="email"`. |
| `.OnPlaceholder("Seu nome")` | Com esse `placeholder`. |
| `.OnText("Entrar")` | O elemento mais interno que contém o texto. |
| `.OnSelector("form > input")` | Seletor CSS qualquer. |

Havendo vários, vale o primeiro visível.

### `writte(texto)`

Escreve num `<input>` ou `<textarea>` (em outro elemento dá erro). Troca o conteúdo atual e digita caractere a caractere, disparando `keydown`, `input`, `keyup` e, no fim, `change`, então `@bind` e `@input` reagem como se a pessoa estivesse digitando.

```ts
writte("ana").OnPlaceholder("nome");
writte(email.Gen()).OnClass("emailInput").ClickEnter(3).ClickTab();
```

Depois de escrever, pode apertar teclas, na ordem em que foram chamadas: `.ClickEnter(n)`, `.ClickTab(n)`, `.ClickEsc(n)`, `.ClickSpace(n)` e `.ClickKey("ArrowDown", n)` (`n` é o número de vezes, padrão 1). `Enter` num campo de formulário envia o formulário; `Tab` passa o foco ao próximo campo. Sem `.On...`, escreve no campo que está com o foco.

### `click()`

```ts
click().OnClass("buttonEnter");
```

Rola até o elemento e clica (eventos de ponteiro e `click`). Espera uma navegação que o clique tenha iniciado terminar.

Por padrão o clique é **simulado** no DOM (`isTrusted: false`), o que basta para quase tudo. Acrescente `.Real()` para um clique de mouse **de verdade**, feito pelo navegador:

```ts
click().OnClass("buttonEnter").Real();
```

O clique real:
- tem eventos com `isTrusted: true`;
- cai no elemento que está na frente do ponto, então **falha se algo cobre o elemento** (`#alvo está coberto por <div#overlay>`), em vez de clicar nele por baixo;
- respeita o foco do mouse: um botão clicado com o mouse fica focado, mas **não** casa com `:focus-visible` (o simulado casa). Use `.Real()` para testar o estilo de foco que uma pessoa com mouse veria.

Como o `hover()`, espera as transições CSS terminarem antes de seguir.

### `hover()` e `unhover()`

```ts
hover().OnClass("menu-servicos");
expect().toBeVisible().onClass("painel-servicos");
unhover();
expect().toBeHidden().onClass("painel-servicos");
```

`hover()` leva o ponteiro do mouse até o centro do elemento (rolando até ele). É um movimento de mouse **de verdade**, feito pelo navegador, então o `:hover` do CSS, `mouseenter` e `mouseover` funcionam, o que os eventos simulados do `click()` não conseguem. Menus que só abrem no hover, tooltips e estilos `:hover` ficam testáveis; use `expect().toHaveCSS(...)`, que espera as transições.

`unhover()` tira o ponteiro de cima da página. O ponteiro também volta para fora da página ao começar cada teste, então um hover nunca vaza para o teste seguinte.

Precisa do navegador aberto com a porta de depuração (o `pierrot test` já faz isso, só em `127.0.0.1`).

### Foco e teclado: `focus()`, `unfocus()`, `press()`

```ts
focus().OnClass("lm-trigger");           // foca sem clicar
expect().toBeVisible().onClass("lm-card");   // :focus-within abriu o menu
press("Tab");                            // teclado de verdade
press("Shift+Tab", 2);
press("Enter");
unfocus();
```

- **`focus()`** foca o elemento sem clicar nele (rola até ele). Se o elemento não pode receber foco (um `<div>` sem `tabindex`), o teste falha dizendo isso.
- **`unfocus()`** tira o foco do elemento focado.
- **`press(tecla, n?)`** aperta uma tecla `n` vezes (padrão 1) e a entrega ao elemento focado como um teclado entregaria: os eventos têm `isTrusted: true`, o `Tab` segue a ordem real de foco do navegador (pula `disabled`, `visibility: hidden`, itens de um menu ainda fechado, e entra em grupos de rádio no marcado), `Enter` e `Espaço` ativam botões e links, as setas mexem em `<select>` e grupos de rádio, e caracteres digitam em campos.

Teclas aceitas: um caractere (`"a"`, `"7"`), `Tab`, `Enter`, `Escape`, `Space`, `Backspace`, `Delete`, `ArrowUp`, `ArrowDown`, `ArrowLeft`, `ArrowRight`, `Home`, `End`, `PageUp` e `PageDown`, com os modificadores `Shift`, `Ctrl`, `Alt` e `Meta` (`"Shift+Tab"`, `"Ctrl+a"`).

`hover()`, `focus()`, `unfocus()` e `press()` esperam as transições e animações CSS finitas da página terminarem (no máximo `--wait`, até 2s) antes de seguir. Sem isso, um menu que abre com `transition: visibility` ainda não teria os itens focáveis quando o `Tab` chegasse; uma pessoa nunca faz isso em 16ms. Animações infinitas não contam.

Para conferir o foco: `expect().toBeFocused().onId("campo")`, ou um seletor com pseudoclasse, como `expect().toHaveCount(0).onSelector(":focus")` e `.onSelector(".menu:focus-within")`.

> **Diferença entre `press` e `.ClickTab()` / `.ClickEnter()` do `writte`:** esses são eventos simulados no DOM, com uma lista própria de elementos para o Tab. Servem para preencher formulários; para testar a navegação por teclado (acessibilidade, menus, `:focus-visible`), use `press`.

### `time.Sleep(n).unidade()`

Mesma sintaxe do Pierrot (`msec`, `sec`, `min`, `hr`, `day`, `week`, `month`, `year`). Sem unidade dá erro de compilação.

---

## `expect()` na página

`expect()` **sem argumentos** testa a página. Repete a checagem até passar ou até o tempo de `--wait` acabar (útil depois de um clique que navega).

```ts
expect().toBeVisible().onClass("welcome-badge");
expect().toHaveCSS("border-color", "red").onClass("emailInput");
expect().toBeOnUrl("/dashboard");
```

| Matcher | Passa quando |
|---|---|
| `toBeVisible()` | O elemento existe e está visível. |
| `toBeHidden()` | Não existe ou não está visível. |
| `toExist()` / `toNotExist()` | Existe / não existe. |
| `toHaveText(texto)` | O texto do elemento é igual ao dado (espaços em excesso são ignorados). Aceita `RegExp`. |
| `toContainText(texto)` | O texto contém o dado. Aceita `RegExp`. |
| `toHaveValue(valor)` | O `value` do campo é o dado. |
| `toHaveAttribute(nome, valor?)` | Tem o atributo (e o valor, se dado). |
| `toHaveCSS(propriedade, valor)` | O estilo calculado é o dado. `"red"` e `"rgb(255, 0, 0)"` são o mesmo valor. |
| `toHaveCount(n)` | O seletor aparece `n` vezes. |
| `toBeEnabled()` / `toBeDisabled()` | O campo está habilitado / desabilitado. |
| `toBeFocused()` | O elemento tem o foco. |
| `toBeOnUrl(url)` | A página está nessa URL. Aceita caminho (`"/dashboard"`), URL completa ou `RegExp`. Barra final, e `?`/`#` quando não pedidos, são ignorados. |
| `toHaveTitle(texto)` | O `<title>` é o dado. |
| `toHaveNoBrokenAssets()` | Toda `<img>` carregou e nenhum recurso da página (imagem, CSS, fonte, `mask`/`background` em CSS) respondeu 4xx ou 5xx. A mensagem lista os quebrados. Pega o que uma mudança de caminhos esquece. |

Todos, menos `toBeOnUrl`, `toHaveTitle`, `toHaveNoBrokenAssets` e `toMatchScreenshot` (veja [Screenshots](#screenshots-tomatchscreenshot)), pedem o `.On...` do elemento.

---

## Screenshots: `toMatchScreenshot`

```ts
function VisualHero(target) {
    expect().toMatchScreenshot("hero").onClass("hero");     // um elemento
    expect().toMatchScreenshot("pagina");                   // a área visível da página
    expect().toMatchScreenshot("badge", { maxDiffRatio: 0.005 }).onClass("badge");
}
```

Compara a captura com um **baseline** (PNG). Os baselines ficam no **cache do pierrot**, fora do projeto e do git, como as fontes e as libs:

```
~/pierrot/cache/screenshots/<projeto>-<hash>/
└── src/pages/home/index_test/
    ├── hero.png
    └── badge.png
```

`<projeto>-<hash>` é o nome da pasta do projeto mais um pedaço do hash do caminho dele, então dois projetos nunca dividem baselines. `PIERROT_HOME` muda a raiz (`~/pierrot`). O projeto não ganha nenhuma pasta nem arquivo novo.

- **Primeira vez:** sem baseline, o teste cria o `.png` no cache e passa (`baseline criado: ~/pierrot/cache/...` na saída). Os baselines persistem entre execuções, então a partir da segunda o teste compara de verdade. Se a variável de ambiente `CI` estiver definida e não houver baseline, falha: restaure `~/pierrot/cache/screenshots/` do cache do pipeline ou gere com `pierrot test -u`.
- **Mudança intencional:** `pierrot test -u` (`--update-snapshots`) regrava os baselines.
- **Falhas não deixam rastro:** por padrão a captura e o diff de uma falha **não são gravados**; a mensagem traz a quantidade de pixels diferentes e a dica de como ver. Rode com `pierrot test --keep-screenshots` para guardar `<nome>.actual.png` (a captura) e `<nome>.diff.png` (vermelho onde difere) em `~/pierrot/cache/screenshot-failures/<projeto>-<hash>/`; a saída mostra os caminhos. Essa pasta é apagada na execução seguinte e sempre que os testes rodam sem a flag.
- **Tolerância:** um pixel conta como igual se cada canal varia até 16 (antialias). O teste passa com até `maxDiffRatio` dos pixels diferentes (padrão `0.001`, ou seja 0,1%). Tamanho diferente sempre reprova.
- **Sem `.On...`** captura a área visível da página; com `.On...`, só o elemento. Um elemento maior que a janela é capturado inteiro.
- **Animações e transições são desligadas** durante a captura, e o teste espera as fontes e imagens carregarem. Se a captura ainda difere, repete até `--wait`.
- O nome só aceita letras, números, `.`, `-` e `_` (até 80 caracteres).

O navegador de teste abre com renderização estabilizada (`--font-render-hinting=none`, `--disable-lcd-text`, `--force-color-profile=srgb`), o que reduz a variação do antialias do texto entre máquinas. Mesmo assim, o resultado ainda pode variar com:

- **As fontes.** Com `selfHostFonts` (o padrão), o build baixa as fontes do Google e guarda em `~/pierrot/cache/fonts`. Se o Google publicar uma versão nova da fonte, ou o CI começar sem esse cache, o texto muda. No CI, guarde essa pasta no cache do pipeline.
- **A versão do Chromium e do sistema** (FreeType, por exemplo). Gere e confira os baselines no mesmo ambiente em que o teste vai rodar, de preferência o próprio CI.

Na prática, o mesmo navegador com as mesmas fontes reproduz os baselines byte a byte: os do Murkio passaram duas execuções seguidas e também com as fontes baixadas do zero.

Como os baselines não ficam no projeto, eles **não são compartilhados** por git: cada máquina (e o CI) gera os seus na primeira execução. Isso evita imagens binárias no repositório, mas significa que uma regressão só é pega a partir da segunda execução naquela máquina. Para o CI, guarde `~/pierrot/cache/screenshots/` no cache do pipeline, e use `-u` num job inicial para criá-los.

Para apagar os baselines de um projeto, remova a pasta dele em `~/pierrot/cache/screenshots/`.

---

## `expect(valor)`

`expect(valor)` **com argumento** é uma asserção comum sobre um valor e roda na hora. Use `.not` para negar.

| Matcher | Passa quando |
|---|---|
| `toBe(x)` | `Object.is(valor, x)`. |
| `toEqual(x)` | Igual por conteúdo (objetos, listas, datas). |
| `toBeTrue()` / `toBeFalse()` | É exatamente `true` / `false`. |
| `toBeTruthy()` / `toBeFalsy()` | É verdadeiro / falso. |
| `toBeNull()`, `toBeUndefined()`, `toBeDefined()` | Como o nome diz. |
| `toBeGreaterThan(n)`, `toBeLessThan(n)`, `toBeGreaterThanOrEqual(n)`, `toBeLessThanOrEqual(n)` | Comparações. |
| `toHaveLength(n)` | `valor.length === n`. |
| `toContain(x)` | Texto ou lista contém `x`. |
| `toBeInstanceOf(C)` | `valor instanceof C`. |
| `toMatch(x)` | Casa com um `RegExp`, uma variável `:regex` ou, se `x` for texto, o contém. |
| `toThrow(msg?)` | `valor` é uma função que lança erro (com `msg` no texto, casando o `RegExp` ou sendo instância da classe). |

```ts
expect(isPasswordStrong("123")).toBeFalse();
expect(formatLoginPayload("a@b.c", "123")).toEqual({ email: "a@b.c", passHash: "321" });
expect(() => validateEmail("")).toThrow("Email não pode ser vazio");
```

---

## Execução

- A página testada fica num `<iframe>` do mesmo servidor local do teste; o runner lê e comanda o DOM dela diretamente. Os eventos de `click()` e `writte()` são simulados no DOM (`event.isTrusted` é `false`); `hover()` e `press()` são do navegador de verdade (`isTrusted` é `true`).
- `alert`, `confirm` e `prompt` da página são silenciados para não travar o teste.
- O site é compilado com o `settings.json` do diretório onde você roda o comando. Sem `settings.json` ainda dá para testar funções, `.html`, `.css` e scripts soltos.
- O navegador usa um perfil temporário, apagado ao final.
- O comando só abre o navegador depois que todos os arquivos de teste compilam; erros de compilação saem antes, com arquivo e linha.
- Cada teste tem um tempo máximo (`--timeout`); quando acaba, ele falha e o próximo roda.

---

## Opções do comando

```sh
pierrot test [caminho...] [opções]
```

| Opção | Faz |
|---|---|
| `--wait ms` | Quanto tempo as ações e `expect()` esperam (padrão 5000). |
| `--timeout ms` | Tempo máximo por teste (padrão 60000). |
| `-u, --update-snapshots` | Regrava os baselines de `toMatchScreenshot` com a captura atual. |
| `--keep-screenshots` | Guarda a captura e o diff das falhas de `toMatchScreenshot` em `~/pierrot/cache/screenshot-failures/`. Sem a flag nada é gravado. |
| `-t, --filter regex` | Roda só os testes cujo nome casa (sem diferenciar maiúsculas). |
| `--seed n` | Semente dos valores de `Gen()`. Quando há falha, a saída mostra a semente usada. |
| `--browser caminho` | Navegador a usar (também: `PIERROT_BROWSER`). |
| `--headed` | Abre a janela do navegador, para acompanhar o teste. |
