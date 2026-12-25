import { useMemo, useState } from "react";
import {
  keepPreviousData,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";
import {
  ActionIconButton,
  Button,
  InlineLoading,
  Select,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@luixtech/ui";
import {
  AddCircleIcon as AddCircleLinear,
  AltArrowLeftIcon as AltArrowLeftLinear,
  AltArrowRightIcon as AltArrowRightLinear,
  DownloadMinimalisticIcon as DownloadLinear,
  FilterIcon as FilterLinear,
  RestartIcon as RestartLinear,
} from "@solar-icons/react/linear";
import { toast } from "sonner";
import { CellDialog, type OpenCell } from "@/components/cell-dialog";
import { ChangesDialog } from "@/components/changes-dialog";
import { DataGrid, type GridRow } from "@/components/data-grid";
import { ErrorText } from "@/components/error-text";
import { ExportDialog } from "@/components/export-dialog";
import { FilterBar } from "@/components/filter-bar";
import { SelectList } from "@/components/select-list";
import { errorMessage } from "@/lib/api";
import {
  isEmpty,
  sameValue,
  toCell,
  toChanges,
  type Staged,
  type Value,
} from "@/lib/changes";
import {
  connectionsQuery,
  countQuery,
  databaseKey,
  objectsQuery,
  rowsQuery,
  type Column,
  type Filter,
  type Sort,
  type RowSet,
  type TableRef,
} from "@/lib/databases";
import { useUnsaved } from "@/lib/unsaved";

const PAGE_SIZES = [50, 100, 500];
const number = new Intl.NumberFormat("en");
const rowsText = (n: number) => `${number.format(n)} ${n === 1 ? "row" : "rows"}`;

interface DataViewProps {
  table: TableRef;
  /** Names the tab for unsaved changes. */
  tab: string;
}

export function DataView({ table, tab }: DataViewProps) {
  const client = useQueryClient();
  const { data: connections } = useQuery(connectionsQuery);
  const writable =
    connections?.find((c) => c.key === table.connection)?.readOnly === false;
  const [filters, setFilters] = useState<Filter[]>([]);
  const [filtering, setFiltering] = useState(false);
  const [sort, setSort] = useState<Sort[]>([]);
  const [size, setSize] = useState(100);
  const [page, setPage] = useState(0);
  const rows = useQuery({
    ...rowsQuery(table, { filters, sort, limit: size, offset: page * size }),
    placeholderData: keepPreviousData,
  });
  // Only on demand, because it reads the whole table.
  const [counting, setCounting] = useState(false);
  const count = useQuery({ ...countQuery(table, filters), enabled: counting });

  const changeQuery = (change: () => void) => {
    change();
    setPage(0);
  };
  const toggleSort = (column: string) =>
    changeQuery(() =>
      setSort((current) => {
        if (current[0]?.column !== column) return [{ column, desc: false }];
        return current[0].desc ? [] : [{ column, desc: true }];
      }),
    );

  // Kept after a failed query, so a wrong filter can be corrected.
  const [columns, setColumns] = useState<Column[]>();
  if (rows.data && rows.data.columns !== columns) setColumns(rows.data.columns);

  const [staged, setStaged] = useState<Staged | null>(null);
  const [open, setOpen] = useState<OpenCell | null>(null);
  const [reviewing, setReviewing] = useState(false);
  const [exporting, setExporting] = useState(false);
  const { data: objects } = useQuery(objectsQuery(table));
  const object = objects?.find((o) => o.name === table.name);
  // Rows stay as they are while there are changes, because these belong to positions.
  const data = staged?.base ?? rows.data;
  const pending = useMemo(() => (staged ? toChanges(staged) : []), [staged]);
  const locked = staged !== null;
  const change = (update: (current: Staged) => Staged) =>
    setStaged((current) => {
      const base = current?.base ?? rows.data;
      if (!base) return current;
      const next = update(current ?? { base, edits: {}, deleted: [], added: [] });
      return isEmpty(next) ? null : next;
    });
  useUnsaved(tab, locked ? "The changes to rows are not saved." : null, true);

  const gridRows = useMemo(() => (data ? shownRows(data, staged) : []), [data, staged]);
  const openCell = (row: number, index: number) => {
    if (!data) return;
    const column = data.columns[index];
    const position = row - data.rows.length;
    const isNew = position >= 0;
    const canEdit =
      writable &&
      !column.readOnly &&
      (isNew ? data.insertable : !data.editProblem) &&
      gridRows[row].state !== "deleted";
    setOpen({
      column,
      cell: gridRows[row].cells[index],
      // An edited value is complete already.
      rowKey: gridRows[row].changed?.has(index) || isNew ? null : data.rows[row].key,
      edit: canEdit
        ? {
            nullable: column.nullable,
            canOmit: isNew,
            onChange: (value, shown) =>
              change((current) =>
                isNew
                  ? setAdded(current, position, column.name, value)
                  : setEdit(current, row, column.name, value, shown),
              ),
          }
        : undefined,
    });
  };
  const toggleRow = (row: number) =>
    change((current) => {
      const position = row - current.base.rows.length;
      if (position >= 0) {
        return {
          ...current,
          added: current.added.filter((_, i) => i !== position),
        };
      }
      return {
        ...current,
        deleted: current.deleted.includes(row)
          ? current.deleted.filter((r) => r !== row)
          : [...current.deleted, row],
      };
    });
  const saved = () => {
    toast.success(
      `Saved ${pending.length} ${pending.length === 1 ? "change" : "changes"}`,
    );
    setReviewing(false);
    setStaged(null);
    setCounting(false);
    for (const kind of ["rows", "count", "cell"]) {
      void client.invalidateQueries({
        queryKey: [...databaseKey(table.connection), kind],
      });
    }
  };

  return (
    <>
      <div className="flex shrink-0 flex-wrap items-center gap-1.5 p-2 text-xs sm:px-3">
        <ActionIconButton
          label="Filter"
          aria-expanded={filtering}
          disabled={!columns || locked}
          onClick={() => setFiltering(!filtering)}
          className={filters.length ? "text-blue-500" : undefined}
        >
          <FilterLinear />
        </ActionIconButton>
        <ActionIconButton
          label="Reload"
          disabled={locked}
          onClick={() => {
            setCounting(false);
            void rows.refetch();
          }}
        >
          <RestartLinear className={rows.isFetching ? "animate-spin" : ""} />
        </ActionIconButton>
        {writable && data?.insertable && (
          <ActionIconButton
            label="Add row"
            onClick={() =>
              change((current) => ({ ...current, added: [...current.added, {}] }))
            }
          >
            <AddCircleLinear />
          </ActionIconButton>
        )}
        <ActionIconButton
          label="Export"
          disabled={!columns || locked}
          onClick={() => setExporting(true)}
        >
          <DownloadLinear />
        </ActionIconButton>
        <Total
          estimate={filters.length ? null : object?.estimatedRows}
          count={counting ? count.data : undefined}
          counting={count.isFetching}
          error={counting ? count.error : null}
          onCount={() => (counting ? void count.refetch() : setCounting(true))}
        />
        <div className="ml-auto flex items-center gap-1.5">
          <span className="text-muted-foreground tabular-nums">
            {data?.rows.length
              ? `${number.format(page * size + 1)}–${number.format(page * size + data.rows.length)}`
              : "0"}
          </span>
          <ActionIconButton
            label="Previous page"
            disabled={page === 0 || locked}
            onClick={() => setPage(page - 1)}
          >
            <AltArrowLeftLinear />
          </ActionIconButton>
          <ActionIconButton
            label="Next page"
            disabled={!rows.data?.hasMore || rows.isPlaceholderData || locked}
            onClick={() => setPage(page + 1)}
          >
            <AltArrowRightLinear />
          </ActionIconButton>
          <Select
            value={String(size)}
            disabled={locked}
            onValueChange={(value) => changeQuery(() => setSize(Number(value)))}
          >
            <SelectTrigger
              aria-label="Rows per page"
              size="sm"
              className="text-xs max-md:hidden"
            >
              <SelectValue />
            </SelectTrigger>
            <SelectList>
              {PAGE_SIZES.map((option) => (
                <SelectItem key={option} value={String(option)}>
                  {option}
                </SelectItem>
              ))}
            </SelectList>
          </Select>
        </div>
      </div>
      {locked && (
        <div
          role="status"
          className="flex shrink-0 flex-wrap items-center gap-2 border-t border-border/60 bg-amber-500/10 px-2 py-1.5 text-xs sm:px-3"
        >
          <span className="mr-auto">
            {pending.length} unsaved {pending.length === 1 ? "change" : "changes"}
          </span>
          <Button size="sm" variant="ghost" onClick={() => setStaged(null)}>
            Discard
          </Button>
          <Button
            size="sm"
            aria-label="Review and Save"
            onClick={() => setReviewing(true)}
          >
            Review<span className="max-sm:hidden"> and Save</span>
          </Button>
        </div>
      )}
      {filtering && columns && !locked && (
        <FilterBar
          columns={columns}
          filters={filters}
          onApply={(next) => {
            setCounting(false);
            changeQuery(() => setFilters(next));
          }}
        />
      )}
      {writable && data?.insertable && data.editProblem && (
        <p className="shrink-0 px-3 pb-2 text-xs text-muted-foreground">
          {data.editProblem}
        </p>
      )}
      {rows.data && !rows.data.ordered && page + Number(rows.data.hasMore) > 0 && (
        <p className="shrink-0 px-3 pb-2 text-xs text-amber-500">
          No key gives these rows a fixed order, so pages may repeat or skip
          rows.
        </p>
      )}
      {rows.isError && !locked ? (
        <ErrorText error={rows.error} onRetry={() => void rows.refetch()} />
      ) : data ? (
        <DataGrid
          columns={data.columns}
          rows={gridRows}
          resetKey={data}
          firstRow={page * size + 1}
          sort={sort[0]}
          onSort={locked ? undefined : toggleSort}
          onOpen={openCell}
          onToggleRow={writable ? toggleRow : undefined}
        />
      ) : (
        <InlineLoading text="Loading rows..." />
      )}
      {open && (
        <CellDialog table={table} open={open} onClose={() => setOpen(null)} />
      )}
      {exporting && (
        <ExportDialog
          source={{
            place: table,
            name: table.name,
            isView: object?.kind.endsWith("view"),
            filters,
            sort,
          }}
          onClose={() => setExporting(false)}
        />
      )}
      {reviewing && (
        <ChangesDialog
          table={table}
          changes={pending}
          onSaved={saved}
          onClose={() => setReviewing(false)}
        />
      )}
    </>
  );
}

/** What the grid shows: the rows with their changes, then the new ones. */
function shownRows(data: RowSet, staged: Staged | null): GridRow[] {
  const existing = data.rows.map((row, index): GridRow => {
    const edits = staged?.edits[index];
    const state = staged?.deleted.includes(index) ? "deleted" : undefined;
    const fixed = data.editProblem !== "";
    if (!edits) return { cells: row.cells, state, fixed };
    const changed = new Set<number>();
    const cells = row.cells.map((cell, i) => {
      const edit = edits[data.columns[i].name];
      if (!edit) return cell;
      changed.add(i);
      return toCell(edit.value);
    });
    return { cells, changed, state };
  });
  const hints = data.columns.map((c) =>
    c.nullable || c.default !== null || c.extra || c.readOnly
      ? "default"
      : "required",
  );
  const added = (staged?.added ?? []).map((row): GridRow => ({
    state: "added",
    hints,
    cells: data.columns.map(({ name }) =>
      name in row ? toCell(row[name]) : undefined,
    ),
  }));
  return [...existing, ...added];
}

function setAdded(
  staged: Staged,
  index: number,
  column: string,
  value: Value | undefined,
): Staged {
  const { [column]: _, ...rest } = staged.added[index];
  const row = value === undefined ? rest : { ...rest, [column]: value };
  return { ...staged, added: staged.added.map((r, i) => (i === index ? row : r)) };
}

/** Records an edit, or forgets it when the old value is back. */
function setEdit(
  staged: Staged,
  index: number,
  column: string,
  value: Value | undefined,
  shown: Value | undefined,
): Staged {
  const { [column]: previous, ...rest } = staged.edits[index] ?? {};
  const old = previous ? previous.old : shown;
  if (value === undefined || old === undefined) return staged;
  const row = sameValue(value, old) ? rest : { ...rest, [column]: { old, value } };
  const { [index]: _, ...others } = staged.edits;
  return {
    ...staged,
    edits: Object.keys(row).length ? { ...others, [index]: row } : others,
  };
}

interface TotalProps {
  estimate?: number | null;
  count?: number;
  counting: boolean;
  error: unknown;
  onCount: () => void;
}

/** The estimate of the database, or the exact number after it was asked for. */
function Total({
  estimate,
  count,
  counting,
  error,
  onCount,
}: TotalProps) {
  if (count !== undefined) {
    return (
      <span className="text-muted-foreground tabular-nums">
        {rowsText(count)}
      </span>
    );
  }
  return (
    <span className="flex min-w-0 items-center gap-2 text-muted-foreground tabular-nums">
      {typeof estimate === "number" && (
        <span className="max-md:hidden">About {rowsText(estimate)}</span>
      )}
      <button
        type="button"
        disabled={counting}
        onClick={onCount}
        className="underline underline-offset-4 hover:text-foreground"
      >
        {counting ? "Counting..." : "Count"}
      </button>
      {Boolean(error) && !counting && (
        <span role="alert" className="truncate text-rose-500">
          {errorMessage(error, "Counting failed.")}
        </span>
      )}
    </span>
  );
}
