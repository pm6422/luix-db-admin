# Luix DB Admin

A self-hosted web tool for PostgreSQL, MySQL and SQLite, made as a modern replacement for Adminer. It runs as a single
container and stores its own data in SQLite.

- Browse structure and data, with filters and sorting
- Edit rows, and see the SQL before it runs
- Run SQL with completion, history and saved queries, and cancel it
- Create and delete databases
- Export tables, query results and whole schemas

![Rows of a table](docs/images/table.png)

![A query and its result](docs/images/query.png)

The reasons behind the design are in the [design document](docs/architecture.md) (Chinese).

## Quick start

You need Docker with Compose.

```bash
curl -O https://raw.githubusercontent.com/pm6422/luix-db-admin/main/docker-compose.standalone.yml
curl -o .env https://raw.githubusercontent.com/pm6422/luix-db-admin/main/.env.example
# Set APP_SECRET_KEY and ADMIN_PASSWORD in .env
docker compose -f docker-compose.standalone.yml up -d
```

Open <http://localhost:8030>.

Whoever signs in can work on your databases. Do not expose the application to the internet without HTTPS.

### Next to an existing PostgreSQL, with OIDC

[docker-compose.yml](docker-compose.yml) joins an external Docker network, signs in with OIDC, and has a connection to
the PostgreSQL of that network. Set `APP_SECRET_KEY`, `POSTGRES_PASSWORD` and the OIDC settings in `.env`, then:

```bash
docker compose up -d
```

The name of the network can be changed with `DOCKER_NETWORK`.

## Sign-in

| `AUTH_MODE` | Who can sign in | Required settings |
| :--- | :--- | :--- |
| `local` (default of `docker-compose.standalone.yml`) | One administrator | `ADMIN_PASSWORD` |
| `oidc` (default) | Users with the role `luix-db-admin:admin`, or the verified email addresses in `ADMIN_EMAILS` if it is set | `OIDC_ISSUER_URI`, `OIDC_CLIENT_ID`, `OIDC_CLIENT_SECRET`, `APP_URL` |

For OIDC, register `<APP_URL>/api/auth/callback` as the redirect address and `<APP_URL>/` as the address after
signing out.

- **By role** (default): assign the role `luix-db-admin:admin` at the provider. It must support the `roles` scope and send
  the role names in the `roles` claim. Without the role, nobody can sign in. Removing the role takes effect at the next sign-in,
  at the latest when the session ends (7 days, or 24 hours without activity).
- **By email**: for providers without roles, set `ADMIN_EMAILS`. The provider must send the `email` and
  `email_verified` claims. Roles are ignored then.

Changing the password, the sign-in mode or `ADMIN_EMAILS` ends the affected sessions at the next start.

All settings are described in [.env.example](.env.example).

## Connections

Supported: PostgreSQL 15 and later, MySQL 8.0 and later, SQLite 3.

Add connections in the browser, or in `.env` (with `docker-compose.yml`: under `environment`). For those from `.env`, the browser can change the name, color and default
database, and add the read-only switch, but not the server, user and password:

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
- Open tabs are remembered for each user and connection, in every browser, together with the text of the queries. The
  SQL is stored in the database of DB Admin until its tab is closed. Results and unsaved changes to rows are not kept.
- `DROP`, `TRUNCATE`, and `UPDATE` or `DELETE` without `WHERE` must be confirmed.
- To copy a value, use the button that appears on it, or select it and press Ctrl+C or ⌘C.
- To delete a database, choose it and use the button next to it. The database in which the connection starts cannot be
  deleted.
- The history keeps the SQL you ran for 30 days, including values in it. Set `HISTORY_RETENTION_DAYS=0` to keep nothing.

## Export

| What | Where | Format |
| :--- | :--- | :--- |
| A table or view, with the current filter and sorting | Above the rows | CSV or SQL (views: only the definition as SQL) |
| The result of a query, with all rows | Next to the statement | CSV |
| A schema, or a MySQL or SQLite database | Next to "New Query" | SQL |

- In CSV files, `NULL` is an empty field and an empty text is `""`. Binary values are written as `\x` and hexadecimal digits.
- For a query result, the statement runs again and cannot write anything.
- If something fails midway, the browser reports a failed download. A complete SQL file ends with
  `-- The export is complete.`

Run an SQL file on an empty database:

```bash
psql -v ON_ERROR_STOP=1 -d new_database -f export.sql
mysql new_database < export.sql
sqlite3 -bail new.db < export.sql
```

**This is not a backup.** Permissions and owners are not included, and each file lists at its beginning what else is
missing. Use `pg_dump`, `mysqldump` or `sqlite3 .backup` for backups.

## Data and permissions

The container runs as user 1000 and keeps its data in the `/data` volume. If you mount a host folder there instead of
the volume, that user must be able to write to it.

## Development

Go 1.27 and Node.js 22 are needed.

```bash
cp .env.example .env            # set APP_SECRET_KEY and ADMIN_PASSWORD
(cd frontend && npm ci)
npm run dev                     # http://localhost:8031
npm run stop
```

For OIDC during development, set `APP_URL=http://localhost:8031`.

```bash
npm run test:backend            # needs Docker, starts PostgreSQL and MySQL
scripts/check-licenses.sh       # no GPL dependencies in the image
```

To publish a version, create a GitHub release with a tag such as `v0.1.0`. GitHub Actions tests it and publishes the
image.

## License

[Apache License 2.0](LICENSE)

Icons: [Solar Icons](https://www.figma.com/community/file/1166831539721848736) by 480 Design, licensed under
[CC BY 4.0](https://creativecommons.org/licenses/by/4.0/).
