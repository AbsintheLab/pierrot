# Security Policy

## Reporting a Vulnerability

To report a vulnerability in Pierrot, please email **joaovitor819oqueres@gmail.com** with the subject line `[SECURITY] Pierrot`.

Please include, when possible:

- A description of the vulnerability and its potential impact
- The affected version, commit, or component (for example `pkg/operator`, `pkg/bubbletea`, or `internal/tui`)
- Steps to reproduce, a proof of concept, or sample input
- Your operating system and Go version (see `.tool-versions`)

Please do not open a public GitHub issue for security reports, and do not disclose the vulnerability publicly until it has been fixed or we have agreed on a disclosure timeline.

You can expect an acknowledgement of your report within **7 days**. We will keep you informed of the progress toward a fix and will credit you in the release notes if you wish.

While the discovery of new vulnerabilities is rare, we recommend always using the latest version of Pierrot to ensure your installation remains as secure as possible.

## Supported Versions

Security fixes are provided only for the latest released version of Pierrot. Older versions are not supported; please upgrade before reporting an issue that may already be fixed.

| Version        | Supported |
| -------------- | --------- |
| Latest release | Yes       |
| Older versions | No        |

## Scope

In scope:

- The Pierrot CLI (`cmd/cli`) and its packages (`pkg/`, `internal/`)
- Installation artifacts distributed by this project (Make targets, Scoop, Brew, Nix, install scripts)

Out of scope:

- Vulnerabilities in third-party dependencies that are not exploitable through Pierrot (please report those upstream)
- Issues that require an attacker to already have local write access to the user's machine or to the Pierrot configuration
- Social engineering, denial-of-service via unrealistic resource usage, or findings from automated scanners without a demonstrated impact
- Untrusted input deliberately used as a template source for compilation (see the note below)

## Note on Templates

Pierrot's template engine compiles templates. Using untrusted content as template compilation source is not a supported use: it is equivalent to executing untrusted code. Reports that depend solely on this usage will not be treated as vulnerabilities, but the documentation warns against it.
