# kanban-backend

Go + Gin + **Postgres** REST API for the Kanban app. JWT auth with global RBAC (admin / user).

Companion repos:
- Frontend: https://github.com/Pack-dev/kanban-frontend
- Orchestrator (docker-compose, canonical docs, agent definitions): https://github.com/Pack-dev/kanban-control-panel

## Run

Requires a reachable Postgres instance (the control-panel's `docker compose` includes one).

```bash
cp .env.example .env       # set JWT_SECRET; check DATABASE_URL
go mod tidy
go run ./cmd/server        # http://localhost:8080
```

The server runs the idempotent migration on startup (`CREATE TABLE IF NOT EXISTS` + `ALTER TABLE ADD COLUMN IF NOT EXISTS`).

## Test

Tests are integration tests against a real Postgres. Each test creates and drops its own schema, so the test user must have `CREATE` and `DROP SCHEMA` privileges.

```bash
TEST_DATABASE_URL=postgres://kanban:kanban@localhost:5432/kanban_test?sslmode=disable \
  go test ./... -count=1 -cover
```

If `TEST_DATABASE_URL` is unset, integration tests **skip** rather than fail — useful for syntax-only `go test ./...` checks. Coverage target on `internal/handlers` ≥ 76%.

## Env vars

| Var                 | Default                                                       | Purpose                                                              |
|---------------------|---------------------------------------------------------------|----------------------------------------------------------------------|
| `PORT`              | `8080`                                                        | HTTP port                                                            |
| `JWT_SECRET`        | *(required)*                                                  | Signs JWTs                                                           |
| `DATABASE_URL`      | *(required)*                                                  | `postgres://user:pw@host:port/dbname?sslmode=disable`                |
| `CORS_ORIGIN`       | `http://localhost:5173`                                       | Allowed CORS origin                                                  |
| `PROMOTE_EMAIL`     | *(unset)*                                                     | Dev convenience — promotes a single existing user to admin on boot   |
| `TEST_DATABASE_URL` | *(unset, tests only)*                                         | Postgres URL used by `go test`. Unset → integration tests skip.      |

## Layout

```
cmd/server/      entry point + main.go
internal/
  auth/          JWT + bcrypt
  config/        env loading
  db/            migrations (Migrate exported for tests) + table-specific helpers
  handlers/      gin handlers + RegisterRoutes (single source of truth)
  middleware/    RequireAuth, RequireAdmin, CORS
  models/        Board/Column/Card/Label/ChecklistItem/User structs
```

## API

Full contract is in the control-panel repo's `doc/spec.md` §6. Endpoints at a glance:

- `POST /api/auth/{register,login,logout}` — JWT-based auth. First registered user becomes admin.
- `GET|POST /api/boards`, `GET|PUT|DELETE /api/boards/:id` — boards CRUD; `GET /:id` is hydrated (columns → cards → labels + checklist).
- `POST /api/boards/:id/columns`, `PUT|DELETE /api/columns/:id` — columns.
- `POST /api/columns/:id/cards`, `PUT|DELETE /api/cards/:id` — cards. `PUT` accepts `column_id` for cross-column move.
- `POST /api/boards/:id/labels`, `PUT|DELETE /api/labels/:id`, `POST|DELETE /api/cards/:id/labels[/:labelId]` — labels.
- `POST /api/cards/:id/checklist`, `PUT|DELETE /api/checklist/:id` — checklist items (`done` is integer 0/1 on the wire).
- `GET /api/admin/users`, `PUT /api/admin/users/:id/role`, `DELETE /api/admin/users/:id`, `GET /api/admin/boards` — admin-only.

Status codes: 200 / 201 / 400 / 401 / 403 (admin-only denial) / 404 (cross-user or cross-board, never leaks existence) / 409 / 500.

## Conventions

- Idiomatic Go. Thin handlers; business logic in `internal/db`.
- All deletes cascade via Postgres FKs (`ON DELETE CASCADE` declared on every reference; FK enforcement is built-in).
- Booleans on the wire = integer 0/1 (matches storage column type — `done INTEGER`).
- Timestamps: app-managed `created_at` / `updated_at` columns are `TEXT` carrying RFC 3339 strings (via `nowISO()`). `users.created_at` is a `TIMESTAMPTZ DEFAULT NOW()` (auto-populated on insert).
- Empty-body PUT → 400.
- Driver: `github.com/jackc/pgx/v5/stdlib` (database/sql compatibility). Placeholders are `$1, $2, ...` (Postgres positional).
- Inserts use `RETURNING id` rather than `LastInsertId` (which Postgres doesn't support).
