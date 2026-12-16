# Spec IDE

[![Release](https://github.com/egor-bondarev/specide/actions/workflows/release.yml/badge.svg?branch=main)](https://github.com/egor-bondarev/specide/actions/workflows/release.yml)

**English** | [Русский](README.ru.md)

A self-hosted web editor for specifications stored as plain `.md` files in git. Analysts write in a WYSIWYG editor, the repository receives clean markdown, and branches, selective commits, push and pull are available in the browser.

![A specification open in the visual editor](docs/images/visual.png)

The interface is in Russian. Design documents are in Russian too.

## Features

- **Two editing modes.** Visual (Milkdown) and raw Markdown, with a frontmatter card and working links between specs.
- **Small diffs.** A visual edit changes only the blocks you touched. The rest of the file keeps its original text.
- **Git in the browser.** Diff against the last commit, commit of selected files, file restore, branch creation and switching, push and pull with rebase.
- **A private workspace for each editor.** Uncommitted work is never visible to colleagues. Commits carry the editor's name.
- **Safe conflicts.** If a pull or a branch switch conflicts, it is cancelled, the clone stays as it was, and the editor sees the list of files.
- **Two roles.** Viewers read what has been pushed. Editors can change it.
- **Simple to deploy.** One Go binary with the frontend embedded, SQLite, and the git CLI.

![One changed paragraph in the diff view, ready to commit](docs/images/diff.png)

## Quick start

This runs the published image against this public repository, so no SSH key is needed. You can edit and commit locally; push needs a [remote you can write to](docs/development.md#docker).

```sh
docker run -d --name specide --platform linux/amd64 \
  -p 127.0.0.1:8080:8080 -v specide-data:/data \
  -e SPECIDE_REMOTE_URL=https://github.com/egor-bondarev/specide.git \
  ghcr.io/egor-bondarev/specide:main
```

Create a user (the command asks for a password), then open http://127.0.0.1:8080:

```sh
docker exec -it specide specide user add --login anna --name "Anna Petrova" --email anna@example.com --role editor
```

To build from source, see [docs/development.md](docs/development.md).

## Architecture

```mermaid
flowchart LR
    browser["Browser<br/>React SPA"] -- "REST, session cookie" --> server["specide<br/>single Go binary"]
    server --> db[("SQLite<br/>users, sessions")]
    server -- "viewer reads" --> mirror[("Bare mirror")]
    server -- "editor works in" --> clones[("Clone per editor")]
    remote[("Git remote")] -- fetch --> mirror
    mirror -- "clone, fetch" --> clones
    clones -- push --> remote
```

Decisions that shaped the project:

- **A real clone for each editor.** With a shared working copy, one person's drafts would show up in another's status and could end up in their commit. Worktrees cannot hold the same branch twice. Separate clones keep standard git behaviour.
- **A layer that preserves the source.** WYSIWYG editors rewrite the whole file in their own style. Spec IDE compares syntax trees and keeps the original text of every top-level block whose meaning did not change. In a [comparison of three editors](web/spike/report.md), this raised the number of files Milkdown saved unchanged from 5 to 18 out of 20. The corpus is mostly synthetic, so the result is preliminary.
- **The contract comes first.** The Go server, the Go test client and the TypeScript types are all generated from [openapi.yaml](api/openapi.yaml).
- **Security basics.** Passwords are hashed with argon2id, the database stores only hashes of session tokens, file access cannot leave the clone even through a symlink, and git runs without a shell.

The full reasoning, including rejected options, is in [ADR 0005](docs/decisions/0005-go-backend.md) (in Russian).

## Testing

| Level | What it checks |
|---|---|
| Go tests with the race detector | Git operations on real temporary repositories, the HTTP API through the generated client, storage, configuration |
| Authorization matrix | Every API operation for an anonymous user, a viewer and an editor |
| Contract | Every operation in `openapi.yaml` has a Bruno request, and no request calls an unknown operation |
| Fuzzing | Validation of file paths from requests |
| Integration | Two people on one branch, against a real Gitea over SSH (testcontainers) |
| Frontend | Components and markdown logic (Vitest, Testing Library) |
| End to end | Edit, commit, push and read in a browser (Playwright), against the binary or the container image |

Two of these guard against forgotten tests: adding an API operation without a row in the authorization matrix or without a Bruno request fails the build.

On every push to `main`, CI runs the Go and frontend tests, smoke-tests the image and publishes it. Integration and end-to-end tests currently run locally.

## Status

Version 0.6. Planned next: commit history, stash, and a conflict resolution interface.

Known limitations:

- No limit on login attempts, so keep the server inside a trusted network.
- No password change or user removal yet. Users are created from the command line.
- Pull is refused while there are uncommitted changes.
- Pushing over HTTPS with a token is not supported. Use SSH.
- Desktop browsers only.

## How it was built

AI agents write most of the backend code. I define the requirements and architecture, own the API contract, and review the code. The test suite and the contract checks above are how I verify the result.

The first prototype used NestJS and Next.js. It is kept in the [`legacy-ts`](https://github.com/egor-bondarev/specide/tree/legacy-ts) branch, and [ADR 0005](docs/decisions/0005-go-backend.md) explains the move to Go.

## License

[MIT](LICENSE)
