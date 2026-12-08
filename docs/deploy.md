# Deploying

A Pierrot site is a folder of static files. Build it and upload the folder.

```bash
pierrot build
```

## What is in the build folder

| Path | Content |
| --- | --- |
| `index.html`, `<route>/index.html` | One page per route. |
| `404.html` | The page set with `set.Fallback`. |
| `_pierrot/` | CSS and JavaScript too large to go inside the HTML. |
| `assets/` | A copy of `src/assets/`, plus the downloaded fonts. |
| `robots.txt`, `llms.txt` | When `set.Robots` and `set.Llms` are used. |
| `_redirects`, `nginx.conf` | Only for sites with dynamic routes. |
| `_headers` | Only with `prd.csp: "headers"`. |
| `.pierrot-manifest` | The list of generated files, so the next build can remove the ones that are gone. |

Pages point to their files with paths that start at the root (`/_pierrot/...`, `/assets/...`), so serve the site from the root of a domain or subdomain.

## Dynamic routes

A route such as `src/pages/post/[id]/index.pierrot` is built as `post/[id]/index.html`. The host has to answer `/post/42` with that file. The build covers the common cases:

- **Netlify and Cloudflare Pages** read the generated `_redirects` file.
- **nginx**: paste the blocks of the generated `nginx.conf` inside your `server { ... }` block. Files that really exist take precedence.
- **Hosts without rewrite rules**, such as GitHub Pages: a script at the top of `404.html` sends the visitor to the right page and restores the original address.

If `src/assets/` already has a file with one of those names, yours is kept and the generated one is skipped, with a warning.

## Content-Security-Policy

By default (`prd.csp: "meta"`) the policy is inside each page and works on any host. With `"headers"`, it is written to a `_headers` file, which Netlify and Cloudflare Pages read. On other hosts those pages have no policy.

When the site calls an API on another domain, list the origin in `prd.connectSrc`:

```json
"prd": { "connectSrc": ["https://api.example.com"] }
```

## Precompressed files

With `prd.compress: true`, the build adds `.gz` and `.br` copies of text files larger than 256 bytes, when the copy is smaller. On nginx, turn on `gzip_static` (and `brotli_static`, if the module is installed) to serve them.

## Sitemap

Set the public origin of the site and the build generates the sitemap:

```json
"prd": { "domain": "https://example.com" }
```

The value is an origin only, without a path. See [Settings](settings.md).
