# AGENTS.md

ZapGo is a single-binary Linux desktop WhatsApp client: Go + Qt 6 Widgets (MIQT) + HyperMeow, with local SQLite. UI text and code comments are pt-BR; keep new user-facing strings Portuguese.

## Build and test

Every Go command needs `CGO_ENABLED=1` **and** `-tags sqlite_fts5`. Without the tag, SQLite has no FTS5 and the app/migrations fail. The Makefile already applies both:

- `make build` → `./zapgo` (gitignored), `make run`
- `make test` → `CGO_ENABLED=1 go test -tags sqlite_fts5 ./...`
- `make vet`, `make smoke`
- `make dist` / `make install` → packaging in `~/.local`

Single test:

```bash
CGO_ENABLED=1 go test -tags sqlite_fts5 ./internal/store -run TestOpenAppliesMigrationsAndFTS -v
```

There is no CI. Verify with `make test` and `make vet`; use `make smoke` after UI changes. Smoke runs headless (`QT_QPA_PLATFORM=offscreen`) against `./.smoke`, then exits; set `ZAPGO_SMOKE_SHOT=/tmp/shot.png` to capture the window.

Host requirements: Go 1.27.4, Qt 6.12 dev packages, gcc/pkg-config, `ffmpeg`/`ffprobe`, PipeWire or PulseAudio.

`dist/` and `dist/zapgo` are tracked. `make dist` rewrites the large binary and packaging files, so only run it intentionally.

## Architecture

Startup order in `main.go` matters: `config.Load` → single-instance lock keyed by `app.db` → `store.Open` (runs migrations) → `wa.NewManager` → `ui.App.Run`. A second process with the same data dir signals the running one and exits; use `ZAPGO_DATA_DIR` to run an isolated instance.

- `internal/store` owns all SQLite schema and queries. Migrations are embedded with `go:embed`.
- `internal/wa` wraps HyperMeow (the `github.com/polymorfa/hypermeow` fork, imported as `whatsmeow`) and meowcaller, and emits normalized `wa.Event` values.
- `internal/ui` contains the Qt screens. `internal/ui/app.go` wires them together; screens call `wa.Manager` directly for actions and receive state changes via events.

Qt runs on the main OS thread (`runtime.LockOSThread`). Any callback from a goroutine or the `wa.Manager` that touches widgets must go through `mainthread.Start`; do not mutate widgets from an arbitrary goroutine.

Data lives under `ZAPGO_DATA_DIR` (or `~/.local/share/zapgo`): `app.db`, `wa.db` (WhatsApp session), `media/`, `logs/`. Timestamps in SQLite are Unix milliseconds.

## Repo-specific gotchas

- **Migrations are append-only.** Add `internal/store/migrations/NNNN_name.sql` with the next number. Never edit an applied migration: `schema_migrations` skips it, so existing databases would diverge from new ones.
- **Icon assets are embedded PNGs.** Runtime loads `internal/ui/icons/assets/*.png`; the matching `assets/icons/*.svg` files are design sources only. Changing/adding an SVG requires rasterizing it to the same basename PNG or the UI will not see it.
- Media thumbnailing, conversion, and voice recording shell out to `ffmpeg`/`ffprobe`; call recording also needs a working audio backend.
- Tests open temporary SQLite databases and use synthetic HyperMeow events, so they need no WhatsApp account or network. UI tests cover pure functions only; the smoke test is the UI construction check.
- `ZAPGO_PREVIEW=1` opens the workspace using existing `.smoke/app.db` data without connecting to WhatsApp. `ZAPGO_PREVIEW_LOADING`, `ZAPGO_PREVIEW_THEME`, and the other `ZAPGO_PREVIEW_*` hooks in `internal/ui/app.go` expose specific screens for screenshots.
