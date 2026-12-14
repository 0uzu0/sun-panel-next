# Sun-Panel Next

Independent, self-hosted dashboard and application portal.

## Project status

The repository is in the M1 foundation phase. This is a clean implementation and does not import or migrate Sun-Panel v1.x database/configuration data.

## Stack

- Frontend: Vue 3, TypeScript, Vite, Pinia
- Backend: Go, Gin, GORM
- Databases: SQLite and MySQL
- Authentication: Argon2id password hashing and opaque server-side sessions
- Deployment: Docker Compose

## Repository layout

```text
.
├── backend/             # Go API service
├── frontend/            # Vue application
├── deploy/               # Container deployment assets
├── .github/workflows/    # CI workflows
├── .env.example
└── README.md
```

## Local development

### Backend

Requires Go 1.23+.

```bash
cd backend
cp ../.env.example .env
go mod download
go run ./cmd/server
```

The API listens on `http://localhost:3002` by default.

### Frontend

Requires Node.js 22+.

```bash
cd frontend
npm install
npm run dev
```

The Vite development server proxies `/api` to the backend.

## First administrator

Set a strong `BOOTSTRAP_TOKEN` in the backend environment. While the database has no users, submit that token to `POST /api/v1/auth/bootstrap` with the initial administrator email and password. The bootstrap endpoint becomes permanently unavailable after the first user is created.

## Configuration

See [.env.example](.env.example). SQLite is the default. Set `DB_DRIVER=mysql` and the MySQL connection variables to use MySQL.

## Security notes

- Public dashboard access is disabled by default.
- Docker integration is disabled by default.
- Third-party micro-app execution is not enabled in M1.
- Never expose the bootstrap token or database credentials.
- Use HTTPS behind a trusted reverse proxy in production.

## License

License selection is pending project-owner confirmation.
