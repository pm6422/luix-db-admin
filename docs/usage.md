# Usage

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
