# Running and developing Spec IDE

## From source

You need Go 1.27+, git, pnpm 10 and Node.js 22.22.2+, 24.15+ or 26+.

```sh
make run
```

This builds the frontend, embeds it into the binary and starts the server on http://127.0.0.1:8080. By default the remote is this repository itself.

There is no sign-up page. Create users with a command. It asks for the password twice without echo, or reads the first line of stdin, so the password does not end up in the shell history:

```sh
./bin/specide user add --login anna --name "Anna Petrova" --email anna@example.com --role editor
```

The name and email become the commit author. The committer is `Spec IDE`. Roles are `editor` and `viewer`.

For frontend work with hot reload, keep the server running on `:8080` and start Vite. It serves http://127.0.0.1:5173 and proxies `/api` to Go:

```sh
make dev-web
```

## Configuration

| Variable | Default | Purpose |
|---|---|---|
| `SPECIDE_REMOTE_URL` | required (`make run` uses this repository) | SSH or HTTPS address of the remote, or a local path |
| `SPECIDE_SSH_KEY_PATH` | the server user's keys | Private key for an SSH remote |
| `SPECIDE_DATA_DIR` | `data` | Mirror, `specide.db`, and editor clones in `users/` |
| `SPECIDE_LISTEN` | `127.0.0.1:8080` | HTTP server address |
| `SPECIDE_FETCH_INTERVAL` | `1m` | How often the mirror fetches from the remote |
| `SPECIDE_COOKIE_SECURE` | `false` | `Secure` flag of the session cookie; enable it behind HTTPS |

## Docker

CI publishes `ghcr.io/egor-bondarev/specide:main` for `linux/amd64`. `make image` builds `specide:dev` locally. The server runs as the user `specide` (UID 10001), keeps its data in the `/data` volume and listens on port 8080.

With an SSH remote:

```sh
docker run -d --name specide --platform linux/amd64 \
  -p 127.0.0.1:8080:8080 \
  -v specide-data:/data \
  -v ~/.ssh/specide_key:/home/specide/.ssh/id_ed25519:ro \
  -v ~/.ssh/known_hosts:/home/specide/.ssh/known_hosts:ro \
  -e SPECIDE_REMOTE_URL=git@git.example.com:team/specs.git \
  ghcr.io/egor-bondarev/specide:main
```

The key and `known_hosts` are mounted and never baked into the image. Without `known_hosts`, SSH refuses to connect, because git runs without prompts (`BatchMode=yes`). On a Linux host the mounted key must be readable by UID 10001. The key can also live elsewhere: set its path in `SPECIDE_SSH_KEY_PATH`.

## API

The contract is [api/openapi.yaml](../api/openapi.yaml). The server code, the Go test client and the TypeScript types are generated from it:

```sh
make generate
```

Without a session, every request except login gets 401. Requests that change data must have `Content-Type: application/json`:

```sh
curl -s -c jar -H 'Content-Type: application/json' -d '{"login":"anna","password":"..."}' localhost:8080/api/login
curl -s -b jar localhost:8080/api/branches
curl -s -b jar 'localhost:8080/api/file?branch=main&path=README.md'
curl -s -b jar localhost:8080/api/status
```

### Bruno collection

Open [api/bruno](../api/bruno) in the Bruno app, or run it against a running server. It signs in as `dev` (set in `environments/local.bru`) and reads the password from the environment:

```sh
./bin/specide user add --login dev --name Dev --email dev@example.com --role editor
SPECIDE_PASSWORD=... make bruno
```

The collection leaves the clone and the remote clean:

- `editing` changes `filePath` in the clone, checks the status, rejected commits and a pull refused because of uncommitted changes, then restores the file. It makes no real commit, since that would reach the remote with the next push.
- `branches` checks rejected names, an unknown branch and a switch to the branch that is already open. It creates nothing.
- `remote` runs fetch and push. Push is skipped if `dev` has unpushed commits.

## Tests

```sh
make test              # Go tests with the race detector, frontend type check and tests
make fuzz              # fuzzing of path validation, 30 seconds
make test-integration  # push and pull against Gitea in a container, needs Docker
make e2e               # Playwright against the built binary
make e2e-image         # Playwright against a container from specide:dev, needs Docker
```

Go tests do not use the network: the remote is a temporary bare repository, see [internal/testutil](../internal/testutil). The end-to-end stand in [web/e2e](../web/e2e) is created for each run and removed afterwards: a temporary remote, an editor and a viewer with a random password, and a server on a free port.

To run `make e2e-image` with podman, set `E2E_RUNTIME=podman` and build the image with `podman build`.

## Editor comparison

This measures how TipTap, Milkdown and MDXEditor preserve markdown when a file is opened and saved without edits, with and without the source-preserving layer:

```sh
make spike
SPIKE_CORPUS=/path/to/specs make spike   # add your own specs
```

The report goes to [web/spike/report.md](../web/spike/report.md), serialized files to `web/spike/out/`.

## Repository layout

| Path | Contents |
|---|---|
| `cmd/specide` | Entry point: `specide serve`, `specide user add` |
| `internal/config` | Configuration from the environment |
| `internal/httpapi` | Generated routing, handlers, session and role checks |
| `internal/auth` | Password hashes (argon2id) and session tokens |
| `internal/store` | SQLite: users, sessions, migrations |
| `internal/apiclient` | Generated client for tests |
| `internal/gitservice` | Git CLI calls: mirror, editor clones, commits, branches, fetch, push and pull |
| `internal/pathguard` | Validation of paths from requests |
| `internal/testutil` | Test helpers |
| `internal/webui` | Embeds and serves the built frontend |
| `api` | OpenAPI, generator configs, Bruno collection |
| `web` | React and Vite; `web/src/markdown` holds frontmatter, links and the source-preserving layer; `web/spike` holds the editor comparison |
