# hako

A home media server that runs as a Windows service on one always-on PC: an anime library for friends to watch, and a resource area for downloads, uploads (with admin approval) and share links. The design document and UI sketches live outside the repo; this file holds the rules for the code.

## Layout

- `cmd/hako`: the single binary, a windowed program on Windows. Double-clicked, it installs itself in Program Files as the service, updates that copy, or opens its site (`internal/setup`); `uninstall` is what Settings → Apps runs. Also `run` (the service's command; in the foreground elsewhere), `service start|stop|restart`, `tray`, `two-factor off`, `restore`, `openapi`, `version`.
- `cmd/winres`: writes hako.exe's icon, version and manifest; the release build runs it first.
- `internal/`: one package per concern (`auth`, `api`, `apperr`, `app`, `db`, `ffmpeg`, `library`, `netpolicy`, `setup`, `winsvc`, `tray`, …). `api` is the only package that knows about HTTP shapes.
- `internal/db/migrations`: numbered SQL files, applied in order and never edited after they ship. A change is a new file.
- `web/`: React front end, embedded into the binary from `web/dist`.
  - `src/routes`: TanStack Router file routes. Thin: load data, check access, render a feature page.
  - `src/features/<feature>`: pages and components for one feature.
  - `src/components/ui`: shared primitives only.
  - `src/api/schema.gen.ts`: generated from the Go server by `pnpm run gen:api`. Never edit by hand.
  - `messages/zh-TW.json`: every user-facing string, managed by Paraglide JS (`project.inlang/settings.json`). `src/paraglide` is compiled from it on `pnpm install` and by the Vite plugin, and is not committed.

## Commands

Backend, from the repo root:

```
gofmt -l .               # must print nothing
go vet ./... && GOOS=windows go vet ./...
go test ./...
go run ./cmd/winres -version v0.0.0   # icon, version, manifest for the build below
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -ldflags "-H windowsgui" -o hako.exe ./cmd/hako
```

Front end, from `web/`:

```
pnpm install            # also compiles messages into src/paraglide
pnpm run gen:api        # after changing any API type or route
pnpm exec vp dev        # proxies /api to a running `go run ./cmd/hako run`
pnpm exec vp check      # format, lint, type check
pnpm exec vp test
pnpm exec vp build
pnpm exec knip
```

CI runs all of these, plus `staticcheck` and `deadcode -test` for both GOOS values, at the versions pinned as tools in `go.mod` (build them for the host with `go build -o <dir>/ honnef.co/go/tools/cmd/staticcheck golang.org/x/tools/cmd/deadcode`, then run them with `GOOS` set: `go tool` would build them for `GOOS`). A change is done when CI would pass.

## Rules

- **A revision replaces; it does not add.** When behaviour changes, change or delete the old code. No `FooV2`, no `legacy/`, no flag that keeps the old path alive, no commented-out code. Git has the history.
- Delete what becomes unused in the same change. `deadcode` and `knip` fail CI on leftovers.
- A commit that deletes files lists them in its message, so the deletion is on purpose.
- Front-end code is grouped by feature, not by kind. A component used by one feature lives in that feature's folder.
- Styles use the design tokens in `web/src/styles.css`, named as shadcn/ui names them (`background`, `foreground`, `card`, `muted`, `muted-foreground`, `border`, `primary`, `accent`, `ring`, …) plus a few of hako's own (`subtle-foreground`, `faint-foreground`, `border-soft`, `success`, `player-*`, …). `primary` is hako's accent: black in light, white in dark; `destructive` is for what failed or needs doing; `accent` is shadcn's hover and selection fill. No raw colours in components.
- User-facing text is Traditional Chinese. Code, comments, identifiers and commit messages are English.
- No literal UI strings in front-end code: add the message to `web/messages/zh-TW.json` (snake_case key with a feature prefix, `{name}` parameters, `common_` for text several features share) and use `m.key()` from `@/paraglide/messages`. Text with a link or other markup uses `ParaglideMessage`. Dates and numbers format with `getLocale()`. Delete a message when its last use goes.
- The server sends no worded text. A failure a person can act on is an `apperr` error (`apperr.New(kind, "snake_code")`, parameters with `With`); the API sends its code and parameters, and the web client words it from `error_<code>` in the messages, a missing one failing the type check. Other values the client shows (seasons, track languages, skip reasons, log details) go out as codes or plain values for the client to word. Only the tray, the installer's dialogs (`internal/setup/text_windows.go`), the Windows service's description, the plain-text refusal of plain HTTP from the internet (no page loads to word it), the command line and the names of folders on disk are still worded in Go.
- Every API input is validated by huma's schema; the server never trusts the client's checks.
- Admin endpoints require the admin role **and** a non-public origin (loopback, LAN or Tailscale). Keep both checks when adding one.
- Secrets (passwords, session and invite tokens, recovery codes) are stored only as hashes. A secret the server must read back (a TOTP key) is sealed with `secret.Box`, never stored plain.

## GitHub

Claude is the only one working in this repo (decided 2026-12-09). The owner does not touch it: no reviews, no merges, no repo chores. Never hand a repo task back to the owner; if a session cannot do something, leave it and note it. There are no pull requests:

- Commit straight to `main` and push. Before every push, run every check in the Commands section above; CI runs the same set again on a release push.
- The owner does not pay for CI: never ask for an Actions budget or set one. CI runs only on a push that changes `VERSION` (decided 2026-12-12), within the plan's free Actions minutes (2,000 a month, reset on the 1st); every other push is gated by the local checks alone, so never skip them. Raise `VERSION` for a batch of work, about once a day at most, not for every change. Until the minutes reset on 2027-01-01 a release push fails CI at once with a billing message, and a session cannot publish a release itself (its GitHub access refuses creating releases). Before then, each raised `VERSION` goes to the owner in the chat instead (their word, 2026-12-12): run every check on the commit, build hako.exe as `.github/workflows/release.yml` does (build the web, `go run ./cmd/winres -version vX.Y.Z`, the same `go build` with `-X main.version=vX.Y.Z`), zip it as `hako-vX.Y.Z.zip` and send the zip with hako.exe's SHA-256; double-clicked on the PC, it updates the installed copy. Send a zip, not the bare exe, which the desktop app only previews; never push a branch to carry it, since a session cannot delete branches. From 2027-01-01, delete these sentences and release through CI again.
- If CI on a release goes red, the next push fixes it and raises `VERSION` again, before any other work.
- Releases: when a phase is finished, Claude raises the version in `VERSION` (`X.Y.Z`, no `v`) in a commit to `main`. Once CI on that commit is green, the Release workflow tags it `vX.Y.Z`, builds `hako.exe` and publishes the release; Claude then tells the owner. Never push a tag with git; only the Release workflow makes a release. The PC only offers the update; the owner still clicks to install it.
