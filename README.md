# Luix DB Admin

A self-hosted web tool for PostgreSQL, MySQL and SQLite, made as a modern replacement for Adminer. It runs as a single
container and stores its own data in SQLite.

> **Status: early development.** You can browse structure and data, edit rows, run SQL and create databases. Exporting data
> comes next, see the [design document](docs/architecture.md) (Chinese).

## Quick start

You need Docker with Compose.

```bash
curl -O https://raw.githubusercontent.com/pm6422/luix-db-admin/main/docker-compose.yml
curl -o .env https://raw.githubusercontent.com/pm6422/luix-db-admin/main/.env.example
# Set APP_SECRET_KEY and ADMIN_PASSWORD in .env
docker compose up -d
```

Open <http://localhost:8030>.

Whoever signs in can work on your databases. Do not expose the application to the internet without HTTPS.

## Sign-in

| `AUTH_MODE` | Who can sign in | Required settings |
| :--- | :--- | :--- |
| `local` (default) | One administrator | `ADMIN_PASSWORD` |
| `oidc` | The verified email addresses in `ADMIN_EMAILS` | `ADMIN_EMAILS`, `OIDC_ISSUER_URI`, `OIDC_CLIENT_ID`, `OIDC_CLIENT_SECRET`, `APP_URL` |

For OIDC, register `<APP_URL>/open-api/auth/callback` as the redirect address and `<APP_URL>/` as the address after
signing out. The provider must send the `email` and `email_verified` claims.

Changing the password, the sign-in mode or `ADMIN_EMAILS` ends the affected sessions at the next start.

All settings are described in [.env.example](.env.example).

## Connections

Supported: PostgreSQL 15 and later, MySQL 8.0 and later, SQLite 3.

Add connections in the browser, or in `.env`. Those from `.env` cannot be changed in the browser:

```bash
CONNECTION_MAIN_URL=postgres://app@postgres:5432/app?sslmode=require   # disable (default), require or verify-full
CONNECTION_MAIN_PASSWORD=secret     # as it is, without URL escaping
CONNECTION_MAIN_NAME=Main           # optional
CONNECTION_MAIN_READ_ONLY=true      # optional
```

- Use a database account that has only the permissions you need. The read-only switch prevents mistakes; it does not
  replace permissions.
- `localhost` is the container itself. To reach a database in another container, put both in the same Docker network and
  use the container name.
- Passwords added in the browser are encrypted with `APP_SECRET_KEY`. If the key changes, they must be entered again.

### SQLite files

Mount the **folder** of the database below `/databases`, not only the file, because SQLite keeps `-wal` and `-shm` files
next to it:

```yaml
    volumes:
      - /path/to/app/data:/databases/app
```

- The container must run as the user who owns the files, otherwise either program may be locked out by files the other one
  created. If that is not user 1000, set `user: "<uid>:<gid>"` and give that user a writable `/data`.
- Do not mount the folder read-only; use the read-only switch of the connection instead.
- Network folders (NFS, SMB) do not work reliably with SQLite.

To create a new database file, add a connection and select "Create this file if it does not exist".

## Editing and SQL

- Changed rows are saved together, after you have seen the SQL. Nothing is saved if somebody else changed one of them in
  the meantime.
- A table can be edited if it has a primary key or a unique index without empty values. SQLite tables without one use
  their `rowid`.
- The SQL editor runs the selected text, or everything, and stops at the first error. A transaction that is still open
  at the end is rolled back.
- `DROP`, `TRUNCATE`, and `UPDATE` or `DELETE` without `WHERE` must be confirmed.
- The history keeps the SQL you ran for 30 days, including values in it. Set `HISTORY_RETENTION_DAYS=0` to keep nothing.

## Data and permissions

The container runs as user 1000 and keeps its data in the `/data` volume. If you mount a host folder there instead of
the volume, that user must be able to write to it.

## Development

Go 1.27 and Node.js 22 are needed.

```bash
cp .env.example .env            # set APP_SECRET_KEY and ADMIN_PASSWORD
DATA_DIR=./data go run ./cmd/dbadmin

cd frontend && npm install && npm run dev   # http://localhost:8031
```

For OIDC during development, set `APP_URL=http://localhost:8031`.

```bash
go test ./...                   # needs Docker, starts PostgreSQL and MySQL
scripts/check-licenses.sh       # no GPL dependencies in the image
```

## License

[Apache License 2.0](LICENSE)

Icons: [Solar Icons](https://www.figma.com/community/file/1166831539721848736) by 480 Design, licensed under
[CC BY 4.0](https://creativecommons.org/licenses/by/4.0/).
