import { queryOptions } from "@tanstack/react-query";
import axios from "axios";
import { api } from "@/lib/api";

export type EngineName = "postgres" | "mysql" | "sqlite";
export type TlsMode = "disable" | "require" | "verify-full";

export const ENGINE_LABELS: Record<EngineName, string> = {
  postgres: "PostgreSQL",
  mysql: "MySQL",
  sqlite: "SQLite",
};

export interface ConnectionForm {
  name: string;
  engine: EngineName;
  host: string;
  port: number;
  username: string;
  /** null keeps the stored password. */
  password: string | null;
  database: string;
  filePath: string;
  tlsMode: TlsMode;
  tlsCa: string;
  readOnly: boolean;
  color: string;
  /** Creates the SQLite file if it does not exist. */
  createFile?: boolean;
}

export interface Connection extends Omit<ConnectionForm, "password" | "createFile"> {
  key: string;
  hasPassword: boolean;
  passwordLost: boolean;
  /** Configured in the environment, so server and user cannot be changed here. */
  preset: boolean;
  /** Whether a connection to the server is open at the moment. */
  connected: boolean;
}

export interface Overview {
  databases: boolean;
  schemas: boolean;
  version: string;
  database: string;
  databaseList: string[];
}

export type ObjectKind =
  | "table"
  | "view"
  | "materialized_view"
  | "foreign_table"
  | "virtual_table";

export interface DbObject {
  name: string;
  kind: ObjectKind;
  estimatedRows: number | null;
  comment?: string;
}

export interface Column {
  name: string;
  type: string;
  nullable: boolean;
  default: string | null;
  extra?: string;
  comment?: string;
  primaryKey: boolean;
  binary: boolean;
  /** Computed by the database, or not editable here. */
  readOnly: boolean;
}

export interface TableDetails {
  kind: ObjectKind;
  comment?: string;
  columns: Column[];
  indexes: Array<{
    name: string;
    columns: string[];
    primary: boolean;
    unique: boolean;
    where?: string;
  }>;
  foreignKeys: Array<{
    name: string;
    columns: string[];
    refSchema: string;
    refTable: string;
    refColumns: string[];
    onUpdate: string;
    onDelete: string;
  }>;
  checks: Array<{ name: string; definition: string }>;
  ddl: { sql: string; note?: string };
}

/** Values are text exactly as the database wrote them, never JavaScript numbers. */
export type Cell =
  | null
  | string
  | { kind: "binary"; size: number; hex: string }
  | { kind: "truncated"; size: number; text: string };

export interface Row {
  key: string[] | null;
  cells: Cell[];
}

export interface RowSet {
  columns: Column[];
  rows: Row[];
  hasMore: boolean;
  ordered: boolean;
  /** Why existing rows cannot be changed; empty if they can. */
  editProblem: string;
  insertable: boolean;
}

export type FilterOp =
  | "eq"
  | "ne"
  | "lt"
  | "le"
  | "gt"
  | "ge"
  | "contains"
  | "null"
  | "not_null";

export interface Filter {
  column: string;
  op: FilterOp;
  value: string;
}

export interface Sort {
  column: string;
  desc: boolean;
}

/** Where a list of objects comes from. */
export interface Place {
  connection: string;
  database: string;
  schema: string;
}

export interface TableRef extends Place {
  name: string;
}

export interface RowQuery {
  filters: Filter[];
  sort: Sort[];
  limit: number;
  offset: number;
}

export const connectionPath = (key: string) => `/api/connections/${encodeURIComponent(key)}`;

/** The form that leaves a connection as it is. */
export const formOf = (c: Connection): ConnectionForm => ({
  name: c.name,
  engine: c.engine,
  host: c.host,
  port: c.port,
  username: c.username,
  password: c.hasPassword || c.preset ? null : "",
  database: c.database,
  filePath: c.filePath,
  tlsMode: c.tlsMode,
  tlsCa: c.tlsCa,
  readOnly: c.readOnly,
  color: c.color,
});

export const connectionsApi = {
  create: (form: ConnectionForm) => api.post("/api/connections", form),
  update: (key: string, form: ConnectionForm) => api.put(connectionPath(key), form),
  disconnect: (key: string) => api.post(`${connectionPath(key)}/disconnect`),
  remove: (key: string) => api.delete(connectionPath(key)),
  test: (key: string, form: ConnectionForm, signal?: AbortSignal) =>
    api
      .post<{ version: string; databaseList: string[] | null }>(
        "/api/connections/test",
        { ...form, key },
        { signal },
      )
      .then((r) => r.data),
};

export const connectionsQuery = queryOptions({
  queryKey: ["connections"],
  queryFn: () =>
    api.get<Connection[]>("/api/connections").then((r) => r.data),
});

export const sqliteFilesQuery = queryOptions({
  queryKey: ["sqlite-files"],
  queryFn: () => api.get<string[]>("/api/sqlite-files").then((r) => r.data),
});

/** Everything read from one connection starts with this key. */
export const databaseKey = (connection: string) => ["database", connection];

export const overviewQuery = (connection: string) =>
  queryOptions({
    queryKey: [...databaseKey(connection), "overview"],
    queryFn: ({ signal }) =>
      api
        .get<Overview>(`${connectionPath(connection)}/overview`, { signal })
        .then((r) => r.data),
  });

export const schemasQuery = (connection: string, database: string) =>
  queryOptions({
    queryKey: [...databaseKey(connection), "schemas", database],
    queryFn: ({ signal }) =>
      api
        .get<string[]>(`${connectionPath(connection)}/schemas`, {
          params: { database },
          signal,
        })
        .then((r) => r.data),
  });

export const objectsQuery = ({ connection, database, schema }: Place) =>
  queryOptions({
    queryKey: [...databaseKey(connection), "objects", database, schema],
    queryFn: ({ signal }) =>
      api
        .get<DbObject[]>(`${connectionPath(connection)}/objects`, {
          params: { database, schema },
          signal,
        })
        .then((r) => r.data),
  });

export const tableQuery = ({ connection, ...params }: TableRef) =>
  queryOptions({
    queryKey: [...databaseKey(connection), "table", params],
    queryFn: ({ signal }) =>
      api
        .get<TableDetails>(`${connectionPath(connection)}/table`, { params, signal })
        .then((r) => r.data),
  });

export const rowsQuery = ({ connection, ...table }: TableRef, query: RowQuery) =>
  queryOptions({
    queryKey: [...databaseKey(connection), "rows", table, query],
    queryFn: ({ signal }) =>
      api
        .post<RowSet>(
          `${connectionPath(connection)}/rows/query`,
          { ...table, ...query },
          { signal },
        )
        .then((r) => r.data),
  });

export const countQuery = (
  { connection, ...table }: TableRef,
  filters: Filter[],
) =>
  queryOptions({
    queryKey: [...databaseKey(connection), "count", table, filters],
    queryFn: ({ signal }) =>
      api
        .post<{ count: number }>(
          `${connectionPath(connection)}/rows/count`,
          { ...table, filters },
          { signal },
        )
        .then((r) => r.data.count),
  });

/** Loads one complete value. */
export async function loadCell(
  { connection, ...table }: TableRef,
  column: string,
  key: string[],
): Promise<Blob> {
  try {
    const response = await api.post<Blob>(
      `${connectionPath(connection)}/rows/cell`,
      { ...table, column, key },
      { responseType: "blob" },
    );
    return response.data;
  } catch (error) {
    // The message arrives as a file here, like the value would have.
    if (axios.isAxiosError(error) && error.response?.data instanceof Blob) {
      const text = await error.response.data.text();
      try {
        error.response.data = JSON.parse(text);
      } catch {
        error.response.data = {};
      }
    }
    throw error;
  }
}

export function formatSize(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  return `${(bytes / 1024 / 1024).toFixed(1)} MB`;
}
