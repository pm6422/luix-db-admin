import { useCallback, useEffect, useRef, useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import {
  ActionIconButton,
  BaseDialog,
  Button,
  Dialog,
} from "@luixtech/ui";
import {
  BookmarkIcon as BookmarkLinear,
  DisketteIcon as DisketteLinear,
  HistoryIcon as HistoryLinear,
  PlayIcon as PlayLinear,
  StopIcon as StopLinear,
} from "@solar-icons/react/linear";
import { HistoryDialog } from "@/components/history-dialog";
import { Picker } from "@/components/object-tree";
import { QueryResults, type Execution } from "@/components/query-results";
import {
  SavedQueriesDialog,
  SaveQueryDialog,
} from "@/components/saved-queries-dialog";
import { SqlEditor, type SqlEditorHandle } from "@/components/sql-editor";
import {
  databaseKey,
  schemasQuery,
  type Connection,
  type Overview,
  type Place,
} from "@/lib/databases";
import { RUN_KEY } from "@/lib/platform";
import {
  cancelExecution,
  completionQuery,
  execute,
  ExecuteError,
  type Danger,
} from "@/lib/queries";
import type { TabStorage } from "@/lib/tabs";
import { useUnsaved } from "@/lib/unsaved";

type Location = Omit<Place, "connection">;

interface QueryViewProps {
  id: string;
  /** Names the tab for unsaved changes. */
  tab: string;
  place: Location;
  connection: Connection;
  overview: Overview;
  /** Remembers the text. */
  storage: TabStorage;
  onPlace: (place: Location) => void;
  onOpenSql: (sql: string) => void;
}

export default function QueryView({
  id,
  tab,
  place,
  connection,
  overview,
  storage,
  onPlace,
  onOpenSql,
}: QueryViewProps) {
  const client = useQueryClient();
  const editor = useRef<SqlEditorHandle>(null);
  const [initial] = useState(() => storage.getText(id));
  const [text, setText] = useState(initial.sql);
  // What is in the history, saved, or was opened from there.
  const [kept, setKept] = useState(initial.unsaved ? "" : initial.sql);
  const [execution, setExecution] = useState<Execution>();
  const [confirm, setConfirm] = useState<Danger[]>();
  const [dialog, setDialog] = useState<"history" | "saved" | "save" | null>(null);
  const running = useRef<{ controller: AbortController; id?: string }>(null);

  const database = overview.databases
    ? place.database || overview.database || overview.databaseList[0] || ""
    : "";
  const schemas = useQuery({
    ...schemasQuery(connection.key, database),
    enabled: overview.schemas,
  });
  const schema = overview.schemas
    ? place.schema ||
      (schemas.data?.includes("public") ? "public" : (schemas.data?.[0] ?? ""))
    : "";
  const at: Place = { connection: connection.key, database, schema };
  const completion = useQuery({
    ...completionQuery(at),
    enabled: !overview.schemas || schema !== "",
  });

  const isRunning = execution?.running ?? false;
  const unsaved = text.trim() !== "" && text !== kept;
  useEffect(
    () => storage.setText(id, { sql: text, unsaved }),
    [storage, id, text, unsaved],
  );
  useUnsaved(
    tab,
    isRunning
      ? "A script is still running and would be cancelled."
      : unsaved
        ? "The text of this query is not saved."
        : null,
    isRunning, // the text stays when the page is left
  );
  // Closing the tab cancels.
  useEffect(() => () => running.current?.controller.abort(), []);

  const run = async (confirmed = false) => {
    const source = editor.current?.read();
    if (!source || running.current) return;
    const controller = new AbortController();
    const current: { controller: AbortController; id?: string } = { controller };
    running.current = current;
    setConfirm(undefined);

    // Thousands of short statements must not draw the page thousands of times.
    const state: Execution = { place: at, running: true, total: 0, results: [] };
    let frame = 0;
    const show = () => {
      frame = 0;
      setExecution({ ...state, results: [...state.results] });
    };
    show();
    const shift = source.line - 1;
    try {
      await execute(at, source.sql, confirmed, controller.signal, (event) => {
        if (event.type === "start") {
          current.id = event.id;
          state.total = event.statements;
        } else if (event.type === "result") {
          if (event.error?.line) event.error.line += shift;
          state.results.push(event);
        } else {
          state.end = event;
        }
        frame ||= window.setTimeout(show, 50);
      });
      setKept(text);
    } catch (error) {
      if (!(error instanceof ExecuteError)) throw error;
      if (error.dangers) setConfirm(error.dangers);
      else state.error = error.message;
      if (error.status === 401) {
        void client.invalidateQueries({ queryKey: ["account", "current"] });
      }
    } finally {
      window.clearTimeout(frame);
      running.current = null;
      state.running = false;
      if (state.results.length || state.error || state.end) show();
      else setExecution(undefined);
    }
    if (state.results.some((r) => /^\W*(create|drop|alter|rename)\b/i.test(r.sql))) {
      for (const kind of ["overview", "schemas", "objects", "table", "completion"]) {
        void client.invalidateQueries({
          queryKey: [...databaseKey(connection.key), kind],
        });
      }
    }
  };
  const cancel = () => {
    const current = running.current;
    if (!current?.id) return current?.controller.abort();
    // It may have finished in the meantime.
    cancelExecution(current.id).catch(() => undefined);
  };
  const open = useCallback(
    (sql: string) => {
      setDialog(null);
      if (text.trim()) return onOpenSql(sql);
      editor.current?.replace(sql);
      setKept(sql);
    },
    [text, onOpenSql],
  );

  return (
    <>
      <div className="flex shrink-0 flex-wrap items-center gap-1.5 p-2 text-xs sm:px-3">
        {isRunning ? (
          <Button size="sm" variant="outline" onClick={cancel}>
            <StopLinear size={16} />
            Cancel
          </Button>
        ) : (
          <Button
            size="sm"
            title={`Runs the selected text, or everything (${RUN_KEY})`}
            disabled={!text.trim()}
            onClick={() => void run()}
          >
            <PlayLinear size={16} />
            Run
          </Button>
        )}
        {(overview.databases || overview.schemas) && (
          // A row of their own on phones
          <div className="flex min-w-0 gap-1.5 max-md:order-last max-md:basis-full md:flex-1">
            {overview.databases && (
              <div className="min-w-0 flex-1 md:max-w-80 md:flex-initial">
                <Picker
                  label="Database"
                  value={database}
                  options={overview.databaseList}
                  onChange={(value) => onPlace({ database: value, schema: "" })}
                />
              </div>
            )}
            {overview.schemas && schemas.data && (
              <div className="min-w-0 flex-1 md:max-w-80 md:flex-initial">
                <Picker
                  label="Schema"
                  value={schema}
                  options={schemas.data}
                  onChange={(value) => onPlace({ database, schema: value })}
                />
              </div>
            )}
          </div>
        )}
        <div className="ml-auto flex items-center gap-1.5">
          <ActionIconButton
            label="Save query"
            disabled={!text.trim()}
            onClick={() => setDialog("save")}
          >
            <DisketteLinear />
          </ActionIconButton>
          <ActionIconButton
            label="Saved queries"
            onClick={() => setDialog("saved")}
          >
            <BookmarkLinear />
          </ActionIconButton>
          <ActionIconButton label="History" onClick={() => setDialog("history")}>
            <HistoryLinear />
          </ActionIconButton>
        </div>
      </div>
      <div className="h-[35%] min-h-28 shrink-0 resize-y overflow-hidden border-y border-border/60">
        <SqlEditor
          handle={editor}
          engine={connection.engine}
          schema={completion.data}
          initial={initial.sql}
          onChange={setText}
          onRun={() => void run()}
        />
      </div>
      {execution ? (
        <QueryResults execution={execution} />
      ) : (
        <p className="p-4 text-center text-xs text-muted-foreground">
          <span className="pointer-coarse:hidden">
            {RUN_KEY} runs the selected text, or everything.
          </span>
          <span className="hidden pointer-coarse:inline">
            Runs the selected text, or everything.
          </span>
        </p>
      )}

      {confirm && (
        <Dialog open onOpenChange={(isOpen) => !isOpen && setConfirm(undefined)}>
          <BaseDialog
            title={`Run on ${connection.name}${database ? ` · ${database}` : ""}?`}
            description="This cannot be undone, unless a transaction is rolled back."
            closeOnOutsideClick={false}
            footer={
              <>
                <Button
                  variant="ghost"
                  autoFocus
                  onClick={() => setConfirm(undefined)}
                >
                  Cancel
                </Button>
                <Button variant="destructive" onClick={() => void run(true)}>
                  Run
                </Button>
              </>
            }
          >
            <ul className="space-y-2 text-xs">
              {confirm.slice(0, 50).map((danger, i) => (
                <li key={i} className="rounded-lg border border-border/60 p-2">
                  <span className="font-semibold text-rose-500">
                    {danger.reason}
                  </span>
                  <span className="text-muted-foreground">
                    {" "}
                    · line{" "}
                    {danger.line + (editor.current?.read().line ?? 1) - 1}
                  </span>
                  <code className="mt-1 block font-mono break-all whitespace-pre-wrap">
                    {danger.sql}
                  </code>
                </li>
              ))}
              {confirm.length > 50 && <li>and {confirm.length - 50} more</li>}
            </ul>
          </BaseDialog>
        </Dialog>
      )}
      {dialog === "history" && (
        <HistoryDialog
          connection={connection.key}
          onOpen={open}
          onClose={() => setDialog(null)}
        />
      )}
      {dialog === "saved" && (
        <SavedQueriesDialog onOpen={open} onClose={() => setDialog(null)} />
      )}
      {dialog === "save" && (
        <SaveQueryDialog
          engine={connection.engine}
          sql={text}
          onSaved={() => setKept(text)}
          onClose={() => setDialog(null)}
        />
      )}
    </>
  );
}
