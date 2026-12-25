/** The text of query tabs. It survives a reload, and ends with the browser tab like the list of tabs. */
const key = (connection: string, query: string) => `sql:${connection}:${query}`;

export const readDraft = (connection: string, query: string) =>
  sessionStorage.getItem(key(connection, query)) ?? "";

export function writeDraft(connection: string, query: string, sql: string) {
  try {
    sessionStorage.setItem(key(connection, query), sql);
  } catch {
    // Too large to be kept. The editor still has it.
    sessionStorage.removeItem(key(connection, query));
  }
}

export const removeDraft = (connection: string, query: string) =>
  sessionStorage.removeItem(key(connection, query));
