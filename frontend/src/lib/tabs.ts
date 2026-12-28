import { queryOptions } from "@tanstack/react-query";
import { http } from "@/lib/api";
import { connectionPath, type TableRef } from "@/lib/databases";

/** A table, or a query, which has an id and a name like "Query 1". */
export interface Tab extends Omit<TableRef, "connection"> {
  query?: string;
}

interface Text {
  sql: string;
  /** It would be lost with the tab: it is neither in the history nor a saved query. */
  unsaved: boolean;
}

type StoredTab = Tab & Partial<Text>;

const DELAY_MS = 1000;
/** Browsers finish larger requests only while the page is open. */
const KEEPALIVE_BYTES = 60_000;

/** Requests that a page opened next must wait for. */
const saving = new Map<string, Promise<void>>();

/** What the server did not take. It ends with the browser tab. */
const unsentKey = (user: string, connection: string) =>
  `tabs:${user}:${connection}`;

/**
 * The open tabs of a user, with the text of the queries. The server keeps them, for every browser.
 * Without the SQL in the state of the page, typing does not draw everything again.
 */
export class TabStorage {
  private tabs: Tab[];
  private readonly texts = new Map<string, Text>();
  private stored: string | undefined;
  private timer: number | undefined;
  private readonly url: string;
  private readonly key: string;
  private readonly connection: string;
  private readonly onError: () => void;

  constructor(
    user: string,
    connection: string,
    loaded: StoredTab[],
    onError: () => void,
  ) {
    this.connection = connection;
    this.onError = onError;
    this.url = `/api${connectionPath(connection)}/tabs`;
    this.key = unsentKey(user, connection);
    this.tabs = this.split(loaded);
    this.stored = this.serialize();
    const unsent = sessionStorage.getItem(this.key);
    if (unsent !== null) {
      // Also when the server has it by now, so that saving removes it here.
      this.stored = undefined;
      this.texts.clear();
      this.tabs = this.split(JSON.parse(unsent) as StoredTab[]);
    }
  }

  getTabs = () => this.tabs;

  setTabs(tabs: Tab[]) {
    this.tabs = tabs;
    this.schedule();
  }

  getText = (query: string): Text =>
    this.texts.get(query) ?? { sql: "", unsaved: false };

  setText(query: string, text: Text) {
    this.texts.set(query, text);
    this.schedule();
  }

  removeText(query: string) {
    this.texts.delete(query);
  }

  /** Saves now what has changed. */
  flush = () => {
    window.clearTimeout(this.timer);
    const body = this.serialize();
    if (body === this.stored) return;
    this.stored = body;
    const request: Promise<void> = fetch(this.url, {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body,
      keepalive: new Blob([body]).size < KEEPALIVE_BYTES,
    })
      .then((response) => {
        if (!response.ok) throw new Error(response.statusText);
        sessionStorage.removeItem(this.key);
      })
      .catch(() => {
        // A later request has the newer tabs.
        if (this.stored !== body) return;
        this.stored = undefined;
        try {
          sessionStorage.setItem(this.key, body);
        } catch {
          sessionStorage.removeItem(this.key); // too large
        }
        this.onError();
      })
      .finally(() => {
        if (saving.get(this.connection) === request) {
          saving.delete(this.connection);
        }
      });
    saving.set(this.connection, request);
  };

  private schedule() {
    window.clearTimeout(this.timer);
    this.timer = window.setTimeout(this.flush, DELAY_MS);
  }

  private split(stored: StoredTab[]) {
    return stored.map(({ sql = "", unsaved = false, ...tab }) => {
      if (tab.query) this.texts.set(tab.query, { sql, unsaved });
      return tab;
    });
  }

  private serialize() {
    return JSON.stringify(
      this.tabs.map(({ database, schema, name, query }) =>
        query
          ? { database, schema, name, query, ...this.getText(query) }
          : { database, schema, name },
      ),
    );
  }
}

/** Only read when a connection is opened; from then on the page knows better. */
export const tabsQuery = (connection: string) =>
  queryOptions({
    queryKey: ["tabs", connection],
    queryFn: async () => {
      await saving.get(connection);
      const { data } = await http.get<StoredTab[]>(
        `${connectionPath(connection)}/tabs`,
      );
      return data;
    },
    staleTime: 0,
    gcTime: 0,
    refetchOnWindowFocus: false,
    refetchOnReconnect: false,
  });
