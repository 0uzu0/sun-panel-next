# Sun-Panel Next

Independent, self-hosted dashboard and application portal.

## Project status
- M1 foundation: complete (Go/Vue toolchain, SQLite/MySQL foundation, authentication bootstrap, CI and container deployment files).
- M2 dashboard engine: unified dashboard UI, owned groups/cards, editing, mixed card sizes and persisted ordering are implemented on `m2-dashboard-engine`; CI validation is required before merge.

## Stack
Vue 3, TypeScript, Vite, Pinia; Go, Gin, GORM; SQLite/MySQL; Docker Compose.

## Development
Backend (Go 1.23+): `cd backend && go mod download && BOOTSTRAP_TOKEN="$(openssl rand -hex 32)" go run ./cmd/server`.
Frontend (Node.js 22+): `cd frontend && npm install && npm run dev`.

## First administrator
Set a strong `BOOTSTRAP_TOKEN`. While the database has no users, call `POST /api/v1/auth/bootstrap` with token, email, display_name and a password of at least 12 characters. Bootstrap closes after the first user is created.

## Dashboard API
- `GET /api/v1/dashboard`: current user's dashboard, groups and cards (creates a default dashboard on first access).
- `POST /api/v1/dashboard/groups`, `PATCH/DELETE /api/v1/dashboard/groups/:id`, `PATCH /api/v1/dashboard/groups/order`.
- `POST /api/v1/dashboard/groups/:id/cards`, `PATCH/DELETE /api/v1/dashboard/cards/:cardId`, `PATCH /api/v1/dashboard/groups/:id/cards/order`.
All dashboard routes require an authenticated session and enforce ownership in database queries.

Public access and Docker integration remain disabled by default. No legacy database/config import is provided.
