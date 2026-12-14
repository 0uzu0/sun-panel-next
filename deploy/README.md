# Deployment

## SQLite (default)

1. Copy this directory's compose file and the root environment template:

   ```sh
   cp ../.env.example .env
   ```

2. Set a unique `BOOTSTRAP_TOKEN` (at least 32 random bytes), keep it private, and set `COOKIE_SECURE=true` when serving over HTTPS.
3. Start the stack:

   ```sh
   docker compose --env-file .env -f compose.yml up -d --build
   ```

4. Open `http://SERVER:8080` (or the configured `HTTP_PORT`). Put a TLS reverse proxy in front of the service for production use.
5. Create the first administrator through `POST /api/v1/auth/bootstrap` using the bootstrap token. The endpoint closes after the first user exists.

## MySQL

Set `DB_DRIVER=mysql`, configure `DB_MYSQL_PASSWORD` and `MYSQL_ROOT_PASSWORD`, then start the MySQL profile:

```sh
docker compose --env-file .env -f compose.yml --profile mysql up -d --build
```

The database service is included only in the `mysql` profile. For production, replace example passwords, restrict database network access, and maintain off-host backups.

## Data

SQLite data is stored in the `sun_panel_data` volume. MySQL data is stored in `mysql_data`. Back up volumes before upgrades. Do not expose the backend port directly to the public internet.

## Docker integration (optional, high privilege)

The backend service mounts `/var/run/docker.sock` itself, so no extra compose file is needed. Set `DOCKER_GID` to the socket's group id (`stat -c '%g' /var/run/docker.sock`) so the unprivileged `app` user can open it, then enable Docker Integration in the settings. Docker API access is equivalent to host root; remove the socket mount line when the feature is not needed.
