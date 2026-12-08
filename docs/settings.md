# Project configuration (settings)

This guide explains the Pierrot configuration file: where it lives, which formats it can be written in, what each field does, its default value, and which errors the compiler shows.

---

## 1. Where it lives and which format to use

The configuration file lives at the **project root** and can have one of these names:

| File | Format |
| --- | --- |
| `settings.json` | JSON |
| `settings.yaml` | YAML |
| `settings.yml` | YAML |
| `settings.xml` | XML |

If more than one exists, the lookup order is `settings.json`, `settings.yaml`, `settings.yml`, `settings.xml`. Use **only one**, to avoid confusion.

If the folder has none of these files, Pierrot reports that it is not a project and suggests `pierrot init`.

The project root is the folder where the file is. All relative paths in the file (`entry`, `build`, `dotenv`) are resolved from that folder, not from wherever you ran the command.

### 1.1. General structure

Every format represents the same three sections:

```txt
dev   -> development server and where the code starts
prd   -> how the production build is generated
lib   -> pinned npm libraries (a list)
```

All of them are optional. An empty JSON file (`{}`) is already valid and uses every default.

---

## 2. The four formats

### 2.1. JSON (`settings.json`)

This is the format of the template created by `pierrot init`:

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

- It must start with `{`. A file that starts with anything else fails with `the file is not a JSON object`.
- Use the key names in this guide (`entry`, `strictPort`, and so on). The reader is Go's `encoding/json`, which also accepts other capitalizations, but the documented form is this one.
- Comments are **not** allowed in JSON.
- When Pierrot writes the `lib` list, it keeps the original key order and re-indents the file with 4 spaces.

### 2.2. YAML (`settings.yaml` or `settings.yml`)

```yaml
dev:
  entry: ./src/main.pierrot
  port: "3000"
prd:
  build: ./build
  minify: true
lib:
  - chart.js@4.5.0[sha512-...]
  - "@kurkle/color@0.3.4[sha512-...] indirect"
```

- It must be a mapping at the top level (`key: value`). Otherwise: `the file is not a YAML mapping`.
- **Comments** (`# ...`) are preserved when Pierrot writes the `lib` list.
- Use quotes for values such as `"3000"` so they stay as text.

### 2.3. XML (`settings.xml`)

```xml
<settings>
    <dev>
        <entry>./src/main.pierrot</entry>
        <port>3000</port>
    </dev>
    <prd>
        <build>./build</build>
        <minify>true</minify>
    </prd>
    <lib>chart.js@4.5.0[sha512-...]</lib>
    <lib>@kurkle/color@0.3.4[sha512-...] indirect</lib>
</settings>
```

- The root element name is not checked: any name works. `<settings>` is only a convention.
- Each `lib` entry is a separate `<lib>` element.
- For the map and list fields other than `lib` (such as `proxy` and `connectSrc`), this guide does not describe an XML form. For new projects, prefer JSON.
- **Pierrot cannot write** the `lib` list in XML. The commands that change `lib` respond with `ErrSaveUnsupported`. If you use `pierrot download` with XML, edit the list by hand.

### 2.4. Accepted value types

| Type | How to write it | Example |
| --- | --- | --- |
| Text | in quotes | `"entry": "./src/main.pierrot"` |
| Number | without quotes | `"inlineLimit": 2048` |
| Boolean | `true` or `false` | `"minify": true` |
| List of texts | array | `"connectSrc": ["https://api.example.com"]` |
| Map of texts | object | `"proxy": {"/api": "http://localhost:8080"}` |

Watch out for two fields that are **text even though they look like numbers**:

- `dev.port` is text: use `"3000"`.
- `dev.host`, `prd.domain`, and the paths are text.

A wrong type (for example `"minify": "yes"`) makes reading fail with `could not parse the settings file`, which names the file's path. Values outside the expected range (such as `port`) are checked later, with the messages in section 8.

---

## 3. Full reference

### 3.1. `dev`: development server

| Field | Type | Default | What it does |
| --- | --- | --- | --- |
| `entry` | text | `./src/main.pierrot` | The layout file. Its folder is the code root: `pages/` and `assets/` are looked up there. |
| `open` | boolean | `false` | Opens the browser when the server starts. |
| `host` | text | `localhost` | Listening address. Empty also becomes `localhost`. |
| `port` | text | `"3000"` | Port, from `0` to `65535`. `0` lets the system pick a free port. Outside that range: `InvalidPort`. |
| `strictPort` | boolean | `false` | Without it, if the port is busy the server tries up to 20 following ports. With `true`, it stops at the first failure. |
| `dotenv` | text | empty (none) | Path to the `.env` file. Used by `get.Dotenv`. See section 4. |
| `proxy` | map | empty | Forwards a server prefix to another server. See section 5. |

Example:

```json
"dev": {
    "entry": "./src/main.pierrot",
    "open": true,
    "host": "0.0.0.0",
    "port": "4000",
    "strictPort": true,
    "dotenv": "./.env",
    "proxy": { "/api": "http://localhost:8080" }
}
```

### 3.2. `prd`: production build

| Field | Type | Default | What it does |
| --- | --- | --- | --- |
| `build` | text | `./build` | Output folder. **Must be inside the project** and cannot be the project root itself. Otherwise: `BuildDir`. |
| `minify` | boolean | `false` | Shrinks HTML, CSS, and JS. |
| `mangleNames` | boolean | `true` | With `minify`, renames classes and ids to short names. It only has an effect with `minify: true`. |
| `inlineLimit` | number | `0` | Size in bytes up to which CSS and JS go **inside** the HTML. `0` becomes `1024`. Negative turns it off. |
| `compress` | boolean | `false` | Generates `.gz` and `.br` copies of text files larger than 256 bytes, for hosts that serve precompressed files. |
| `selfHostFonts` | boolean | `true` | Downloads the Google fonts the CSS imports and serves them from the site itself. Use `false` to keep the request to Google. |
| `fontSubset` | text | `auto` | How much of each font to keep. See section 3.3. |
| `csp` | text | `meta` | Where the Content-Security-Policy goes. See section 3.4. |
| `connectSrc` | list | empty | Extra origins allowed for `fetch`, XHR, and SSE. |
| `domain` | text | empty | The site's public origin (`https://example.com`). Needed for the absolute URLs in the sitemap. |

Note that Go uses `false` when `minify` does not appear in the file. The `pierrot init` template sets `"minify": true` on purpose.

Example:

```json
"prd": {
    "build": "./build",
    "minify": true,
    "mangleNames": true,
    "inlineLimit": 2048,
    "compress": true,
    "selfHostFonts": true,
    "fontSubset": "auto",
    "csp": "meta",
    "connectSrc": ["https://api.example.com"],
    "domain": "https://example.com"
}
```

#### 3.2.1. `domain` and the sitemap

`domain` must be an origin **without a path**:

- Correct: `https://example.com`, `http://localhost:8080`
- Wrong: `https://example.com/shop` (`DomainWithPath`), `example.com` without a scheme (`DomainNotURL`), `?a=1` or `#top`

The sitemap uses this value to build its absolute URLs. Without `domain`, the sitemap code has no origin to build them from.

### 3.3. `fontSubset`

Controls how much of each font is kept when it is hosted on the site (`selfHostFonts` must be on):

| Value | Effect |
| --- | --- |
| `auto` (default) | Asks Google only for the characters the site uses, **when all of the text is known at build time**. If there is text generated at runtime, it uses the Latin subset. |
| `text` | Always asks only for the site's characters. |
| `latin` | Downloads Google's regular subsets that the text needs. |

Any other value produces a warning (`UnknownFontSubset`), and Pierrot uses `auto`.

### 3.4. `csp`

The Content-Security-Policy defines where the browser accepts scripts, styles, and connections. Pierrot generates it automatically.

| Value | Effect |
| --- | --- |
| `meta` (default) | The policy goes into a `<meta http-equiv>` inside each page. Works on any host. |
| `headers` | Writes a `_headers` file, read by Netlify and Cloudflare Pages. On other hosts, the pages have **no policy**, and Pierrot warns. |

Any other value produces a warning (`prd.csp ... does not exist`) and falls back to `meta`.

### 3.5. `connectSrc`

Adds origins to the `connect-src` directive. Use it when the site calls an API on another domain:

```json
"connectSrc": ["https://api.example.com", "wss://socket.example.com"]
```

- `'self'` is added automatically when the code makes requests.
- The origins are copied as they are, with no extra validation. Write the full form (`https://host`).
- In `pierrot dev`, `connectSrc` is **ignored**, because the API is reached through `proxy` on the same server.

### 3.6. `lib`: npm libraries

A list of npm packages pinned to an exact version, with their integrity hash:

```json
"lib": [
    "chart.js@4.5.0[sha512-...]",
    "@kurkle/color@0.3.4[sha512-...] indirect"
]
```

Format of each entry: `name@version[sha512-<base64>]`.

- The version must be exact (`1.2.3`), not a range. Error: `LibEntryVersion`.
- The `sha512-` hash is required. Without it, the entry is rejected (`LibEntry`).
- Scoped names work: `@kurkle/color@0.3.4[...]`.
- `indirect` at the end marks a package that is only there because of another one. Packages your code imports directly do not have `indirect`.
- Each package appears **only once** (`LibDuplicate`).

You normally do not write this list by hand: `pierrot download <package>` updates it, and `pierrot download` with no arguments installs exactly what is listed, on any machine.

---

## 4. Environment variables (`dotenv`)

To use `get.Dotenv("NAME")` in the code, point `dev.dotenv` at the `.env` file:

```json
"dev": { "dotenv": "./.env" }
```

Important rules:

- The value is **placed inside the published JavaScript**. It is not a protected secret. Use it only for public values, such as a public API URL.
- Only the variables the code reads go into the build. The rest of `.env` does not appear.
- If the name looks like a secret (contains `SECRET`, `TOKEN`, `PASSWORD`, `PRIVATE`, or `KEY`), Pierrot warns.
- The `.env` file is **never** copied into the build from `assets/`.
- If the variable does not exist, the build shows an error (`DotenvUndefined`).

---

## 5. Development proxy (`dev.proxy`)

Lets the front end call an API on the same origin as the development server, without CORS:

```json
"dev": {
    "proxy": { "/api": "http://localhost:8080" }
}
```

With this, `/api/v1/users` reaches `http://localhost:8080/v1/users`. The `/api` prefix is removed before forwarding.

Rules:

- The prefix must start with `/` and **must not** end with `/`. Otherwise, that entry is ignored with a warning.
- The target must be a URL with a scheme and host (`http://...`). Otherwise, it is ignored with a warning.
- The proxy only exists in `pierrot dev`. In a production build, the call has to go directly to the API, and that is where `connectSrc` comes in.

---

## 6. Single-file mode

When you run `pierrot dev page.pierrot` or `pierrot build page.pierrot`, Pierrot ignores `dev.entry` and treats that file as the whole site. This mode does not appear in the configuration file.

---

## 7. What changes in `pierrot dev`

The development server uses a copy of the settings with these adjustments, to keep the output readable and let CSS be swapped without reloading the page:

| Field | Value in dev |
| --- | --- |
| `minify` | off |
| `inlineLimit` | `-1` (nothing inline) |
| `compress` | off |
| `csp` | `meta` |
| `connectSrc` | ignored |

Your file is **not** changed.

---

## 8. Common errors and warnings

| Message (summary) | Cause | How to fix it |
| --- | --- | --- |
| `could not find settings` / no file | Folder has no `settings.*` | Run the command from the root, or use `pierrot init` |
| `settings files ending in ".txt" are not supported` | Unsupported extension | Use `.json`, `.yaml`, `.yml`, or `.xml` |
| `could not parse the settings file` | Syntax or type error | Check commas (JSON), indentation (YAML), and quotes on `port` |
| `the file is not a JSON object` | JSON does not start with `{` | Wrap the content in braces |
| `"..." is not a valid port` | `port` outside 0–65535 | Use a number in that range |
| `prd.build points to ...` | `build` outside the project or equal to the root | Use a subfolder, such as `./build` |
| `prd.csp ... does not exist` | Invalid value | Use `meta` or `headers` |
| `prd.fontSubset ... does not exist` | Invalid value | Use `auto`, `text`, or `latin` |
| `... is not a valid target` (proxy) | Target without `http://` | Write the full URL |
| `... has to start with / and cannot end with /` (proxy) | Malformed prefix | Use `/api`, not `api/` |
| `domain ... is not a URL` / `... with a path` | Malformed `domain` | Use only the origin: `https://example.com` |
| `invalid lib entry` | Missing `sha512-` hash | Run `pierrot download` to rewrite it |
| `lib pins ... which is not an exact version` | Version with `^` or `~` | Use the exact version |
| `lib lists ... more than once` | Repeated package | Keep one entry per package |
| `could not save the lib list` / `ErrSaveUnsupported` | Attempt to write `lib` in XML | Edit the list by hand in the XML |

---

## 9. Full example

```json
{
    "dev": {
        "entry": "./src/main.pierrot",
        "open": true,
        "host": "localhost",
        "port": "3000",
        "strictPort": false,
        "dotenv": "./.env",
        "proxy": { "/api": "http://localhost:8080" }
    },
    "prd": {
        "build": "./build",
        "minify": true,
        "mangleNames": true,
        "inlineLimit": 1024,
        "compress": true,
        "selfHostFonts": true,
        "fontSubset": "auto",
        "csp": "meta",
        "connectSrc": ["https://api.example.com"],
        "domain": "https://example.com"
    },
    "lib": [
        "chart.js@4.5.0[sha512-XXXX]"
    ]
}
```

Replace `sha512-XXXX` with the real hash: let `pierrot download` generate it instead of writing it by hand.
