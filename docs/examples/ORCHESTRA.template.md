<!-- orchestra:project-doc v1 -->

## About

A server that keeps a team's notes and a web page to read and edit them. It runs on one machine, for a few dozen people. It is not a public service: there is no sign-up.

## Stack

- Go 1.26, SQLite in one file
- TypeScript, Node 22, npm: the page in `web/`
- No framework on either side

## Architecture

- `cmd/notes` starts the server and reads the settings, nothing more.
- `internal/api` turns requests into calls; it holds no rules of its own.
- `internal/notes` holds the rules: who may read, how versions are kept.
- `internal/store` is the only package that knows SQL.
- `web/` is built into the program; it talks to `internal/api` alone.

A call goes one way: api, notes, store.

## Commands

- Dev: `go run ./cmd/notes`
- Tests: `go test ./...`, `npm --prefix web run test`
- Check: `go vet ./...`, `npm --prefix web run lint`
- Demo: `go run ./cmd/notes -demo`
- Prod: `./deploy.sh` (ask first)

## Code rules

- An error says what was being done: `fmt.Errorf("save note: %w", err)`.
- A change of the database is a new file in `internal/store/migrations`; old ones are never edited.
- A test talks to a real database in a temporary folder, not to a fake.
- No new dependency without a word about it first.

## Decisions

- 2026-03-02: SQLite, not a server database. One machine is enough, and a copy of the file is a backup.
- 2026-04-15: every version of a note is kept. People asked to undo a week-old edit.
