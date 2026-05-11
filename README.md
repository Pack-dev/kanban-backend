# kanban-backend

Go + Gin + SQLite REST API for the Kanban app. JWT auth with global RBAC (admin / user).

Companion repos:
- Frontend: https://github.com/Pack-dev/kanban-frontend
- Orchestrator (docker-compose, canonical docs, agent definitions): https://github.com/Pack-dev/kanban-control-panel

## Run

```bash
cp .env.example .env       # then fill in JWT_SECRET
go mod tidy
go run ./cmd/server        # http://localhost:8080
```

## Test

```bash
go test ./... -count=1 -cover
```

Coverage targets: `internal/handlers` ≥ 76% (currently ~82%).

## Env vars

| Var             | Default                  | Purpose                                                              |
|-----------------|--------------------------|----------------------------------------------------------------------|
| `PORT`          | `8080`                   | HTTP port                                                            |
| `JWT_SECRET`    | *(required)*             | Signs JWTs                                                           |
| `DB_PATH`       | `./data/app.db`          | SQLite file                                                          |
| `CORS_ORIGIN`   | `http://localhost:5173`  | Allowed CORS origin                                                  |
| `PROMOTE_EMAIL` | *(unset)*                | Dev convenience — promotes a single existing user to admin on boot   |

## Layout

```
cmd/server/      entry point + main.go
internal/
  auth/          JWT + bcrypt
  config/        env loading
  db/            migrations + table-specific query helpers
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
- All deletes cascade via SQLite FKs (`_pragma=foreign_keys(1)` is load-bearing).
- Booleans on the wire = integer 0/1 (matches storage type).
- Empty-body PUT → 400.
