import { useMemo, useState } from "react";
import { ActionIconButton, cn } from "@luixtech/ui";
import { DownloadMinimalisticIcon as DownloadLinear } from "@solar-icons/react/linear";
import { CellDialog, type OpenCell } from "@/components/cell-dialog";
import { DataGrid } from "@/components/data-grid";
import { ExportDialog } from "@/components/export-dialog";
import type { Place } from "@/lib/databases";
import type {
  Ended,
  ResultSet,
  StatementError,
  StatementResult,
} from "@/lib/queries";

/** Above this number, statements without anything to show are only counted. */
const MAX_LISTED = 100;
const number = new Intl.NumberFormat("en");

export const countRows = (n: number) =>
  `${number.format(n)} ${n === 1 ? "row" : "rows"}`;

export interface Execution {
  /** Where it ran. */
  place: Place;
  running: boolean;
  /** Number of statements. */
  total: number;
  results: StatementResult[];
  end?: Ended;
  /** Why it did not run, or stopped without an answer. */
  error?: string;
}

const isQuiet = (r: StatementResult) =>
  !r.error && !r.sets?.length && !r.notices?.length;

export function QueryResults({ execution }: { execution: Execution }) {
  const { place, running, total, results, end, error } = execution;
  const [exporting, setExporting] = useState<string>();
  const [open, setOpen] = useState<OpenCell | null>(null);
  const quiet = results.length > MAX_LISTED ? results.filter(isQuiet).length : 0;
  const listed = quiet ? results.filter((r) => !isQuiet(r)) : results;
  const sets = listed.reduce((n, r) => n + (r.sets?.length ?? 0), 0);
  return (
    <div className="flex min-h-0 flex-1 flex-col overflow-y-auto">
      {quiet > 0 && (
        <p className="px-3 py-2 text-xs text-emerald-500">
          {number.format(quiet)} statements without a result succeeded
        </p>
      )}
      {listed.map((result) => (
        <section
          key={result.index}
          aria-label={`Statement ${result.index + 1}`}
          className={cn(
            "flex shrink-0 flex-col border-b border-border/60",
            sets === 1 && result.sets?.length && "min-h-60 flex-1",
          )}
        >
          <div className="flex items-center gap-3 px-3 py-1.5 text-xs">
            <code
              title={result.sql}
              className="min-w-0 flex-1 truncate font-mono text-muted-foreground"
            >
              {result.sql.replace(/\s+/g, " ")}
            </code>
            <span className="shrink-0 text-muted-foreground tabular-nums">
              {typeof result.affected === "number" &&
                `${countRows(result.affected)} affected · `}
              {number.format(result.durationMs)} ms
            </span>
            {/* It runs again for the file, so only what reads. */}
            {result.sets?.length === 1 && typeof result.affected !== "number" && (
              <ActionIconButton
                label="Export result"
                disabled={running}
                onClick={() => setExporting(result.sql)}
              >
                <DownloadLinear />
              </ActionIconButton>
            )}
          </div>
          {result.notices?.map((notice, i) => (
            <p
              key={i}
              className="px-3 pb-1.5 text-xs whitespace-pre-wrap text-amber-500"
            >
              {notice}
            </p>
          ))}
          {result.sets?.map((set, i) => (
            <SetView key={i} set={set} fill={sets === 1} onOpen={setOpen} />
          ))}
          {result.error && <Failure error={result.error} />}
        </section>
      ))}
      <div role="status" className="space-y-1 px-3 py-2 text-xs">
        {running && (
          <p className="text-muted-foreground">
            Running statement {number.format(Math.min(results.length + 1, total || 1))}{" "}
            of {number.format(total || 1)}...
          </p>
        )}
        {error && <p className="whitespace-pre-wrap text-rose-500">{error}</p>}
        {end && end.notRun > 0 && (
          <p className="text-amber-500">
            {number.format(end.notRun)} more{" "}
            {end.notRun === 1 ? "statement was" : "statements were"} not run.
          </p>
        )}
        {end?.rolledBack && (
          <p className="text-amber-500">
            The transaction was still open at the end, so it was rolled back. Run
            COMMIT in the same script to keep its changes.
          </p>
        )}
      </div>
      {exporting !== undefined && (
        <ExportDialog
          source={{ place, sql: exporting }}
          onClose={() => setExporting(undefined)}
        />
      )}
      {open && <CellDialog open={open} onClose={() => setOpen(null)} />}
    </div>
  );
}

function Failure({ error }: { error: StatementError }) {
  return (
    <div
      role="alert"
      className="space-y-1 px-3 pb-2 text-sm break-words whitespace-pre-wrap text-rose-500"
    >
      <p>
        {error.message}
        <span className="text-xs text-muted-foreground">
          {error.line ? ` · line ${error.line}` : ""}
          {error.code ? ` · ${error.code}` : ""}
        </span>
      </p>
      {error.detail && <p className="text-xs">{error.detail}</p>}
      {error.hint && <p className="text-xs">Hint: {error.hint}</p>}
    </div>
  );
}

interface SetViewProps {
  set: ResultSet;
  fill: boolean;
  onOpen: (cell: OpenCell) => void;
}

function SetView({ set, fill, onOpen }: SetViewProps) {
  const rows = useMemo(() => set.rows.map((cells) => ({ cells })), [set]);
  return (
    <>
      <DataGrid
        columns={set.columns}
        rows={rows}
        resetKey={set}
        onOpen={(row, column) =>
          onOpen({
            column: set.columns[column],
            cell: set.rows[row][column],
            rowKey: null,
          })
        }
        className={fill ? undefined : "max-h-80"}
      />
      <p className="shrink-0 px-3 py-1 text-xs text-muted-foreground tabular-nums">
        {set.truncated
          ? `The first ${number.format(set.rows.length)} rows. There are more.`
          : countRows(set.rows.length)}
      </p>
    </>
  );
}
