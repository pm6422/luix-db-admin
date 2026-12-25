import {
  lazy,
  Suspense,
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
} from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import {
  Link,
  useBlocker,
  useNavigate,
  useParams,
  useSearchParams,
} from "react-router-dom";
import { toast } from "sonner";
import {
  ActionIconButton,
  Button,
  cn,
  ConfirmDialog,
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
  InlineLoading,
  Sheet,
  SheetContent,
  SheetTitle,
} from "@luixtech/ui";
import {
  AltArrowDownIcon as AltArrowDownLinear,
  CodeSquareIcon as CodeSquareLinear,
  CloseCircleIcon as CloseCircleLinear,
  HamburgerMenuIcon as HamburgerMenuLinear,
  RestartIcon as RestartLinear,
} from "@solar-icons/react/linear";
import {
  ColorDot,
  ReadOnlyBadge,
  StatusDot,
} from "@/components/connection-badge";
import { ErrorText } from "@/components/error-text";
import { ObjectTree } from "@/components/object-tree";
import { TableView } from "@/components/table-view";
import {
  connectionsApi,
  connectionsQuery,
  databaseKey,
  formOf,
  overviewQuery,
  type Connection,
  type Overview,
  type Place,
  type TableRef,
} from "@/lib/databases";
import { errorMessage } from "@/lib/api";
import { removeDraft, writeDraft } from "@/lib/drafts";
import { losesOnLeave, unsavedInTab } from "@/lib/unsaved";
import { useActiveInterval } from "@/lib/use-active-interval";

// The editor is large, and only needed for queries.
const QueryView = lazy(() => import("@/components/query-view"));

export function WorkspacePage() {
  const { key = "" } = useParams();
  const connections = useQuery(connectionsQuery);
  const overview = useQuery({
    ...overviewQuery(key),
    refetchOnWindowFocus: true,
  });
  // Keeps the status of the connection up to date.
  useActiveInterval(() => {
    if (overview.data) void overview.refetch({ cancelRefetch: false });
  }, 30_000);
  const connection = connections.data?.find((c) => c.key === key);

  if (connections.isPending) return <InlineLoading text="Loading..." />;
  if (!connection) {
    return (
      <div className="flex flex-1 flex-col items-center justify-center gap-4">
        <p className="text-sm text-muted-foreground">
          This connection does not exist.
        </p>
        <Button asChild variant="outline">
          <Link to="/">All connections</Link>
        </Button>
      </div>
    );
  }
  if (overview.isError && !overview.data) {
    return (
      <div className="mx-auto w-full max-w-2xl p-4">
        <ConnectionTitle connection={connection} connected={false} />
        <ErrorText
          error={overview.error}
          onRetry={() => void overview.refetch()}
        />
      </div>
    );
  }
  if (!overview.data) {
    return <InlineLoading text={`Connecting to ${connection.name}...`} />;
  }
  return (
    <Workspace
      key={key}
      connection={connection}
      connected={!overview.isError}
      overview={overview.data}
    />
  );
}

/** Always shows where the user is, and switches to another connection. */
function ConnectionTitle({
  connection,
  connected,
  onDisconnect,
}: {
  connection: Connection;
  connected: boolean;
  onDisconnect?: () => void;
}) {
  const { data: connections = [] } = useQuery(connectionsQuery);
  return (
    <div className="flex min-w-0 items-center gap-2">
      <DropdownMenu>
        <DropdownMenuTrigger
          aria-label={`Connection ${connection.name}, ${connected ? "connected" : "not connected"}, switch`}
          className="flex h-8 min-w-0 items-center gap-2 rounded-md px-2 hover:bg-accent/50"
        >
          <StatusDot connected={connected} />
          {connection.color && (
            <ColorDot color={connection.color} className="h-4 w-1" />
          )}
          <span className="truncate text-sm font-semibold">
            {connection.name}
          </span>
          <AltArrowDownLinear size={14} className="shrink-0" />
        </DropdownMenuTrigger>
        <DropdownMenuContent align="start" className="max-w-72">
          {connections.map((c) => (
            <DropdownMenuItem key={c.key} asChild>
              <Link to={`/c/${encodeURIComponent(c.key)}`}>
                {c.color && <ColorDot color={c.color} />}
                <span className="truncate">{c.name}</span>
              </Link>
            </DropdownMenuItem>
          ))}
          <DropdownMenuSeparator />
          {onDisconnect && (
            <DropdownMenuItem onSelect={onDisconnect}>Disconnect</DropdownMenuItem>
          )}
          <DropdownMenuItem asChild>
            <Link to="/">All connections</Link>
          </DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>
      <ReadOnlyBadge connection={connection} />
    </div>
  );
}

/** A table, or a query, which has an id and a name like "Query 1". */
interface Tab extends Omit<TableRef, "connection"> {
  query?: string;
}

const tabId = (tab: Tab) =>
  tab.query ?? JSON.stringify([tab.database, tab.schema, tab.name]);

function readTabs(storageKey: string): Tab[] {
  try {
    const tabs: unknown = JSON.parse(sessionStorage.getItem(storageKey) ?? "[]");
    return Array.isArray(tabs) ? (tabs as Tab[]) : [];
  } catch {
    return [];
  }
}

interface WorkspaceProps {
  connection: Connection;
  connected: boolean;
  overview: Overview;
}

/** The address names the visible tab, so the browser's back button works; the tabs are remembered. */
function Workspace({ connection, connected, overview }: WorkspaceProps) {
  const client = useQueryClient();
  const [params, setParams] = useSearchParams();
  const [treeOpen, setTreeOpen] = useState(false);
  const [closing, setClosing] = useState<{ tab: Tab; message: string }>();
  const storageKey = `tabs:${connection.key}`;
  const [saved, setSaved] = useState(() => readTabs(storageKey));

  const name = params.get("table");
  const query = params.get("query");
  const database = params.get("database") ?? "";
  const schema = params.get("schema") ?? "";
  const active = useMemo<Tab | null>(() => {
    if (query !== null) {
      return (
        saved.find((t) => t.query === query) ?? {
          database: "",
          schema: "",
          name: "Query",
          query,
        }
      );
    }
    return name === null ? null : { database, schema, name };
  }, [saved, name, query, database, schema]);
  const activeId = active && tabId(active);
  // The address changes a little after a tab was removed, which must not bring it back.
  const [leaving, setLeaving] = useState<string>();
  if (leaving !== undefined && leaving !== activeId) setLeaving(undefined);
  const tabs = useMemo(
    () =>
      active &&
      tabId(active) !== leaving &&
      !saved.some((t) => tabId(t) === tabId(active))
        ? [...saved, active]
        : saved,
    [saved, active, leaving],
  );
  // Tabs load when they are first shown.
  const [visited, setVisited] = useState<string[]>([]);
  if (activeId !== null && !visited.includes(activeId)) {
    setVisited([...visited, activeId]);
  }

  useEffect(() => {
    sessionStorage.setItem(storageKey, JSON.stringify(tabs));
    if (tabs !== saved) setSaved(tabs);
  }, [storageKey, tabs, saved]);

  const disconnecting = useRef(false);
  // Changing the tab keeps everything; leaving the connection or the page does not.
  const blocker = useBlocker(
    ({ currentLocation, nextLocation }) => {
      if (currentLocation.pathname === nextLocation.pathname) return false;
      const state = nextLocation.state as { disconnect?: boolean } | null;
      disconnecting.current = state?.disconnect === true;
      return losesOnLeave();
    },
  );
  useEffect(() => {
    const ask = (event: BeforeUnloadEvent) => {
      if (losesOnLeave()) event.preventDefault();
    };
    window.addEventListener("beforeunload", ask);
    return () => window.removeEventListener("beforeunload", ask);
  }, []);

  // Disconnects once the page is left, because the user may decide to stay with unsaved changes.
  const navigate = useNavigate();
  const { key } = connection;
  useEffect(
    () => () => {
      if (!disconnecting.current) return;
      connectionsApi
        .disconnect(key)
        .catch((error: unknown) => {
          toast.error(errorMessage(error, "The connection was not closed."));
        })
        .finally(() => {
          client.removeQueries({ queryKey: databaseKey(key) });
          void client.invalidateQueries({ queryKey: connectionsQuery.queryKey });
        });
    },
    [client, key],
  );
  const setDefault = async (name: string) => {
    try {
      await connectionsApi.update(key, { ...formOf(connection), database: name });
      await Promise.all([
        client.invalidateQueries({ queryKey: connectionsQuery.queryKey }),
        client.invalidateQueries({ queryKey: overviewQuery(key).queryKey }),
      ]);
    } catch (error) {
      toast.error(errorMessage(error, "That failed."));
    }
  };

  const show = useCallback(
    (tab: Tab | undefined, replace = false) => {
      setParams(
        !tab
          ? {}
          : tab.query
            ? { query: tab.query }
            : { database: tab.database, schema: tab.schema, table: tab.name },
        { replace },
      );
      setTreeOpen(false);
    },
    [setParams],
  );
  const openQuery = (place: Omit<Place, "connection">, sql = "") => {
    const numbers = tabs.map((t) => Number(/^Query (\d+)$/.exec(t.name)?.[1] ?? 0));
    const tab: Tab = {
      database: place.database,
      schema: place.schema,
      name: `Query ${Math.max(0, ...numbers) + 1}`,
      query: Date.now().toString(36),
    };
    if (sql) writeDraft(connection.key, tab.query!, sql);
    setSaved([...tabs, tab]);
    show(tab);
  };
  const close = (tab: Tab) => {
    const id = tabId(tab);
    const index = tabs.findIndex((t) => tabId(t) === id);
    const rest = tabs.filter((t) => tabId(t) !== id);
    setSaved(rest);
    setVisited(visited.filter((v) => v !== id));
    if (tab.query) removeDraft(connection.key, tab.query);
    if (activeId === id) {
      setLeaving(id);
      show(rest[Math.min(index, rest.length - 1)], true);
    }
  };
  /** Its tables are gone, and its queries move to the default database. */
  const dropped = (name: string) => {
    const rest = tabs
      .filter((t) => t.query || t.database !== name)
      .map((t) => (t.database === name ? { ...t, database: "", schema: "" } : t));
    setSaved(rest);
    setVisited(visited.filter((v) => rest.some((t) => tabId(t) === v)));
    if (active && !active.query && active.database === name) {
      setLeaving(tabId(active));
      show(rest.at(-1), true);
    }
  };
  const askToClose = (tab: Tab) => {
    const message = unsavedInTab(tabId(tab));
    if (message) setClosing({ tab, message });
    else close(tab);
  };

  const tree = (
    <ObjectTree
      connection={connection.key}
      readOnly={connection.readOnly}
      onDefault={setDefault}
      overview={overview}
      active={active?.query ? null : active}
      onOpen={show}
      onNewQuery={openQuery}
      onDropped={dropped}
    />
  );
  return (
    <div className="flex h-[calc(100svh-env(safe-area-inset-top,0px)-3.5rem)] min-w-0">
      <aside className="hidden w-64 shrink-0 flex-col border-r border-border/60 md:flex lg:w-72">
        {tree}
      </aside>
      <Sheet open={treeOpen} onOpenChange={setTreeOpen}>
        <SheetContent
          side="left"
          aria-describedby={undefined}
          className="gap-0 pt-10"
        >
          <SheetTitle className="sr-only">Tables</SheetTitle>
          {treeOpen && tree}
        </SheetContent>
      </Sheet>

      <section className="flex min-w-0 flex-1 flex-col">
        <div className="flex h-11 shrink-0 items-center gap-2 border-b border-border/60 px-2 sm:px-3">
          <ActionIconButton
            label="Tables"
            onClick={() => setTreeOpen(true)}
            className="md:hidden"
          >
            <HamburgerMenuLinear />
          </ActionIconButton>
          <ConnectionTitle
            connection={connection}
            connected={connected}
            onDisconnect={() => {
              void navigate("/", { state: { disconnect: true } });
            }}
          />
          <span className="hidden truncate text-xs text-muted-foreground sm:block">
            {overview.version}
          </span>
          <ActionIconButton
            label="Reload everything"
            onClick={() =>
              void client.invalidateQueries({
                queryKey: databaseKey(connection.key),
              })
            }
            className="ml-auto"
          >
            <RestartLinear />
          </ActionIconButton>
        </div>

        {tabs.length > 0 && (
          <div className="no-scrollbar flex shrink-0 overflow-x-auto border-b border-border/60">
            {tabs.map((tab) => {
              const isActive = tabId(tab) === activeId;
              const place = [tab.database, tab.schema, tab.name]
                .filter(Boolean)
                .join(" · ");
              return (
                <div
                  key={tabId(tab)}
                  title={place}
                  className={cn(
                    "flex h-9 max-w-56 shrink-0 items-center border-r border-border/60 text-xs",
                    isActive
                      ? "bg-accent font-semibold text-accent-foreground"
                      : "text-muted-foreground hover:text-foreground",
                  )}
                >
                  <button
                    type="button"
                    aria-current={isActive ? "page" : undefined}
                    onClick={() => show(tab)}
                    className="flex h-full min-w-0 items-center gap-1.5 pl-3"
                  >
                    {tab.query && (
                      <CodeSquareLinear size={14} className="shrink-0" />
                    )}
                    <span className="truncate">{tab.name}</span>
                  </button>
                  <button
                    type="button"
                    aria-label={`Close ${tab.name}`}
                    onClick={() => askToClose(tab)}
                    className="flex h-full items-center px-2 opacity-60 hover:opacity-100"
                  >
                    <CloseCircleLinear size={14} />
                  </button>
                </div>
              );
            })}
          </div>
        )}

        {!active && (
          <div className="flex flex-1 flex-col items-center justify-center gap-3 p-4 text-center text-sm text-muted-foreground">
            Choose a table or view, or start a query.
            <Button
              variant="outline"
              onClick={() => setTreeOpen(true)}
              className="md:hidden"
            >
              Show tables
            </Button>
          </div>
        )}
        {tabs
          .filter((tab) => visited.includes(tabId(tab)))
          .map((tab) => (
            <div
              key={tabId(tab)}
              className={cn(
                "min-h-0 flex-1 flex-col",
                tabId(tab) === activeId ? "flex" : "hidden",
              )}
            >
              {tab.query ? (
                <Suspense fallback={<InlineLoading text="Loading..." />}>
                  <QueryView
                    id={tab.query}
                    tab={tabId(tab)}
                    place={tab}
                    connection={connection}
                    overview={overview}
                    onPlace={(place) =>
                      setSaved(
                        tabs.map((t) =>
                          t.query === tab.query ? { ...t, ...place } : t,
                        ),
                      )
                    }
                    onOpenSql={(sql) => openQuery(tab, sql)}
                  />
                </Suspense>
              ) : (
                <TableView
                  tab={tabId(tab)}
                  table={{
                    connection: connection.key,
                    database: tab.database,
                    schema: tab.schema,
                    name: tab.name,
                  }}
                />
              )}
            </div>
          ))}
      </section>

      <ConfirmDialog
        open={closing !== undefined}
        onOpenChange={(open) => !open && setClosing(undefined)}
        title={`Close ${closing?.tab.name ?? ""}`}
        message={`${closing?.message ?? ""} Close it anyway?`}
        confirmText="Close"
        variant="destructive"
        onClickYes={() => {
          if (closing) close(closing.tab);
          setClosing(undefined);
        }}
      >
        <span hidden />
      </ConfirmDialog>
      <ConfirmDialog
        open={blocker.state === "blocked"}
        onOpenChange={(open) => !open && blocker.reset?.()}
        title="Leave"
        message="Unsaved changes would be lost, and running scripts cancelled. Leave anyway?"
        confirmText="Leave"
        variant="destructive"
        onClickYes={() => blocker.proceed?.()}
      >
        <span hidden />
      </ConfirmDialog>
    </div>
  );
}
