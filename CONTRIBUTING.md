# Contributing to Pierrot

Thanks for your interest in Pierrot. This document explains how to set up the project, what we expect from a change, and how to get it merged.

## Before you start

- Read the [Code of conduct](#code-of-conduct) section below.
- For security issues, **do not open a public issue**. Follow [SECURITY.md](SECURITY.md).
- For a bug or a feature idea, open an issue first so we can agree on the approach before you spend time on code. Small fixes (typos, broken links, obvious bugs) can go straight to a pull request.

## Setting up

The full developer guide is in [docs/dev.md](docs/dev.md). In short:

```bash
git clone https://github.com/AbsintheLab/pierrot
cd pierrot
make preflight apt=true     # or: make preflight asdf=true
make test
```

The Go version is pinned in `.tool-versions` and `go.mod`. Use that version.

## Making a change

1. Create a branch from the latest main branch. Use a short, descriptive name, such as `fix/strict-port-message` or `feat/llms-page-list`.
2. Make the smallest change that solves the problem. Unrelated cleanups belong in a separate pull request.
3. Add or update tests next to the code you changed.
4. Update the documentation when the behavior changes. The guides in `docs/` and the `README.md` describe what users see, so keep them in sync.
5. Run `make test` and check that everything passes.
6. Open a pull request. Describe what changed, why, and how you tested it. Link the issue it closes, if there is one.

## Code conventions

The conventions are listed in [docs/dev.md](docs/dev.md#7-code-conventions). The most important ones:

- Keep the cognitive complexity of each function at 15 or below.
- Repeated literals (three or more times) become constants.
- Do not ignore errors silently. If you ignore one on purpose, use `_ =` with a comment.
- Do not add files that only contain a package comment.
- `pkg/operator/facade.go` exposes only public entry points. Logic lives in the subpackages.
- Changes to the compiler must keep the output byte-for-byte identical, unless the output change is the goal of the pull request and is explained in it.

## Commit messages

Write the subject in the imperative mood and keep it under about 72 characters, for example `Report the port in use by the dev server`. Use the body to explain why the change is needed when that is not obvious from the diff.

## Review

A pull request needs at least one approving review before it is merged. Reviewers may ask for changes; please respond to each comment, even if the answer is "no, and here is why". If a pull request has been inactive for a long time, we may close it. You are welcome to reopen it later.

## Licensing of contributions

Pierrot is released under the [MIT License](LICENSE). By submitting a contribution, you agree that it is licensed under the same terms.

## Code of conduct

Be respectful and constructive. Assume good intent, keep discussions focused on the code and the problem, and do not harass anyone. Maintainers may remove comments or contributors who repeatedly violate this.

## Questions

If you are not sure whether something fits the project, open an issue and ask.
