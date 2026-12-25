import { useCallback, useEffect, useMemo, useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Link, useParams, useSearchParams } from "react-router-dom";
import {
  ActionIconButton,
  Button,
  cn,
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
  InlineLoading,
  Sheet,
  SheetContent,
  SheetTitle,
} from "@luixtech/ui";
import {
  AltArrowDownIcon as AltArrowDownLinear,
  CloseCircleIcon as CloseCircleLinear,
  HamburgerMenuIcon as HamburgerMenuLinear,
  RestartIcon as RestartLinear,
} from "@solar-icons/react/linear";
import { ColorDot, ReadOnlyBadge } from "@/components/connection-badge";
import { ErrorText } from "@/components/error-text";
import { ObjectTree } from "@/components/object-tree";
import { TableView } from "@/components/table-view";
import {
  connectionsQuery,
  databaseKey,
  overviewQuery,
  type Connection,
  type Overview,
  type TableRef,
} from "@/lib/databases";

export function WorkspacePage() {
  const { key = "" } = useParams();
  const connections = useQuery(connectionsQuery);
  const overview = useQuery(overviewQuery(key));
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
  if (overview.isError) {
    return (
      <div className="mx-auto w-full max-w-2xl p-4">
        <ConnectionTitle connection={connection} />
        <ErrorText
          error={overview.error}
          onRetry={() => void overview.refetch()}
        />
      </div>
    );
  }
  if (overview.isPending) {
    return <InlineLoading text={`Connecting to ${connection.name}...`} />;
  }
  return (
    <Workspace key={key} connection={connection} overview={overview.data} />
  );
}

/** Always shows where the user is, and switches to another connection. */
function ConnectionTitle({ connection }: { connection: Connection }) {
  const { data: connections = [] } = useQuery(connectionsQuery);
  return (
    <div className="flex min-w-0 items-center gap-2">
      <DropdownMenu>
        <DropdownMenuTrigger
          aria-label={`Connection ${connection.name}, switch`}
          className="flex h-8 min-w-0 items-center gap-2 rounded-md px-2 hover:bg-accent/50"
        >
          <ColorDot color={connection.color} />
          <span className="truncate text-sm font-semibold">
            {connection.name}
          </span>
          <AltArrowDownLinear size={14} className="shrink-0" />
        </DropdownMenuTrigger>
        <DropdownMenuContent align="start" className="max-w-72">
          {connections.map((c) => (
            <DropdownMenuItem key={c.key} asChild>
              <Link to={`/c/${encodeURIComponent(c.key)}`}>
                <ColorDot color={c.color} />
                <span className="truncate">{c.name}</span>
              </Link>
            </DropdownMenuItem>
          ))}
        </DropdownMenuContent>
      </DropdownMenu>
      <ReadOnlyBadge connection={connection} />
    </div>
  );
}

type Tab = Omit<TableRef, "connection">;

const sameTab = (a: Tab, b: Tab) =>
  a.database === b.database && a.schema === b.schema && a.name === b.name;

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
  overview: Overview;
}

/** The address names the visible table, so the browser's back button works; the tabs are remembered. */
function Workspace({ connection, overview }: WorkspaceProps) {
  const client = useQueryClient();
  const [params, setParams] = useSearchParams();
  const [treeOpen, setTreeOpen] = useState(false);
  const storageKey = `tabs:${connection.key}`;
  const [saved, setSaved] = useState(() => readTabs(storageKey));

  const name = params.get("table");
  const database = params.get("database") ?? "";
  const schema = params.get("schema") ?? "";
  const active = useMemo<Tab | null>(
    () => (name === null ? null : { database, schema, name }),
    [name, database, schema],
  );
  const tabs = useMemo(
    () =>
      active && !saved.some((t) => sameTab(t, active))
        ? [...saved, active]
        : saved,
    [saved, active],
  );
  // Tabs load when they are first shown.
  const [visited, setVisited] = useState<Tab[]>([]);
  if (active && !visited.some((t) => sameTab(t, active))) {
    setVisited([...visited, active]);
  }

  useEffect(() => {
    sessionStorage.setItem(storageKey, JSON.stringify(tabs));
    if (tabs !== saved) setSaved(tabs);
  }, [storageKey, tabs, saved]);

  const show = useCallback(
    (tab: Tab | undefined, replace = false) => {
      setParams(
        tab
          ? { database: tab.database, schema: tab.schema, table: tab.name }
          : {},
        { replace },
      );
      setTreeOpen(false);
    },
    [setParams],
  );
  const close = (tab: Tab) => {
    const index = tabs.findIndex((t) => sameTab(t, tab));
    const rest = tabs.filter((t) => !sameTab(t, tab));
    setSaved(rest);
    setVisited(visited.filter((t) => !sameTab(t, tab)));
    if (active && sameTab(active, tab)) {
      show(rest[Math.min(index, rest.length - 1)], true);
    }
  };

  const tree = (
    <ObjectTree
      connection={connection.key}
      overview={overview}
      active={active}
      onOpen={show}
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
          <ConnectionTitle connection={connection} />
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
              const isActive = active !== null && sameTab(tab, active);
              const place = [tab.database, tab.schema, tab.name]
                .filter(Boolean)
                .join(" · ");
              return (
                <div
                  key={place}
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
                    className="h-full min-w-0 truncate pl-3"
                  >
                    {tab.name}
                  </button>
                  <button
                    type="button"
                    aria-label={`Close ${tab.name}`}
                    onClick={() => close(tab)}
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
            Choose a table or view.
            <Button
              variant="outline"
              onClick={() => setTreeOpen(true)}
              className="md:hidden"
            >
              Show tables
            </Button>
          </div>
        )}
        {visited.map((tab) => (
          <div
            key={JSON.stringify([tab.database, tab.schema, tab.name])}
            className={cn(
              "min-h-0 flex-1 flex-col",
              active && sameTab(tab, active) ? "flex" : "hidden",
            )}
          >
            <TableView table={{ connection: connection.key, ...tab }} />
          </div>
        ))}
      </section>
    </div>
  );
}
