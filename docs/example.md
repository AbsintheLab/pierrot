# Pierrot usage example

This guide shows, step by step, how to build a site with Pierrot following the compiler's syntax. The example is a small site with a layout, a home page with a countdown, a reusable component, a dynamic route, and text in two languages.

## Project structure

```txt
my-site/
├── settings.json
├── src/
│   ├── main.pierrot          # layout: shown on every page
│   ├── styles.css
│   ├── components/
│   │   └── card.pierrot      # reusable component
│   ├── pages/
│   │   ├── home/
│   │   │   └── index.pierrot # route "/"
│   │   ├── errors/
│   │   │   └── index.pierrot # the 404 page
│   │   └── post/
│   │       └── [id]/
│   │           └── index.pierrot # route "/post/:id"
│   └── i18n/
│       ├── en.json
│       └── pt-br.json
```

Routing rules:

- `set.Default(...)` defines the page for the `/` route.
- `set.Fallback(...)` defines the 404 page.
- Each `src/pages/<path>/index.pierrot` becomes the route `/<path>`.
- Folders named `[name]` are dynamic routes (`[id]` becomes `/post/42`).

## settings.json

```json
{
    "dev": {
        "entry": "./src/main.pierrot",
        "port": "3000"
    },
    "prd": {
        "build": "./build",
        "minify": true
    }
}
```

## Layout: src/main.pierrot

The layout has one `<script>` block (at most one per file), the HTML template, and the `<Page />` tag, which is replaced by the current page.

```html
<script>
    import "./styles.css";
    import { Home } from "./pages/home/index.pierrot";
    import { Errors } from "./pages/errors/index.pierrot";

    set.Title("My site");
    set.Description("Pierrot usage example");
    set.Charset("UTF-8");
    set.Default(Home);
    set.Fallback(Errors);
    set.I18N("./i18n");
</script>

<header>
    <nav>
        <a href="/">${i18n.menu.home}</a>
    </nav>
</header>

<Page />
```

Key points:

- `import "./styles.css";` injects the CSS into the site.
- `set.Title`, `set.Description`, `set.Charset`, `set.Icon`, `set.Robots`, `set.Llms`, and `set.Sitemap` take a **quoted string**.
- `set.Default` and `set.Fallback` take **an imported component**, without quotes.
- `set.I18N("./i18n")` points to the translations folder (see the i18n section).

## 404 page: src/pages/errors/index.pierrot

The layout imports it and hands it to `set.Fallback`.

```html
<main>
    <h1>404</h1>
    <a href="/">Back home</a>
</main>
```

## Component with props: src/components/card.pierrot

A variable declared with `let` **without an initial value** becomes a prop. The code that uses the component must pass it.

```html
<script>
    let heading: string;
    let body: string;
</script>

<article class="card">
    <h2>${heading}</h2>
    <p>${body}</p>
</article>
```

Using it inside a page:

```html
<script>
    import { Card } from "../../components/card.pierrot";
</script>

<Card heading="Hello" body="First card" />
```

Rules for components:

- Import with `import { Name } from "./path/file.pierrot";`.
- Always self-close: `<Card ... />`.
- A fixed value goes in quotes: `heading="Hello"`.
- A value from a variable goes in braces: `heading={title}`.

## Page with state, events, and conditionals: src/pages/home/index.pierrot

```html
<script>
    import "../../styles.css";
    import { Card } from "../../components/card.pierrot";

    let count: number = 30;
    let name = "";
    let status = get.Status();

    function inc(): void {
        count++;
    }

    async function countdown(): Promise<void> {
        while (count > 0) {
            await time.Sleep(1).sec();
            count--;
        }
        client.Redirect("/");
    }

    set.Title("Home");
</script>

<main>
    <h1>${i18n.home.title}</h1>

    <p>${count}s left</p>
    <button @click={inc}>+1</button>
    <button @click={countdown}>Start countdown</button>

    <input @bind={name} placeholder="Your name">
    <p>Hello, ${name}</p>

    @if status == 404
        <p>Page not found</p>
    @else
        <Card heading="Welcome" body="Home page" />
    @end

    @for item in ["a", "b", "c"]
        <li>${item}</li>
    @end
</main>
```

Key points:

- `@click={fn}` calls a function declared in the `<script>`. Always use braces, and **never** `onclick="..."` (it is blocked).
- `@bind={var}` binds a form field to the variable. It only works on `input`, `textarea`, and `select`, and only with a variable name.
- `${expr}` shows a value in text. Inside attributes, use quotes: `class="item ${className}"`.
- An attribute with an expression (`title={x}`) is only allowed on components, not on HTML elements.
- `get.Status()` returns the route's status (useful for the 404 page).
- `time.Sleep(n).sec()` accepts `msec`, `sec`, `min`, `hr`, `day`, `week`, `month`, and `year`. Use it inside an `async` function with `await`.
- `client.Redirect("/path")` redirects. With a literal string, it also accepts `.newTab()`.

### Conditionals and loops

```html
@if total > 10
    <p>Many items</p>
@else
    <p>Few items</p>
@end

@for i in 0...4
    <span>${i}</span>
@end

@for item in list
    @break item.done
    <li>${item.name}</li>
@end
```

- `@if` closes with `@endif` or with `@end`. `@else` takes no condition: for an "else if", put an `@if` inside the `@else`.
- `@for x in list` iterates over a list. `@for i in 0...10` is a range (inclusive at both ends).
- `@for` without a list is only accepted with `@break condition` as the **first line** of the loop (otherwise it would repeat forever and is an error).
- Directives (`@if`, `@for`, `@else`, `@end`, `@break`) always start at the beginning of a line.

### Comments

```html
// whole-line comment (only at the start of a line)
<!-- HTML comment, removed from the build -->
```

## Dynamic route: src/pages/post/[id]/index.pierrot

```html
<script>
    let id = get.Param("id");
    let title = "Post " + id;
    set.Title("Post");
</script>

<h1>${title}</h1>
<p>You are viewing post number ${id}.</p>
```

`get.Param("id")` reads the `[id]` segment of the URL, with the parameter name in quotes.

## Styles

There are two ways, and both work:

```html
<script>
    import "./styles.css";
</script>
```

```html
<style>
    .card { border: 1px solid #ccc; padding: 1rem; }
</style>
```

- `<style>` only accepts the bare tag, with no attributes.
- Inside `<script>`, a CSS file is imported with `import "./file.css";`.

## Text in several languages (i18n)

The `src/i18n/` folder holds one JSON file per language, named after the language tag:

`src/i18n/pt-br.json`

```json
{
    "menu": { "home": "Início" },
    "home": { "title": "Bem-vindo" },
    "post": "Post"
}
```

`src/i18n/en.json`

```json
{
    "menu": { "home": "Home" },
    "home": { "title": "Welcome" },
    "post": "Post"
}
```

In the template, use `${i18n.nested.key}`:

```html
<h1>${i18n.home.title}</h1>
```

Nested keys become dotted keys (`menu.home`). The default language is the first one in alphabetical order, and each page is generated once per language.

## Tests

`<name>_test.pierrot` files contain only a `<script>`. Every top-level function whose name does not start with `_` is a test. The exact test syntax is covered in another guide, because it uses its own API (`var x: regex = "..."`).

## Common errors and how to fix them

| Error the compiler shows | How to fix it |
| --- | --- |
| `<script> is never closed with </script>` | Close the block with `</script>`. |
| `a file can only have one <script> block` | Merge everything into a single `<script>`. |
| `@else takes no condition` | Use an `@if` inside the `@else`. |
| `@for without a list would repeat forever` | Use `@for item in list`, `@for 0...10`, or `@break condition`. |
| `@bind only works on <input>, <textarea> and <select>` | Move the `@bind` to a form field. |
| `<Name> has to be self-closing` | Write `<Name />`. |
| `${} is empty` | Remove the empty `${}` or put an expression in it. |
| `@click takes braces, not quotes` | Write `@click={fn}`, not `@click="fn"`. |
| `title={...} only works on components; on HTML tags, use quotes with ${...}` | On HTML tags use `title="${value}"`; `={...}` is only for components. |
| `@bind needs a variable: @bind={name}` | Pass a variable name, not an expression. |
| `<style> with attributes is not allowed` | Use a plain `<style>`, or import the CSS in the `<script>`. |
| `<script> inside the template is not allowed` | Move the script into the file's `<script>`, with `import "./file"`. |
