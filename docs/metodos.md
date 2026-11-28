# Referência da linguagem `.pierrot`

Tudo que você pode escrever num arquivo `.pierrot`: os métodos `set`, `get`, `client`, `time` e `tauri` ([docs/tauri.md](./tauri.md)), as diretivas do template, componentes, imports e o `settings.json`.

Um arquivo `.pierrot` tem duas partes: um bloco `<script>` (TypeScript) e, depois dele, o template (HTML com `${}` e `@diretivas`).

```pierrot
<script>
    import "./styles.css";
    let n = 0;
    function inc() { n = n + 1; }
</script>

<main>
    <button @click={inc}>cliquei ${n} vezes</button>
</main>
```

- [Estrutura do projeto e rotas](#estrutura-do-projeto-e-rotas)
- [`set`: metadados da página](#set-metadados-da-página)
- [`get`: ler a URL, o status e variáveis de ambiente](#get-ler-a-url-o-status-e-variáveis-de-ambiente)
- [`client`: navegação](#client-navegação)
- [`time`: esperar](#time-esperar)
- [Template](#template)
- [Componentes e props](#componentes-e-props)
- [Imports](#imports)
- [Restrições de segurança](#restrições-de-segurança)
- [`settings.json`](#settingsjson)
- [Comandos](#comandos)

---

## Estrutura do projeto e rotas

```
meu-site/
├── settings.json
└── src/
    ├── main.pierrot          layout: set.*, <Page />
    ├── styles.css
    ├── assets/               copiado para o build (robots.txt, imagens, fontes...)
    └── pages/
        ├── home/index.pierrot
        ├── errors/index.pierrot
        └── post/[id]/index.pierrot
```

- Cada pasta de `src/pages/` com um `index.pierrot` vira uma rota: `pages/post/` → `/post`.
- Uma pasta entre colchetes é um parâmetro: `pages/post/[id]/` → `/post/:id`. Veja [`get.Param`](#getparamnome).
- A página inicial e a de erro são escolhidas em `main.pierrot` com [`set.Default`](#setdefaultpágina) e [`set.Fallback`](#setfallbackpágina).
- O `main.pierrot` é o **layout**: toda página é desenhada no lugar do `<Page />`.

---

## `set`: metadados da página

Valem em qualquer arquivo de página ou layout, no `<script>`. Todos (menos `Default` e `Fallback`) aceitam **só uma string literal entre aspas duplas**; variáveis e expressões dão erro de build.

```pierrot
<script>
    set.Title("Meu site");
    set.Description("Um site feito com Pierrot");
    set.Charset("UTF-8");
    set.Icon("./assets/favicon.ico");
    set.Robots("./assets/robots.txt");
    set.Llms("./assets/llms.txt");
    set.Sitemap("./assets/sitemap.xml");
    set.I18N("./i18n");
    set.Default(Home);
    set.Fallback(Errors);
</script>
```

### `set.Title(texto)`
Define o `<title>`. Se a página e o layout definirem, vale o da página.

### `set.Description(texto)`
Define `<meta name="description">`.

### `set.Charset(nome)`
Define o `<meta charset>`. O padrão é `UTF-8`.

### `set.Icon(caminho)`
Ícone da aba. O caminho é relativo ao arquivo que chama. Se o arquivo não existir, o build avisa e a página fica sem ícone (`<link rel=icon href=data:,>`, sem erro 404 no navegador).

### `set.Robots(caminho)`
Copia o arquivo para `robots.txt` na raiz do build. Só vale no layout (`main.pierrot`).

### `set.Llms(caminho)`
Copia o arquivo para `llms.txt` na raiz do build. Só vale no layout.

### `set.Sitemap(caminho)`
Publica o `sitemap.xml` na raiz do build. O caminho é relativo ao arquivo que chama, igual ao `set.Robots`. Se o arquivo existir, ele é copiado como está; se não existir, o pierrot gera o sitemap. Sem `set.Sitemap`, o sitemap também é gerado na raiz. Só vale no layout.

O sitemap só é gerado se o [`settings`](#prd) tiver `prd.domain` (ex.: `"https://murkio.com"`); sem o domínio, `set.Sitemap` dá erro. Build, `pierrot dev` e testes geram o arquivo, com uma URL para cada página. A página `404` e as rotas com `[param]` ficam de fora, e com [i18n](./i18n.md) entra uma URL por idioma. Um arquivo seu no caminho de `set.Sitemap` tem prioridade sobre o gerado.

Com `set.Sitemap`, o `pierrot dev` também grava o sitemap gerado nesse caminho, dentro do `src` (por exemplo `src/assets/sitemap.xml`), e o refaz a cada save. Assim você confere o arquivo sem rodar o build. O arquivo gravado leva uma linha de comentário `<!-- gerado pelo pierrot dev ... -->`; é ela que diz ao pierrot que o arquivo é dele. Para escrever o seu à mão, apague essa linha: sem ela o pierrot nunca mais mexe no arquivo. O arquivo não vai para o `.gitignore`: pode (e deve) ir para o git, porque o sitemap é público.

Se o site tem [`set.Robots`](#setrobotscaminho), o build acrescenta `Sitemap: https://meusite.com/sitemap.xml` na última linha do `robots.txt` publicado (o arquivo em `src` não muda). Se o seu `robots.txt` já tem uma linha `Sitemap:`, ele fica como está.

### `set.I18N(pasta)`
Liga o site multi-idioma: cada `.json` da pasta vira um idioma e uma rota (`pt-br.json` → `/pt-br/`), e `${i18n.chave}` no template é traduzido no build. Só vale no layout. Veja [i18n](./i18n.md).

### `set.Default(Página)`
Página da rota `/`. O argumento é o nome de um componente **importado** no mesmo arquivo; se não foi importado, o build dá erro. Só vale no layout.

### `set.Fallback(Página)`
Página usada como `404.html`. Mesmas regras de `set.Default`.

```pierrot
<script>
    import { Home } from "./pages/home/index.pierrot";
    import { Errors } from "./pages/errors/index.pierrot";
    set.Default(Home);
    set.Fallback(Errors);
</script>

<Page />
```

Uma chave `set.` que não existe (por exemplo `set.Foo`) dá erro de build.

---

## `get`: ler a URL, o status e variáveis de ambiente

### `get.Path(n)`
Devolve o segmento `n` da URL, contando a partir de **1**, já decodificado. Em `/post/42/editar`: `get.Path(1)` é `"post"`, `get.Path(2)` é `"42"`. Se o segmento não existe, devolve `""`.

Quebra se a página mudar de nível. Prefira `get.Param`.

### `get.Param(nome)`
Devolve o valor do parâmetro pelo **nome da pasta** `[nome]`. Em `pages/post/[id]/index.pierrot`, acessando `/post/42`:

```pierrot
<script>
    let id = get.Param("id");   // "42"
</script>

<h1>Post ${id}</h1>
```

Se o nome não existe na rota, devolve `""`. Funciona em qualquer hospedagem; veja [Rotas dinâmicas](../README.md#rotas-dinâmicas).

> O valor só existe no navegador. O HTML estático dessa página sai sem ele, então ele aparece depois que o JS roda.

### `get.Status()`
Devolve o status da página como **texto**: `"200"` nas páginas normais e `"404"` na página de `set.Fallback`. Quando o valor é conhecido no build, ele já vira literal no HTML e o `@if` some ou é resolvido na compilação.

```pierrot
@if status == 404
    <h1>Página não encontrada</h1>
@end
```

(com `let status = get.Status();` no script)

### `get.Dotenv("NOME")`
Troca a chamada pelo valor da variável `NOME` do arquivo `.env`, **na hora do build**. Exige `dev.dotenv` no `settings.json`:

```json
{ "dev": { "dotenv": "./.env" } }
```

```pierrot
<script>
    const api = get.Dotenv("API_URL");
</script>
```

Regras:
- O argumento tem que ser uma string literal com aspas duplas: `get.Dotenv("API_URL")`. Variável ou expressão dá erro.
- Se `NOME` não existe no `.env`, o build dá erro.
- **O valor fica escrito no JS/HTML publicado, visível para qualquer visitante.** Use só para dados públicos (URL de API, ID público). Nunca coloque senha, token ou chave secreta. Se o nome tiver `SECRET`, `TOKEN`, `PASSWORD`, `PRIVATE` ou `KEY`, o build avisa.
- **Só entra no build o que o código chama.** As outras variáveis do `.env` nunca são escritas na saída, e chamadas dentro de comentários são ignoradas.
- Arquivos `.env*` dentro de `src/assets/` nunca são copiados para o build (o build avisa).

Um método que não existe (`get.Foo`) dá erro de build: `get` só tem `Path`, `Param`, `Status` e `Dotenv`.

---

## `client`: navegação

### `client.Redirect(url)`
Navega para a `url` na mesma aba.

```pierrot
<script>
    function voltar() {
        client.Redirect("/");
    }
</script>
```

### `client.Redirect(url).newTab()`
Abre a `url` em outra aba (com `noopener,noreferrer`).

```pierrot
client.Redirect("https://exemplo.com").newTab();
```

Só aceita `http`, `https`, `mailto`, `tel` e caminhos relativos. Qualquer outro esquema (como `javascript:`) vira `#`.

---

## `time`: esperar

### `time.Sleep(n).unidade()`
Espera `n` unidades de tempo antes de continuar a função. Unidades: `msec`, `sec`, `min`, `hr`, `day`, `week`, `month`, `year`.

```pierrot
<script>
    let count = 30;

    function contagem() {
        while (count > 0) {
            time.Sleep(1).sec();
            count--;
        }
        client.Redirect("/");
    }

    contagem();
</script>

<p>Voltando em ${count}s</p>
```

Regras:
- Só pode ser usado **dentro de uma função** (`function nome() { ... }`); fora dela o build dá erro.
- O compilador transforma a função em assíncrona e espera a pausa; depois dela, a tela é atualizada sozinha.

---

## Template

O template é o HTML depois do `<script>`.

### Interpolação `${expressão}`
Mostra o valor de uma variável ou expressão. Sempre entra como **texto** (nunca como HTML), então não há injeção de HTML.

```pierrot
<p>Olá, ${nome}!</p>
<a href="/post/${id}">ver post</a>
<p class="card ${ativo ? 'on' : 'off'}">...</p>
```

Funciona dentro de texto e dentro de atributos entre aspas.

### Eventos `@evento={função}`
Liga uma função a um evento do navegador. O nome é o do evento sem o `on`: `@click`, `@input`, `@submit`, `@keydown`...

```pierrot
<button @click={salvar}>Salvar</button>
```

Também vale chamar a função com argumentos (roda só no evento) e escrever o nome no estilo `@onClick`:

```pierrot
<button @onClick={ir("/lambda")}>Lambda</button>
```

Num **componente**, o `@evento` é repassado ao(s) elemento(s) raiz dele: `<Card @click={ir("/lambda")} />`. Se o componente não tem elemento raiz, o build dá erro.

Atributos `onclick=` e semelhantes são **proibidos** (a CSP os bloqueia); o build dá erro e sugere o `@`.

### `@bind={variável}`
Liga um campo à variável nos dois sentidos. Só vale em `<input>`, `<textarea>` e `<select>`, e precisa ser o nome de uma variável.

```pierrot
<script>
    let nome = "";
</script>

<input @bind={nome}>
<p>Você digitou: ${nome}</p>
```

### `@if condição` / `@else` / `@end`
Mostra um bloco só se a condição for verdadeira. O fechamento é `@end` (ou `@endif`, que é o mesmo).

```pierrot
@if logado
    <p>Bem-vindo</p>
@else
    <p>Entre na sua conta</p>
@end
```

- `@if` sem condição, `@else` sem `@if` e `@if` sem `@end` dão erro.
- **Não existe `@else if`.** Escrever `@else if x == 2` dá erro de build. Para encadear, ponha outro `@if` dentro do `@else`.
- Se a condição já é conhecida no build (por exemplo `get.Status()`), o bloco vira HTML fixo ou some.

### `@for`
Repete um bloco. Há quatro formas:

```pierrot
@for item in itens
    <li>${item}</li>
@end

@for i in 0...10
    <button>${i}</button>
@end

@for 0...10
    <span>.</span>
@end

@for
    @break i >= 5
    <span>${i}</span>
@end
```

- `@for x in lista`: percorre uma lista.
- `@for i in a...b` / `@for a...b`: faixa **inclusiva** (`0...10` dá 11 itens). Os limites podem ser variáveis reativas (`@for n...10`). Faixa constante acima de 100000 itens é erro.
- `@for` sozinho: repete até o `@break`; `i` é o contador. Tem teto de 1000 voltas. Sem `@break` é erro de build (seria infinito).
- `@break condição` só vale como **primeira linha** direta de um `@for`, e só pode haver um.

---

## Componentes e props

Um componente é outro arquivo `.pierrot`. Importe e use como tag com letra maiúscula.

`src/components/card.pierrot`:
```pierrot
<script>
    let title: string;
    let cor: string;
</script>

<div class="card">${title}</div>
```

Em uma página:
```pierrot
<script>
    import { Card } from "../../components/card.pierrot";
    let nome = "João";
</script>

<Card title="Oi" cor="azul" />
<Card title={nome} cor="verde" />
```

- **Props** são as variáveis declaradas com `let nome: tipo;` (sem valor) no componente. Passar uma prop que o componente não declara dá erro.
- No template do componente, `{nome}` é atalho de `${nome}` para as props declaradas (`<p>{title}</p>`). Só vale para nomes declarados como prop: `{outra}` continua sendo texto, e `${x}` e `@click={f}` não mudam.
- **Props de referência** (`let valor: Ref<string>;`): em vez de um valor, a página passa o **nome de uma variável sua** (`valor={nome}`), e o componente a liga com `@bind`. É uma troca feita no build (`@bind={valor}` vira `@bind={nome}`), não um ponteiro em tempo de execução. Passar texto fixo ou uma expressão (`valor="abc"`, `valor={a + 1}`) ou esquecer a prop dá erro de build. Para guardar dois valores, declare duas props:

  ```pierrot
  <!-- form.pierrot -->
  <script>
      let nome: Ref<string>;
      let email: Ref<string>;
  </script>
  <input @bind={nome}>
  <input type="email" @bind={email}>

  <!-- página -->
  <Form nome={n} email={e} />
  ```
- Uma variável com valor (`let ativo: boolean = false;`) é estado do componente, não prop; use-a no template com `${ativo}`.
- Uma prop pode ser passada a um evento: `<button @click={copiar(cmd)}>` chama `copiar` com o valor da prop `cmd` da instância.
- `prop="texto"` passa um texto fixo; `prop={expressão}` passa o valor de uma expressão (função, número, variável).
- Componentes **não** aceitam `@evento` nem `@bind`. Para reagir a um evento, passe a função como prop.
- `<Page />` só pode ser usado no layout (`main.pierrot`); é onde a página da rota entra.
- Scripts da página e dos componentes dividem o mesmo escopo: declarar o mesmo nome duas vezes é erro de build.

---

## Imports

```pierrot
<script>
    import "./styles.css";                          // CSS da página (purgado e minificado no build)
    import "./util.ts";                             // script TS/JS local
    import { Card } from "./card.pierrot";          // componente
    import { Chart } from "chart.js";               // lib npm (precisa estar em settings.lib)
</script>
```

- CSS: classes sem uso na página são removidas do build.

### `<style>`

Além de importar um `.css`, dá para escrever o CSS no próprio arquivo, em um bloco `<style>` (sem atributos) no template de uma página, layout ou componente:

```pierrot
<input class="campo" placeholder="${placeholder}">

<style>
    .campo { background-color: black; }
</style>
```

- Vale como um `import "./arquivo.css"`: é global (não fica restrito ao componente), entra no mesmo bundle e passa pela mesma purga e minificação.
- Pode haver vários blocos `<style>` no mesmo arquivo.
- `@import "./outro.css";` (ou `@import url("./outro.css");`) dentro do `<style>` junta o arquivo ao bundle, como um `import "./outro.css"` no `<script>`. O caminho é relativo ao `.pierrot`; se o arquivo não existe, o build dá erro. `@import` de URL (`https://...`) continua virando um `<link>`. `@import` com condição (`@import "x.css" screen;`) não é resolvido.
- Dentro do `<style>` só vale CSS. `${}` e `@diretivas` não são interpretados ali.
- `<style media="print">` e outros atributos dão erro de build.
- Libs npm: instale com `pierrot get nome`. O projeto só pode importar o que está em `settings.lib`.

---

## Restrições de segurança

O build gera uma CSP (`Content-Security-Policy`) sob medida por página, começando em `default-src 'none'`. Por isso:

- `${}` é sempre texto; nunca vira HTML.
- Atributos `on*` (`onclick`...) e `srcdoc` dão erro.
- URLs em `href`, `src`, `action` etc. só aceitam `http`, `https`, `mailto`, `tel` e caminhos relativos.
- Sem `eval` e sem `innerHTML` gerados pelo framework.
- Estilo inline com `style="${x}"` é só escapado, não validado.

---

## `settings.json`

O pierrot também lê `settings.yaml`, `settings.yml` e `settings.xml` no lugar do `.json`, com os mesmos campos.

```json
{
  "dev": { "entry": "./src/main.pierrot", "port": "3000" },
  "prd": { "build": "./build", "minify": true },
  "lib": []
}
```

### `dev`
| Campo | O que faz |
|---|---|
| `entry` | Arquivo de layout (padrão `./src/main.pierrot`). |
| `host` | Endereço onde o servidor de desenvolvimento escuta. |
| `port` | Porta (padrão `3000`). Se estiver ocupada, tenta as próximas 20. |
| `strictPort` | Se `true`, falha em vez de procurar outra porta. |
| `open` | Se `true`, abre o navegador ao iniciar. |
| `dotenv` | Caminho do `.env` usado por [`get.Dotenv`](#getdotenvnome). |

### `prd`
| Campo | O que faz |
|---|---|
| `build` | Pasta de saída (padrão `./build`; precisa ficar dentro do projeto). |
| `minify` | Minifica HTML, CSS e JS. Liga também a remoção de tags opcionais e o renomeio de classes/ids. |
| `inlineLimit` | Tamanho em bytes até o qual CSS/JS vão inline na página (padrão 1024). Maiores viram arquivos em `_pierrot/`. |
| `compress` | Gera também `.gz` e `.br` (brotli 11) de cada arquivo de texto. |
| `selfHostFonts` | Baixa as fontes do Google no build e hospeda junto do site (padrão ligado). |
| `fontSubset` | `auto`, `text` ou `latin`: quais caracteres da fonte são incluídos. |
| `mangleNames` | Encurta nomes de classes e ids (padrão ligado, só com `minify`). Use `false` se testes ou scripts externos usam `.classe`/`#id`. |
| `csp` | `"meta"` (padrão, política dentro do HTML) ou `"headers"` (gera o arquivo `_headers`; só vale em hospedagem que o lê). |
| `domain` | URL do site, só o domínio (`"https://murkio.com"`). Liga a geração do `sitemap.xml` (na raiz do build; veja [`set.Sitemap`](#setsitemapcaminho)). |

### `lib`
Lista de libs npm instaladas, no formato `"nome@versão[hash]"`. Quem escreve nela é o `pierrot get`; não edite à mão.

---

## Comandos

| Comando | O que faz |
|---|---|
| `pierrot init <nome>` | Cria um projeto novo, com um `.gitignore` que já exclui `build/`, `.env` e chaves (`*.pem`, `*.key`). |
| `pierrot dev` | Servidor de desenvolvimento: recompila ao salvar, troca só o CSS quando só ele mudou e mostra erros de compilação na página. |
| `pierrot build` | Gera `./build`, só arquivos estáticos. |
| `pierrot dev <arquivo.pierrot>` / `pierrot build <arquivo.pierrot>` | Arquivo único: um `.pierrot` com qualquer nome vira o site inteiro (rota `/`), sem `main.pierrot`, pastas nem `settings.json`, como um HTML. O `build` grava em `build/` ao lado do arquivo. Imports relativos funcionam; `set.Title` e as outras `set.*` podem ficar no próprio arquivo. Sem rotas, `settings.json` e i18n. |
| `pierrot get <pacote[@versão]>` | Instala uma lib npm e anota em `settings.lib`. Sem argumentos, reinstala o que está em `settings.lib`. |
| `pierrot download` | Instala exatamente o que está em `settings.lib`, conferindo os hashes. |
| `pierrot test [caminho]` | Roda os `*_test.pierrot` num navegador sem janela. Veja [testes](./testes.md). |
| `pierrot tauri init \| dev \| build` | App desktop com Tauri: `init` cria o `src-tauri/`, `dev` abre a janela com hot reload, `build` gera o instalador. Veja [tauri](./tauri.md). |
| `pierrot check [caminho]` | Aponta erros de estrutura e de sintaxe do `<script>` (como um `;` que falta) com a linha e a coluna do arquivo, sem compilar o projeto. A extensão do VS Code usa esse comando para sublinhar os erros enquanto você digita (precisa de `pierrot` no PATH ou em `pierrot.path`). |
