# Getting started

## 1. Install the CLI

### From source

You need [Go](https://go.dev/dl/) `1.27.4` and Git.

```bash
git clone https://github.com/AbsintheLab/pierrot
cd pierrot
make install-bin
```

`make install-bin` installs into `/usr/local/bin` on Linux and macOS, and into `Program Files` on Windows, which needs an elevated terminal. To install somewhere else, pass `BINDIR`. Without Make, build the binary directly and put it in a folder on your `PATH`:

```bash
go build -o pierrot ./cmd/cli       # on Windows: -o pierrot.exe
```

### Install script and package managers

| System | Command |
| --- | --- |
| Linux and macOS | `curl -fsSL https://raw.githubusercontent.com/AbsintheLab/pierrot/main/install.sh \| sh` |
| Windows PowerShell | `irm https://raw.githubusercontent.com/AbsintheLab/pierrot/main/install.ps1 \| iex` |
| Homebrew | `brew install AbsintheLab/tap/pierrot` |
| Scoop | `scoop bucket add absinthelab https://github.com/AbsintheLab/scoop-bucket`, then `scoop install pierrot` |
| Nix | `nix profile install github:AbsintheLab/pierrot` |

Check the installation:

```bash
pierrot --version
```

## 2. Create a project

```bash
pierrot init my-site
cd my-site
```

`init` writes a small project and never overwrites an existing file:

```txt
my-site/
├── .gitignore
├── settings.json
└── src/
    ├── main.pierrot            # layout: shown on every page
    ├── styles.css
    ├── assets/
    │   └── robots.txt
    └── pages/
        ├── home/
        │   ├── index.pierrot   # route "/"
        │   └── styles.css
        └── errors/
            ├── index.pierrot   # the 404 page
            └── styles.css
```

## 3. Start the dev server

```bash
pierrot dev
```

Open `http://localhost:3000`. The server keeps the build in memory and reloads as you edit.

## 4. Make your first change

Replace `src/pages/home/index.pierrot` with this and save:

```pierrot
<script>
    import "./styles.css";

    let name = "";
</script>

<main>
    <h1>Welcome to Pierrot!</h1>
    <input @bind={name} placeholder="Your name">
    @if name != ""
        <p>Hello, ${name}</p>
    @end
</main>
```

`@bind` keeps `name` and the field in sync, and the `@if` block shows once the field has text.

## 5. Add a page

Every `src/pages/<path>/index.pierrot` becomes the route `/<path>`. Create `src/pages/about/index.pierrot`:

```pierrot
<script>
    set.Title("About");
</script>

<main>
    <h1>About</h1>
    <a href="/">Back home</a>
</main>
```

The page is now at `/about`.

## 6. Build for production

```bash
pierrot build
```

The files go to `prd.build`, `./build` by default, and the command lists each one with its raw and gzip size. Upload that folder to any static host.

## Next steps

- [Tutorial](example.md): layout, components, dynamic routes and translations.
- [API reference](metods.md): `set.*`, `get.*`, `client.*`, `time.*` and the template directives.
- [Settings](settings.md): every option of `settings.json`.
- [Deploying](deploy.md): what to configure on your host.
