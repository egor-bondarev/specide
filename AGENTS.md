# Spec IDE

Self-hosted web editor for specifications stored as `.md` files in git. Analysts edit in a WYSIWYG or Markdown mode and use branches, commits, push and pull from the browser. One Go binary serves the REST API and the embedded React frontend. Users and sessions live in SQLite; documents live only in git.

- Viewers read pushed state from a bare mirror of the remote.
- Each editor works in their own clone under `data/users/<id>/repo`.

## Run

Needs Go 1.27+, git, pnpm 10 and Node.js 22.22.2+, 24.15+ or 26+.

```sh
make build
printf '%s\n' "$PASSWORD" | ./bin/specide user add --login anna --name "Anna Petrova" --email anna@example.com --role editor
make run   # blocks; http://127.0.0.1:8080
```

There is no sign-up page, so create a user first. Roles: `editor`, `viewer`. The server is ready when `GET /api/me` answers 401.

`make run` uses this repository as the remote, so a push from the UI writes to its branches. To experiment, point `SPECIDE_REMOTE_URL` at a temporary bare repository and `SPECIDE_DATA_DIR` at a temporary directory, for both `user add` and `make run`.

Docker, all variables and the API: [docs/development.md](docs/development.md).

## Check changes

```sh
make test   # Go tests with -race, frontend type check and tests
make e2e    # Playwright on a temporary stand; run after UI or API changes
```

## Where things are

- `api/openapi.yaml`: the API contract. Change it first, then run `make generate`. Never edit `*.gen.go` or `*.gen.ts` by hand.
- `internal/httpapi`: handlers and role checks. `internal/gitservice`: all git calls.
- `web/src`: frontend. `web/src/markdown/preserve.ts` keeps the original text of unchanged blocks.
- `docs/decisions/0005-go-backend.md`: architecture and the reasons behind it (in Russian). ADRs 0001–0004 describe the retired TypeScript prototype.
- `DESIGN.md`: UI rules and tokens (in Russian). Read it before changing the interface.

## Rules

- A new API operation needs a row in the authorization matrix (`internal/httpapi/auth_test.go`) and a request in `api/bruno`. Tests fail without them.
- Paths from requests go through `internal/pathguard`. Git is called without a shell, with user values after `--` or `--end-of-options`.
- UI text is in Russian. Code, comments and commit messages are in English.
- Keep `README.md` and `README.ru.md` in sync.
