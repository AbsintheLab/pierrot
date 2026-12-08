# Introduction

Pierrot is a web framework and CLI for building static websites from `.pierrot` files. Each file holds the script, the HTML template and the styles of one component or page, and `pierrot build` turns the project into plain HTML, CSS and only the JavaScript each page needs.

## What a `.pierrot` file looks like

```pierrot
<script>
    let bells: number = 0;

    function ring(): void {
        bells++;
    }
</script>

<p>${bells}</p>
<button @click={ring}>Ring the bell</button>

@if bells >= 5
    <p>That is a lot of bells.</p>
@end

<style>
    p { font-size: 2rem; }
</style>
```

- The `<script>` block is TypeScript. A top-level variable is the state of the page.
- The template is HTML with `${expression}` for values, `@click` and `@bind` for events, and `@if` and `@for` for blocks.
- A `<style>` block, or an imported `.css` file, styles the page.

## Why Pierrot

Modern frameworks usually ship a runtime to every visitor, need a server or a separate pre-rendering step for SEO, and leave security headers, fonts, translations and testing to other tools. Pierrot handles those in the build instead.

| You get | How |
| --- | --- |
| Less JavaScript | Pages without reactivity ship no runtime. The others are bundled with only the functions they use. |
| SEO out of the box | Titles, descriptions, icons, `robots.txt`, `llms.txt` and a sitemap with one entry per page and language. |
| Security by default | A Content-Security-Policy per page. Inline handlers such as `onclick="..."` are rejected at compile time. |
| Translations | A folder of JSON files becomes one static page per language, with checked keys. |
| Privacy-friendly fonts | Google Fonts are downloaded at build time and served from your own site. |
| Browser tests | `pierrot test` runs `*_test.pierrot` files in headless Chromium. |
| Reproducible libraries | `settings.lib` records exact npm versions and SHA-512 hashes. |

## What a build produces

The result of `pierrot build` is a folder of static files:

- one `index.html` per route, plus `404.html`;
- the CSS and JavaScript the pages share or need, in `_pierrot/` (small files go inside the HTML);
- everything in `src/assets/`, and the fonts the CSS imports;
- `robots.txt`, `llms.txt`, the sitemap and the rewrite rules, when the project asks for them.

Any host that serves files can serve it. See [Deploying](deploy.md).

## Where to go next

- [Getting started](getting-started.md): install the CLI and create a project.
- [Tutorial](example.md): build a small site with a layout, components, a dynamic route and two languages.
- [API reference](metods.md): every Pierrot-specific method and template directive.
