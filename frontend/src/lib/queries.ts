import { queryOptions } from "@tanstack/react-query";
import { api } from "@/lib/api";
import type { Change } from "@/lib/changes";
import {
  connectionPath,
  databaseKey,
  type Cell,
  type EngineName,
  type Place,
  type TableRef,
} from "@/lib/databases";

export interface StatementError {
  code?: string;
  message: string;
  detail?: string;
  hint?: string;
  /** In the script. */
  line?: number;
}

export interface ResultSet {
  columns: Array<{ name: string; type: string }>;
  rows: Cell[][];
  truncated: boolean;
}

export interface StatementResult {
  type: "result";
  index: number;
  sql: string;
  line: number;
  durationMs: number;
  sets?: ResultSet[];
  affected?: number | null;
  notices?: string[];
  error: StatementError | null;
}

export interface Ended {
  type: "end";
  status: "ok" | "failed" | "cancelled";
  rolledBack: boolean;
  notRun: number;
}

export type ExecutionEvent =
  | { type: "start"; id: string; statements: number }
  | StatementResult
  | Ended;

export interface Danger {
  line: number;
  reason: string;
  sql: string;
}

export class ExecuteError extends Error {
  readonly status: number;
  /** Statements to confirm. */
  readonly dangers?: Danger[];

  constructor(message: string, status: number, dangers?: Danger[]) {
    super(message);
    this.status = status;
    this.dangers = dangers;
  }
}

const LOST =
  "The connection to the server was lost. It is not known whether the last statement took effect.";

/** Runs a script. Axios cannot read an answer while it arrives, so this uses fetch. */
export async function execute(
  { connection, database, schema }: Place,
  sql: string,
  confirmed: boolean,
  signal: AbortSignal,
  onEvent: (event: ExecutionEvent) => void,
): Promise<void> {
  let response: Response;
  try {
    response = await fetch(`${connectionPath(connection)}/execute`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ database, schema, sql, confirmed }),
      signal,
    });
  } catch {
    throw new ExecuteError("The server cannot be reached.", 0);
  }
  if (!response.ok || !response.body) {
    const answer = await response.json().catch(() => ({}));
    throw new ExecuteError(
      answer.message ?? "Something went wrong.",
      response.status,
      answer.error === "CONFIRM" ? answer.statements : undefined,
    );
  }
  const reader = response.body.getReader();
  const decoder = new TextDecoder();
  let rest = "";
  let ended = false;
  try {
    for (;;) {
      const { done, value } = await reader.read();
      if (done) break;
      const lines = (rest + decoder.decode(value, { stream: true })).split("\n");
      rest = lines.pop() ?? "";
      for (const line of lines) {
        const event = JSON.parse(line) as ExecutionEvent;
        ended = event.type === "end";
        onEvent(event);
      }
    }
  } catch {
    throw new ExecuteError(LOST, 0);
  }
  if (!ended) throw new ExecuteError(LOST, 0);
}

export const cancelExecution = (id: string) =>
  api.post(`/api/executions/${id}/cancel`);

export const completionQuery = ({ connection, ...params }: Place) =>
  queryOptions({
    queryKey: [...databaseKey(connection), "completion", params],
    queryFn: ({ signal }) =>
      api
        .get<Record<string, string[]>>(
          `${connectionPath(connection)}/completion`,
          { params, signal },
        )
        .then((r) => r.data),
    staleTime: 5 * 60_000,
  });

export interface HistoryEntry {
  id: string;
  database: string;
  source: "editor" | "row_edit" | "create_database" | "drop_database";
  sql: string;
  status: Ended["status"];
  rows: number;
  durationMs: number;
  error: string;
  createdAt: string;
}

export const historyQuery = (connection: string) =>
  queryOptions({
    queryKey: ["history", connection],
    queryFn: () =>
      api
        .get<HistoryEntry[]>(`${connectionPath(connection)}/history`)
        .then((r) => r.data),
    staleTime: 0,
  });

export const clearHistory = (connection: string) =>
  api.delete(`${connectionPath(connection)}/history`);

export interface SavedQuery {
  id: string;
  name: string;
  engine: EngineName;
  sql: string;
}

export const savedQueriesQuery = queryOptions({
  queryKey: ["saved-queries"],
  queryFn: () =>
    api.get<SavedQuery[]>("/api/saved-queries").then((r) => r.data),
});

export const savedQueriesApi = {
  /** An empty id creates a new one. */
  save: ({ id, ...query }: SavedQuery) =>
    id
      ? api.put(`/api/saved-queries/${id}`, query)
      : api.post("/api/saved-queries", query),
  remove: (id: string) => api.delete(`/api/saved-queries/${id}`),
};

export const previewChanges = (
  { connection, ...table }: TableRef,
  changes: Change[],
) =>
  api
    .post<string[]>(`${connectionPath(connection)}/rows/preview`, {
      ...table,
      changes,
    })
    .then((r) => r.data);

export const applyChanges = (
  { connection, ...table }: TableRef,
  changes: Change[],
) =>
  api.post(`${connectionPath(connection)}/rows/apply`, { ...table, changes });

export const createDatabase = (connection: string, name: string) =>
  api.post(`${connectionPath(connection)}/databases`, { name });

/** With force, programs that use the database are disconnected. */
export const dropDatabase = (connection: string, name: string, force: boolean) =>
  api.delete(`${connectionPath(connection)}/databases`, {
    params: { name, force },
  });
