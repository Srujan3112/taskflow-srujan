# TaskFlow (Backend)

TaskFlow is a **task and project management API**: sign up, organize work into projects, add tasks with status and assignments, and inspect progress—all over a **JSON REST** surface. This submission is the **Backend Engineer** track; use **`postman/TaskFlow.postman_collection.json`** or `curl` to exercise it.

---

## What you can do

| Area | What’s possible |
|------|------------------|
| **Accounts** | Register, log in, receive a **JWT** (24h). All non-auth routes use `Authorization: Bearer <token>`. |
| **Projects** | Create projects, list those you **own** or **collaborate on** (assignee or task creator), open a project with its **tasks** and **members**, rename/update description (**owner**), delete a project and its tasks (**owner**). |
| **Tasks** | Add tasks to a project (title, description, priority, assignee, due date). **List** with filters **`?status=`** and **`?assignee=`**. **Update** any mix of fields (including clearing assignee or due date). **Delete** if you’re the **project owner** or the task **creator**. Status flows **todo → in_progress → done**. |
| **Insights** | **`GET /projects/:id/stats`** — counts by status and by assignee. |
| **Large lists** | **Keyset pagination** on **`GET /projects`** and **`GET /projects/:id/tasks`** (`limit`, `starting_after` / `ending_before`, `has_next` / `has_prev`, cursors)—good for UIs and stable under concurrent changes. |
| **Errors** | Predictable JSON: **400** validation (field map), **401** unauthenticated, **403** forbidden, **404** not found. |

---

## Tech stack

Go 1.25 · **Gin** (HTTP) · **Uber Fx** (wiring & lifecycle) · **pgx** + PostgreSQL 16 · **golang-migrate** (up/down SQL) · JWT + **bcrypt** (cost 12) · **Zap** logging · Docker (multi-stage API image).

---

## Architecture

### Why this structure?

I split things into `internal/handlers`, `internal/router`, and `internal/repo` to keep responsibilities clear. HTTP concerns like JSON binding, status codes, and auth handling stay at the edge, while all SQL lives in the repo layer. This makes the code easier to navigate—if someone asks “where is this query?”, there’s a single place to look—and avoids surprises you sometimes get with ORMs.

I used **Uber Fx** (`internal/app`) mainly for dependency wiring and lifecycle management. It makes it easy to enforce a clean startup and shutdown sequence—for example: run migrations, optionally seed data, then start the server. On shutdown, the HTTP server stops gracefully before closing database connections. Without this, the same logic often becomes messy inside `main()`.

**Gin** was a practical choice for routing and middleware. It’s widely used, easy to understand, and provides a good structure without straying too far from Go’s standard library.

Running migrations (and optional seeding) in the same process improves developer experience. You can bring everything up with `docker compose up`, and the service is ready to accept traffic without manual setup.

### Tradeoffs

**Explicit SQL vs ORM** — Writing raw SQL adds some boilerplate, but it gives full control and predictability. Queries behave exactly as written, indexes are explicit, and it fits well with a migration-driven approach.

**Cursor (keyset) pagination vs offset pagination** — Cursor-based pagination is more stable when data changes, since it avoids skipping or duplicating rows during inserts. Offset pagination is simpler but less reliable under concurrent updates. I chose stability, though offset-based pagination could be added as an alternative if needed.

**Stateless JWT authentication** — JWTs are easy to scale since there’s no server-side session state. The tradeoff is that tokens can’t be revoked immediately without adding mechanisms like blocklists or refresh-token flows.

**Using Fx** — Fx simplifies lifecycle and dependency management, but introduces an extra abstraction that may require some familiarity for new readers.



## Running locally

**Docker** + **Docker Compose** only. Defaults are in `docker-compose.yml`; optional root **`.env`** overrides (`cp .env.example .env`).

```bash
git clone <your-repo-url>
cd <your-repo-directory>
docker compose up --build
```

- **API:** [http://localhost:8080](http://localhost:8080) (or `API_PORT` in `.env`)
- **Postgres:** `localhost:5432` (or `POSTGRES_PORT`)

Smoke test (after seed):

```bash
curl -sS -X POST http://localhost:8080/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"email":"test@example.com","password":"password123"}'
```

**Postman / Bruno:** import `postman/TaskFlow.postman_collection.json` → run **seed → auth → Login (seed user)** first, then **projects** / **project-tasks** / **tasks** / **errors**.

---

## Migrations

Applied **automatically** when the API starts (`DATABASE_URL`, `MIGRATIONS_PATH` in Docker).

**Manual** (from `backend/`, with local Postgres + migrate CLI):

```bash
export DATABASE_URL='postgres://taskflow:taskflow@localhost:5432/taskflow?sslmode=disable'
migrate -path migrations -database 'pgx5://taskflow:taskflow@localhost:5432/taskflow?sslmode=disable' up
migrate -path migrations -database 'pgx5://taskflow:taskflow@localhost:5432/taskflow?sslmode=disable' down 1
```

---

## Test credentials

With seed enabled (`RUN_SEED=true`, default in Compose):

| Field    | Value              |
|----------|--------------------|
| Email    | `test@example.com` |
| Password | `password123`      |

---

## API reference

Base URL: `http://localhost:8080` · responses **`application/json`**.

| Method | Path | Auth | Description |
|--------|------|------|-------------|
| POST | `/auth/register` | No | Register → `201` `{ "token", "user" }` |
| POST | `/auth/login` | No | Login → `200` `{ "token", "user" }` |
| GET | `/projects` | Bearer | Paginated list (see below) |
| POST | `/projects` | Bearer | Create project |
| GET | `/projects/:id` | Bearer | Project + tasks + members |
| PATCH | `/projects/:id` | Bearer | Owner: update name / description |
| DELETE | `/projects/:id` | Bearer | Owner: delete → `204` |
| GET | `/projects/:id/stats` | Bearer | Counts by status & assignee |
| GET | `/projects/:id/tasks` | Bearer | Filter `?status=`, `?assignee=` + pagination |
| POST | `/projects/:id/tasks` | Bearer | Create task (`todo` by default) |
| PATCH | `/tasks/:id` | Bearer | Partial update |
| DELETE | `/tasks/:id` | Bearer | Owner or task creator → `204` |

**Errors:** `400` `{ "error": "validation failed", "fields": { ... } }` · `401` / `403` / `404` with `{ "error": "..." }`.

**Pagination** (`GET /projects`, `GET /projects/:id/tasks`): ordered by `created_at DESC`, `id DESC`; `limit` (default 20, max 100); `starting_after` or `ending_before` from `next_cursor` / `prev_cursor`; response includes `total`, `has_next`, `has_prev`, cursors.

Full runnable examples: **`postman/TaskFlow.postman_collection.json`**.

---

## What you’d do with more time

- **Caching** (e.g. Redis) for hot reads; invalidate on writes.
- **CI/CD** — lint, unit + integration jobs, image builds on tags.
- **Audit logs** for mutations (who / what / when).
- **Connection pooling** — tune pgxpool, expose pool health metrics.
- **Metrics & observability** — HTTP/DB metrics, request IDs, tracing, `/health` & `/ready`.
- Deeper **integration** tests (403 paths, concurrency).

---

## Tests

```bash
cd backend && go test ./... -count=1
```

Integration (Docker — ephemeral Postgres per run):

```bash
cd backend && go test -tags=integration ./integration/ -count=1 -v
```

Covers auth, project/task flows, `401` / validation `400`, **pagination** and invalid cursor `400`.

---

## Repo layout

```
backend/
  cmd/server/          entrypoint
  internal/            app, router, handlers, middleware, models, repo, config, db, …
  migrations/          SQL up/down
  scripts/             seed.sql
  integration/         API tests (build tag: integration)
postman/               TaskFlow.postman_collection.json
docker-compose.yml
.env.example
```
