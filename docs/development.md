# Development

## Prerequisites

- The toolchain in `.prototools`: Go, Node, pnpm, moon
- Docker or Podman, changes to the runtime are tested with both
- golangci-lint
- protoc with `protoc-gen-go` and `protoc-gen-go-grpc`, only for protocol changes

## First run

```sh
git clone https://github.com/codifystudios/tidefly
cd tidefly
pnpm install
moon run backend:setup
moon run backend:dev
moon run web:dev
```

The wizard writes `~/.local/share/tidefly-plane/.env.dev`, which `backend:dev` loads. The plane
listens on <http://localhost:8181>. Set `API_DOCS_ENABLED=true` for the API reference.

## Tasks

| Task | Does |
| --- | --- |
| `backend:dev` | plane with hot reload |
| `backend:dev-agent` | agent from source |
| `backend:test` | Go tests |
| `backend:lint` | golangci-lint |
| `backend:build` | all binaries into `bin/` |
| `backend:proto` | regenerate the protocol code |
| `web:check`, `web:lint`, `web:build` | dashboard |

Run one with `moon run <task>`.

## Database changes

The schema changes only through [goose](https://github.com/pressly/goose) migrations in
`internal/plane/infra/database/migrations`, which the plane applies when it starts. To change a
model, add the next numbered file, such as `00002_service_note.sql`:

```sql
-- +goose Up
ALTER TABLE services ADD COLUMN note text;
```

List a new model in `models.All`. A released migration is never edited, and there are no down
migrations. The test in `tests/plane/database` fails when the migrations and the models differ.

## Tests

Go tests live under `tests/`. Tests that need a database are skipped unless `TEST_DATABASE_URL` points to a
Postgres database whose user may create databases. Adding tests is part of the
[roadmap](../ROADMAP.md). The rules are in the [style guide](style-guide.md#tests).
