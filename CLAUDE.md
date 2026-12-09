# hako

A home media server that runs as a Windows service on one always-on PC: an anime library for friends to watch, and a resource area for downloads, uploads (with admin approval) and share links. The design document and UI sketches live outside the repo; this file holds the rules for the code.

## Layout

- `cmd/hako`: the single binary (`run`, `service install|uninstall|start|stop`, `tray`, `openapi`, `version`).
- `internal/`: one package per concern (`auth`, `api`, `app`, `db`, `library`, `netpolicy`, `winsvc`, `tray`, …). `api` is the only package that knows about HTTP shapes.
- `internal/db/migrations`: numbered SQL files, applied in order and never edited after they ship. A change is a new file.
- `web/`: React front end, embedded into the binary from `web/dist`.
  - `src/routes`: TanStack Router file routes. Thin: load data, check access, render a feature page.
  - `src/features/<feature>`: pages and components for one feature.
  - `src/components/ui`: shared primitives only.
  - `src/api/schema.gen.ts`: generated from the Go server by `pnpm run gen:api`. Never edit by hand.

## Commands

Backend, from the repo root:

```
go vet ./... && GOOS=windows go vet ./...
go test ./...
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -o hako.exe ./cmd/hako
```

Front end, from `web/`:

```
pnpm install
pnpm run gen:api        # after changing any API type or route
pnpm exec vp dev        # proxies /api to a running `go run ./cmd/hako run`
pnpm exec vp check      # format, lint, type check
pnpm exec vp test
pnpm exec vp build
pnpm exec knip
```

CI runs all of these, plus `staticcheck` and `deadcode` for both GOOS values. A change is done when CI would pass.

## Rules

- **A revision replaces; it does not add.** When behaviour changes, change or delete the old code. No `FooV2`, no `legacy/`, no flag that keeps the old path alive, no commented-out code. Git has the history.
- Delete what becomes unused in the same change. `deadcode` and `knip` fail CI on leftovers.
- A pull request lists every file it deletes, so the deletion is reviewed on purpose.
- Front-end code is grouped by feature, not by kind. A component used by one feature lives in that feature's folder.
- Styles use the design tokens in `web/src/styles.css` (`bg`, `surface`, `fg`, `fg-muted`, `line`, `primary`, `accent`, …). No raw colours in components.
- User-facing text is Traditional Chinese. Code, comments, identifiers and commit messages are English.
- Every API input is validated by huma's schema; the server never trusts the client's checks.
- Admin endpoints require the admin role **and** a non-public origin (loopback, LAN or Tailscale). Keep both checks when adding one.
- Secrets (passwords, session and invite tokens) are stored only as hashes.

## GitHub

The owner has handed GitHub work to Claude, merging included (decided 2026-12-09).

- Every change goes on its own `claude/<topic>` branch and through a pull request into `main`; nothing is pushed to `main` directly.
- The PR body says what changed and why, and lists deleted files (or "Deleted files: none").
- Claude merges its own PR (squash) only once CI is green. Claude's sessions cannot delete remote branches; GitHub's "Automatically delete head branches" setting removes them. A red CI is fixed on the branch, never merged around. The private repo has no branch protection, so this rule is the only guard: keep it.
- Releases: when a phase is finished, Claude tags `vX.Y.Z` on `main`, which builds `hako.exe`, and tells the owner. The PC only offers the update; the owner still clicks to install it.
