import type { Cell, Row, RowSet } from "@/lib/databases";

/** NULL, text, or bytes. */
export type Value = null | string | { hex: string };

export interface Edit {
  /** The complete value that the user saw. */
  old: Value;
  value: Value;
}

/** Values by column name. */
export type NewRow = Record<string, Value>;

export interface Change {
  kind: "insert" | "update" | "delete";
  key?: string[];
  old?: Record<string, Value>;
  values?: Record<string, Value>;
}

/** Changes that are not saved yet. Rows are named by their position in `base`. */
export interface Staged {
  /** The rows as they were when the first change was made. */
  base: RowSet;
  edits: Record<number, Record<string, Edit>>;
  deleted: number[];
  added: NewRow[];
}

export const sameValue = (a: Value | undefined, b: Value | undefined) =>
  a === b ||
  (typeof a === "object" &&
    typeof b === "object" &&
    a !== null &&
    b !== null &&
    a.hex === b.hex);

export function toCell(value: Value): Cell {
  return value === null || typeof value === "string"
    ? value
    : { kind: "binary", size: value.hex.length / 2, hex: value.hex };
}

export const isEmpty = (staged: Staged) =>
  staged.added.length === 0 &&
  staged.deleted.length === 0 &&
  Object.keys(staged.edits).length === 0;

/** Deletes come first, so that a new row can take over a unique value. */
export function toChanges({ base, edits, deleted, added }: Staged): Change[] {
  const updates = Object.entries(edits).filter(
    ([index]) => !deleted.includes(Number(index)),
  );
  const pick = (row: Record<string, Edit>, field: "old" | "value") =>
    Object.fromEntries(Object.entries(row).map(([k, v]) => [k, v[field]]));
  return [
    ...deleted.map((index): Change => ({
      kind: "delete",
      key: base.rows[index].key ?? [],
      old: seen(base, base.rows[index]),
    })),
    ...updates.map(([index, row]): Change => ({
      kind: "update",
      key: base.rows[Number(index)].key ?? [],
      old: pick(row, "old"),
      values: pick(row, "value"),
    })),
    ...added.map((values): Change => ({ kind: "insert", values })),
  ];
}

/** The values that were completely visible. */
function seen({ columns }: RowSet, row: Row): Record<string, Value> {
  const out: Record<string, Value> = {};
  row.cells.forEach((cell, i) => {
    if (!columns[i].readOnly && (cell === null || typeof cell === "string")) {
      out[columns[i].name] = cell;
    }
  });
  return out;
}
