# Pierrot-exclusive methods

This document explains every method and syntax that exists **only** in Pierrot, that is, anything that is neither standard JavaScript nor a browser API. It is split into two parts:

1. **Site code**: `set.*`, `get.*`, `client.*`, `time.*`, `i18n.*`, and the template syntax (`@click`, `@bind`, `@if`, `@for`, component props).
2. **Tests** (`*_test.pierrot`): `expect`, `click`, `writte`, `press`, `hover`, `target`, `time.Sleep`, and `var x: regex`.

For an example that puts all of this together, see [example.md](example.md).

---

## Part 1: site code

### `set.*`: page metadata and configuration

The `set.*` calls go in the `<script>` of the **layout** (`src/main.pierrot`). Each call takes **a single argument**, and the key must be one of the known keys. An unknown key is an error (`UnknownSet`).

There are two kinds of value:

- **Quoted text**: `Title`, `Description`, `Charset`, `Icon`, `Robots`, `Llms`, `I18N`, `Sitemap`. Without quotes, the compiler complains (`SetNeedsString`).
- **Imported component, no quotes**: `Default` and `Fallback`. There must be an `import` with that name (`SetNotImported`).

#### `set.Title("text")`

Sets the page's `<title>`. `set.*` values are read per file (`code.Meta`), so the page's title and the layout's title are evaluated separately. Check the build output before relying on one overriding the other.

```html
set.Title("Home");
```

#### `set.Description("text")`

Fills `<meta name="description">`, used by search engines and link previews.

```html
set.Description("Handmade ceramic mugs");
```

#### `set.Charset("UTF-8")`

Sets the document encoding (`<meta charset>`). Use `"UTF-8"`, which is the project default.

```html
set.Charset("UTF-8");
```

#### `set.Icon("./assets/favicon.png")`

Sets the favicon. The path is relative to the file where `set.Icon` is written. If the file does not exist, the compiler warns (`IconMissing`) and the page goes out without an icon.

```html
set.Icon("./assets/favicon.png");
```

#### `set.Robots("./assets/robots.txt")`

Copies the given file to the site root as `robots.txt`, which search engines use to know what to index.

```html
set.Robots("./assets/robots.txt");
```

#### `set.Llms("./assets/llms.txt")`

Copies the given file to the site root as `llms.txt`, which describes the site for language models.

```html
set.Llms("./assets/llms.txt");
```

#### `set.Sitemap("./assets/sitemap.xml")`

Uses a hand-written sitemap instead of the generated one. The path cannot end with `/` or contain `..`. The sitemap's domain comes from the project settings (`sitemapDomain`), not from this method.

```html
set.Sitemap("./seo/map.xml");
```

#### `set.I18N("./i18n")`

Points to the translations folder. Each `.json` named after a language (`en.json`, `pt-br.json`) becomes a language. Each route is generated once per language. See `i18n.*` below.

```html
set.I18N("./i18n");
```

#### `set.Default(Component)`

Sets the page for the `/` route. The value is the name of an imported component.

```html
import { Home } from "./pages/home/index.pierrot";
set.Default(Home);
```

Without `set.Default`, the build fails (`NoDefaultPage`).

#### `set.Fallback(Component)`

Sets the 404 page. It is generated as the `404` route, and the server uses it when nothing matches.

```html
import { Errors } from "./pages/errors/index.pierrot";
set.Fallback(Errors);
```

---

### `get.*`: request and environment data

All `get.*` calls are read **at build time or when the page loads**. They are not reactive.

#### `get.Path(n)`

Returns the `n`th segment of the URL, counting from 1. For `/blog/hello/`, `get.Path(1)` returns `"blog"` and `get.Path(2)` returns `"hello"`. If the segment does not exist, it returns `""`.

```html
<script>
    let section = get.Path(1);
</script>
```

#### `get.Param("name")`

Reads a parameter from a **dynamic route**. The name must appear in brackets in the folder name: `src/pages/post/[id]/index.pierrot` accepts `get.Param("id")`. If the route has no such parameter, it returns `""`.

```html
<script>
    let id = get.Param("id");
</script>
<p>Post ${id}</p>
```

#### `get.Status()`

Returns the page's status code. The 404 page uses it to decide what to show. At build time, `get.Status()` calls are replaced with the page's fixed status, so the condition is resolved at compile time.

```html
@if get.Status() == 404
    <h1>Not found</h1>
@end
```

#### `get.Dotenv("NAME")`

Reads a variable from the `.env` file **at build time**, and replaces the call with a string literal in the final JavaScript.

Rules:

- The argument must be a **string literal** in double quotes. `get.Dotenv(name)` is an error (`dynamic Dotenv`).
- Only the variables the code reads go into the build. The rest of `.env` does not go into the published JavaScript.
- Calls inside comments are ignored.
- If the variable is missing from `.env`, the compiler warns.
- Names that look like secrets (`SECRET`, `TOKEN`, `PASSWORD`, `PRIVATE`, `KEY`) trigger a warning, because the value ends up in public JavaScript.

```html
<script>
    const apiUrl = get.Dotenv("API_URL");
</script>
```

> `get.Dotenv` is for **public** values. Do not use it for secrets, because the value is visible in the page's code.

#### `get.Env("NAME")`

Exists **only in tests** (`*_test.pierrot`). It replaces the call with the value of the environment variable at test time. As with `get.Dotenv`, the name must be a string literal. If the value is an `http(s)` URL, the test can also send requests to that origin.

```html
// inside a _test.pierrot file
function testApi(target) {
    target.Goto("/");
    expect().toHaveText(get.Env("EXPECTED_TITLE"));
}
```

---

### `client.Redirect(url)`

Redirects the browser to a URL. If the value is a **safe literal string**, the compiler replaces it with `location.assign` at build time. No `await` is needed.

```html
<script>
    function logout(): void {
        client.Redirect("/login");
    }
</script>
<button @click={logout}>Log out</button>
```

#### `.newTab()`

Opens the URL in a new tab, with `noopener,noreferrer`.

```html
client.Redirect("https://github.com/AbsintheLab/pierrot").newTab();
```

Rules:

- URLs with `javascript:`, `data:`, and other schemes that are not `http`, `https`, `mailto`, or `tel` are replaced with `#`.
- On a site with `set.I18N`, a relative path (`/about`) automatically gets the current language prefix (`/en/about`).

---

### `time.Sleep(n).unit()`

Waits `n` units of time. Needs `await` when used inside an `async` function.

Available units: `msec`, `sec`, `min`, `hr`, `day`, `week`, `month`, `year`.

```html
<script>
    async function countdown(): Promise<void> {
        for (let i = 3; i > 0; i--) {
            await time.Sleep(1).sec();
        }
        client.Redirect("/");
    }
</script>
```

Write `async` and `await` explicitly. The compiler also rewrites `time.Sleep` with `await` when it finds the call (`injectAwait`), but the code is clearer when you write the `await` yourself.

---

### `i18n.key`: translated text

Requires `set.I18N("./folder")` in the layout. Each `${i18n.nested.key}` becomes the text of the current language, at build time.

```html
<h1>${i18n.home.title}</h1>
<a href="/about">${i18n.menu.about}</a>
```

Rules:

- A key that does not exist in the default language's JSON is an error (the compiler checks every language).
- Nested keys become dotted keys: `{"menu": {"about": "About"}}` becomes `i18n.menu.about`.
- Numbers and booleans in the JSON become text.
- The default language is the first one in alphabetical order.
- Internal links (`<a href="/...">`) get the language prefix automatically.

---

### Template syntax exclusive to Pierrot

These are not methods, but they are exclusive to Pierrot and are used in place of functions.

#### `${expression}`

Shows the value of an expression in text or inside quoted attributes. It cannot be empty (`${}` is an error).

```html
<p>Hello, ${name}</p>
<a class="item ${className}">x</a>
```

#### `attribute={expression}`

Passes an expression as a **prop** of a component. On ordinary HTML tags it is an error. Use `attribute="${expr}"` instead.

```html
<Card title={myTitle} />
<p title="${myTitle}">x</p>
```

#### `@click={function}`

Binds a click event (or another event, such as `@input`) to a function declared in the `<script>`. Always use braces. `onclick="..."` is blocked by the site's CSP.

```html
<script>
    let n = 0;
    function add(): void { n++; }
</script>
<button @click={add}>${n}</button>
```

#### `@bind={variable}`

Binds a form field to the variable in both directions. It only works on `<input>`, `<textarea>`, and `<select>`, and only with a variable name (not an expression).

```html
<script>
    let name = "";
</script>
<input @bind={name}>
<p>You typed: ${name}</p>
```

Inside a component, `@bind` also works when the prop is passed by reference, because the compiler sends the parent's variable name.

#### `@if`, `@else`, `@end`, `@endif`

Conditionals in the template. `@else` takes no condition (there is no `@else if`). For an "else if", use an `@if` inside the `@else`.

```html
@if n > 10
    <p>Many</p>
@else
    @if n > 5
        <p>Some</p>
    @end
@end
```

#### `@for`

Loops. Three forms:

```html
@for item in list
    <li>${item}</li>
@end

@for i in 0...9
    <span>${i}</span>
@end

@for
@break i >= 3
    <li>${i}</li>
@end
```

- `@for item in list`: iterates over a list.
- `@for i in 0...9`: a closed range, inclusive at both ends. Maximum of 100,000 items (`maxRangeLen`).
- `@for` without a list: only with `@break` as the **first line**, which is the exit condition. Without it, it is an error (`repeat forever`).

#### `@break condition`

Exits the `@for`. It only works **directly** inside a `@for`, and it must be the first line of it.

```html
@for item in list
    @break item.end
    <li>${item.name}</li>
@end
```

#### `//` and `<!-- -->`

A `//` at the start of a line becomes a comment and disappears from the build. `<!-- ... -->` also disappears. Both are exclusive to the Pierrot template (the `//` is read by the lexer, not by JavaScript).

#### `<Component />`

Uses an imported component. It must be **self-closing**. The props are the variables declared with `let name: type;` **without an initial value** in the component. A prop that is not passed becomes empty text.

```html
<script>
    import { Card } from "./components/card.pierrot";
</script>
<Card heading="Hello" body={text} />
```

Inside the component:

```html
<script>
    let heading: string;
    let body: string;
</script>
<h2>${heading}</h2>
```

Events placed on the component tag (`<Card @click={f} />`) are moved to the component's root elements, because the tag does not exist in the output.

#### `<Page />`

Only exists in the layout. It is replaced by the current page.

---

## Part 2: tests (`*_test.pierrot`)

A test is a top-level function in the `<script>` whose name **does not start with `_`**. Each test file has a target, which is a file with the same name minus the `_test.pierrot` suffix. For example, `home_test.pierrot` tests `home.pierrot` (or `.html`, `.css`, `.js`, and so on).

If the function takes a parameter, that parameter is the **target**, the page the test opens. If it takes none, no page is opened.

```html
<script>
    function opensHome(target) {
        target.Goto("/");
        expect().toBeVisible().OnTag("h1");
    }

    function _helper() {
        // not a test: the name starts with _
    }
</script>
```

### `target.Goto(path)`

Navigates to another route of the target, within the same test.

```html
target.Goto("/about");
```

### `target.Resize(width, height?)`

Changes the size of the test window. Width and height are integers from 1 to 10000. Use it to test responsiveness.

```html
target.Resize(375, 812);
```

### `writte(text)`

Types text into the chosen element. It needs a selector (see **Selectors** below).

```html
writte("ana@example.com").OnPlaceholder("Email");
```

The text must be a string or a number, otherwise it is an error.

### `click()`

Clicks the chosen element. By default it is a **DOM** click (fast). With `.Real()` it is a **real** browser click, following the same path as a user: it fails if another element is on top.

```html
click().OnText("Sign in");
click().OnId("submit").Real();
```

Key methods on the same `click()`:

- `.ClickEnter()`, `.ClickTab()`, `.ClickEsc()`, `.ClickSpace()`: named keys, sent to the element.
- `.ClickKey("a", 3)`: one key, `n` times.

### `press("key")` and `press("key", n)`

Presses a key on the focused element, like a real keyboard. Accepts modifiers joined with `+`: `Shift`, `Ctrl`, `Alt`, `Meta`. Key names: `Enter`, `Tab`, `Escape`, `Space`, arrows, and so on. `n` goes from 1 to 1000.

```html
press("Enter");
press("Ctrl+a");
press("ArrowDown", 3);
```

### `hover()` and `unhover()`

Moves the mouse over an element and moves it away. It uses the browser's real mouse, because the DOM cannot trigger `:hover`.

```html
hover().OnId("menu");
unhover();
```

### `focus()` and `unfocus()`

Gives and removes focus from an element.

```html
focus().OnName("search");
unfocus();
```

### Selectors

Every element action and check takes a chained selector. Without one, it is an error.

| Method | Matches |
| --- | --- |
| `.OnClass("a b")` | elements with these classes |
| `.OnId("x")` | the `id` |
| `.OnTag("h1")` | the tag |
| `.OnName("x")` | the `name` attribute |
| `.OnPlaceholder("x")` | the `placeholder` attribute |
| `.OnText("x")` | the visible text |
| `.OnSelector("css")` | any CSS selector |

### `expect()`: page checks

`expect()` **with no arguments** checks the page or an element. Each check waits until the condition is true, within a time limit, and fails with a message if it is not.

| Check | Use |
| --- | --- |
| `toBeVisible()` | the element exists and is visible |
| `toBeHidden()` | no visible element |
| `toExist()` | at least one exists |
| `toNotExist()` | none exists |
| `toHaveText(t)` | exact text, with whitespace normalized (accepts a regex) |
| `toContainText(t)` | the text contains `t` (accepts a regex) |
| `toHaveValue(v)` | the field's `value` |
| `toHaveAttribute(name, v?)` | the attribute exists, and has value `v` if given |
| `toHaveCSS(prop, v)` | the computed style |
| `toHaveCount(n)` | the selector matches exactly `n` elements |
| `toBeEnabled()` / `toBeDisabled()` | the field is enabled or not |
| `toBeFocused()` | the element has focus |
| `toBeOnUrl(url)` | the current URL matches (accepts a regex) |
| `toHaveTitle(t)` | the `<title>` |
| `toHaveNoBrokenAssets()` | no image, CSS, or font with an HTTP error |
| `toMatchScreenshot(name, options?)` | compares with a saved capture |

Example with a chained selector:

```html
expect().toHaveText("Welcome").OnTag("h1");
expect().toHaveCount(3).OnClass("item");
expect().toBeOnUrl("/dashboard");
expect().toHaveTitle("My site");
```

#### `toMatchScreenshot`

Compares the page (or an element) with a reference image. The first time, it creates the reference. Name: letters, digits, `.`, `-`, and `_`, up to 80 characters. `maxDiffRatio` goes from 0 to 1 and is the tolerated difference.

```html
expect().toMatchScreenshot("home", { maxDiffRatio: 0.01 });
```

### `expect(value)`: value comparisons

With an argument, `expect(value)` compares a JavaScript value. Use `.not` to invert.

| Matcher | Meaning |
| --- | --- |
| `toBe(v)` | equal (`Object.is`) |
| `toEqual(v)` | deeply equal (objects and lists) |
| `toBeTrue()`, `toBeFalse()` | exactly `true` / `false` |
| `toBeTruthy()`, `toBeFalsy()` | truthy / falsy in JavaScript |
| `toBeNull()`, `toBeUndefined()`, `toBeDefined()` | null, undefined, defined |
| `toBeGreaterThan(v)`, `toBeLessThan(v)` | numeric comparisons |
| `toBeGreaterThanOrEqual(v)`, `toBeLessThanOrEqual(v)` | same, inclusive |
| `toHaveLength(n)` | length of a string or list |
| `toContain(v)` | string contains, or list has the item |
| `toBeInstanceOf(C)` | `instanceof` |
| `toMatch(re)` | matches a regex or a `var x: regex` |
| `toThrow(msg?)` | the function throws (use with `expect(() => ...)`) |

```html
expect(total).toBeGreaterThan(0);
expect(list).not.toContain("x");
expect(() => parse("")).toThrow("empty");
```

### `time.Sleep(n).unit()` in tests

The same as on the site, but inside a test. Use it to wait for an animation or a fixed time, when there is no condition to check.

```html
time.Sleep(300).msec();
```

### `var x: regex = "pattern"`

Declares a text pattern that serves as both a **generated value** and a **validator**. You can use `/pattern/flags` or just the pattern.

- `x.Gen()`: generates a text that matches the pattern (useful for filling a field with valid data).
- `x.Validate(text)`: tells whether a text matches.

```html
var email: regex = "/^[a-z]+@[a-z]+\.com$/";

function signsUp(target) {
    target.Goto("/signup");
    writte(email.Gen()).OnName("email");
    expect().toHaveValue(email.Gen()).OnName("email");
}
```

Rules:

- Declaring the same name twice is an error.
- Patterns the generator cannot build (lookahead, back-references) still work for `Validate`, but `Gen()` is an error.
- The old `:index` type no longer exists.

---

## Quick reference

| I want to | Use |
| --- | --- |
| Title, description, favicon | `set.Title`, `set.Description`, `set.Icon` |
| Root page and 404 | `set.Default`, `set.Fallback` |
| Text in several languages | `set.I18N` + `${i18n.key}` |
| URL parameter | `get.Param("id")` in `[id]/index.pierrot` |
| URL segment | `get.Path(n)` |
| Public `.env` variable | `get.Dotenv("NAME")` |
| Redirect | `client.Redirect(url)` / `.newTab()` |
| Wait | `await time.Sleep(n).sec()` |
| Click, event, field | `@click={f}`, `@bind={v}` |
| Condition and loop in HTML | `@if` / `@else` / `@end`, `@for`, `@break` |
| Component prop | `let name: type;` + `<Comp name={x} />` |
| Test a text | `expect().toHaveText("...").OnTag("h1")` |
| Simulate a user | `writte`, `click`, `press`, `hover`, `focus` |
