# Pierrot
```txt
                                              ======                     
                                            ==========                   
                    -------     =======     ============      --------    
                  ---------   ===========  =============+     ----------  
                  ------     ====================    ==++         ------  
                ------     ====== ==============     +=-:         -----  
                ------    ++++    ==============      :::         -----  
                ------   ::--     ===============                 -----  
                ------    ::::     ===============                  ------
            ---------            ================                  ---------
            ---------            ======+++========                 ---------
                ------           ======+*+*+==++===                 ------
                ------          ++*+++*=:-++++*+++                -----  
                ------         -+++=-:::::::-=+++=:               -----  
                ------        ::-=-::-=-:-=-::-==-::              -----  
                ------        ::=*+-:=+=:-++-:-++-::              -----  
                  ------       ::::::::::::::::::::::             ------  
                  ---------                                   --------- ⠀
```

Pierrot is a web framework and CLI for building static websites from `.pierrot` files. Each file holds a script, the HTML template and the styles of one component or page, and `pierrot build` turns the project into plain HTML, CSS and only the JavaScript the page needs.

Modern frameworks usually ship a runtime to every visitor, need a server or a separate pre-rendering step for SEO, and leave security headers, fonts, translations and testing to other tools. Pierrot handles those in the build instead:

- **Less JavaScript:** pages that do not need reactivity ship no runtime, and the rest is bundled with only the functions they use.
- **SEO out of the box:** titles, descriptions, icons, `robots.txt`, `llms.txt`, and a sitemap with one entry per page and language.
- **Security by default:** a Content-Security-Policy is generated for each page, and inline event handlers such as `onclick="..."` are rejected at compile time.
- **Built-in translations:** a folder of JSON files becomes one static page per language, with checked keys.
- **Privacy-friendly fonts:** Google Fonts are downloaded at build time and served from your own site, subset to the characters the site uses.
- **Tests in the browser:** `pierrot test` runs `*_test.pierrot` files in headless Chromium, with page assertions and screenshot comparisons.
- **Pinned npm libraries:** `settings.lib` records exact versions and SHA-512 hashes, so a clone builds the same files on any machine.

The result is a folder of static files that any host can serve, with a dev server that reloads as you edit.

## Quick Start

### Download
Curl (``linux``/``mac``):
```bash
curl -fsSL [https://raw.githubusercontent.com/AbsintheLab/pierrot/main/install.sh](https://raw.githubusercontent.com/AbsintheLab/pierrot/main/install.sh) | sh
```

Powershell:
```bash
irm [https://raw.githubusercontent.com/AbsintheLab/pierrot/main/install.ps1](https://raw.githubusercontent.com/AbsintheLab/pierrot/main/install.ps1) | iex
```

Brew:
```bash
brew install AbsintheLab/tap/pierrot
```

Make:
```bash
git clone http://github.com/AbsintheLab/pierrot
cd pierrot
make install-bin
make install-extension #optional
```

Scoop Bucket:
```bash
scoop bucket add absinthelab [https://github.com/AbsintheLab/scoop-bucket](https://github.com/AbsintheLab/scoop-bucket)
scoop install pierrot
```

Nix:
```bash
nix profile install github:AbsintheLab/pierrot
```

Go:
```bash
go install [github.com/AbsintheLab/pierrot@latest](https://github.com/AbsintheLab/pierrot@latest)
```

## Commands

Running `pierrot` with no command prints the version, whether a newer one exists, where Pierrot keeps its files, and the list of commands.

```bash
pierrot --version
```

### `pierrot init <name>`

Creates the folder `<name>` with a minimal project: `settings.json`, `.gitignore`, `src/main.pierrot` (the layout), the home and 404 pages, and `src/assets/robots.txt`. It never overwrites: if any of those files already exists, it stops without writing anything.

```bash
pierrot init my-site
pierrot init .      # uses the current folder, and its name as the title
```

### `pierrot dev [file.pierrot]`

Starts the development server. Without arguments it serves the whole project; with a `.pierrot` file, it serves only that file.

| Flag | Effect |
| --- | --- |
| `--no-open` | Do not open the browser (overrides `dev.open`). |
| `--strict-port` | Fail if the port is in use, instead of trying the next ones. |

```bash
pierrot dev
pierrot dev --no-open --strict-port
pierrot dev src/pages/login/index.pierrot
```

Host, port, proxy and the other `dev` options are read from `settings.json`.

### `pierrot build [file.pierrot]`

Compiles the project into static files in `prd.build` (default `./build`). With a `.pierrot` file, compiles only that file.

```bash
pierrot build
pierrot build src/pages/home/index.pierrot
```

Output options such as `minify`, `inlineLimit`, `csp` and `domain` are read from the `prd` block of `settings.json`.

### `pierrot test [path...]`

Runs the tests in `<name>_test.pierrot` files, in a headless Chromium browser. Each test file checks the file with the same name next to it (`index_test.pierrot` checks `index.pierrot`).

```bash
pierrot test                                       # every test in the project
pierrot test src/pages/login                       # the tests in a folder
pierrot test src/pages/login/index_test.pierrot    # a single file
```

| Flag | Default | Effect |
| --- | --- | --- |
| `--wait <ms>` | `5000` | Time that actions and `expect` wait for an element or state. |
| `--timeout <ms>` | `60000` | Maximum time per test. |
| `--browser <path>` | | Chromium to use (also `PIERROT_BROWSER`). |
| `--headed` | off | Show the browser window. |
| `-t, --filter <regex>` | | Run only the tests whose name matches. |
| `-u, --update-snapshots` | off | Rewrite the `toMatchScreenshot` baselines. |
| `--keep-screenshots` | off | Keep captures and diffs of failed screenshot checks in `~/pierrot/cache`. |
| `--seed <n>` | random | Seed for the values generated by `Gen()`. |

### `pierrot download [link...]`

Manages the npm libraries listed in `settings.lib`.

```bash
pierrot download                          # install exactly what settings.lib lists
pierrot download chart.js                 # add a library and its dependencies
pierrot download chart.js@4
```

Run the argument-less form after cloning a project or moving to another machine. Libraries already in the cache do not touch the network.

### `pierrot cache clean`

Deletes what Pierrot can rebuild on its own in `~/pierrot/cache`: downloaded fonts, failed screenshot captures and folders left over from older versions. Screenshot baselines and installed libraries are kept.

```bash
pierrot cache clean
```

### Environment variables

| Variable | Default | Effect |
| --- | --- | --- |
| `PIERROT_HOME` | `~/pierrot` | Folder for installed libraries (`pkg/mod`) and the cache. |
| `PIERROT_BROWSER` | | Chromium used by `pierrot test`. |

### Stopping a command

The first `Ctrl+C` asks the running command to shut down cleanly. A second `Ctrl+C` stops it immediately. If it is still running three seconds after the first, it exits with code 130.

## Documentation

The website in [`www/`](www/) presents Pierrot and shows these guides. It is built with Pierrot itself: `make site-dev` serves it, `make site` builds it into `www/build`.

- [Introduction](docs/introduction.md): what Pierrot is and what a build produces.
- [Getting started](docs/getting-started.md): install, create a project, develop and build.
- [Example](docs/example.md): a complete small site, step by step.
- [Methods](docs/metods.md): every Pierrot-specific API (`set.*`, `get.*`, `client.*`, `time.*`, `i18n.*`) and the test API.
- [Translations and llms.txt](docs/i18n.md): how multi-language pages are generated and how to use `llms.txt`.
- [Settings](docs/settings.md): `settings.json` (and YAML/XML), every option and its default.
- [Command line](docs/cli.md): every command, flag and environment variable.
- [Deploying](docs/deploy.md): dynamic routes, security headers, compression and sitemap.
- [Developer guide](docs/dev.md): setting up the toolchain, the Make targets, the project layout and the code conventions.

## Contributing

Contributions are welcome. Read [CONTRIBUTING.md](CONTRIBUTING.md) for the workflow and the code conventions before you open a pull request.

## Security

Please report vulnerabilities privately, not in public issues. See [SECURITY.md](SECURITY.md) for how to report and which versions are supported.

## License

Pierrot is released under the [MIT License](LICENSE).