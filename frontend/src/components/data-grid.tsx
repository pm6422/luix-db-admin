import {
  useEffect,
  useMemo,
  useRef,
  useState,
  type KeyboardEvent,
  type PointerEvent,
} from "react";
import { useVirtualizer } from "@tanstack/react-virtual";
import { cn } from "@luixtech/ui";
import {
  ArrowDownIcon as ArrowDownLinear,
  ArrowUpIcon as ArrowUpLinear,
  KeyMinimalisticIcon as KeyMinimalisticLinear,
  TrashBinMinimalisticIcon as TrashBinMinimalisticLinear,
  UndoLeftIcon as UndoLeftLinear,
} from "@solar-icons/react/linear";
import { CopyCell, type CopyCellHandle } from "@/components/copy-cell";
import { formatSize, type Cell, type Sort } from "@/lib/databases";

const ROW_HEIGHT = 30;
const MAX_SHOWN = 200;

export interface GridColumn {
  name: string;
  type: string;
  comment?: string;
  primaryKey?: boolean;
}

export interface GridRow {
  /** undefined: not entered yet, so the database decides. */
  cells: Array<Cell | undefined>;
  /** Changes that are not saved yet. */
  state?: "added" | "deleted";
  changed?: Set<number>;
  /** Cannot be marked for deletion. */
  fixed?: boolean;
  /** Shown for missing values. */
  hints?: string[];
}

interface DataGridProps {
  columns: GridColumn[];
  rows: GridRow[];
  firstRow?: number;
  sort?: Sort;
  onSort?: (column: string) => void;
  onOpen: (row: number, column: number) => void;
  /** Marks a row for deletion, or takes the mark back. */
  onToggleRow?: (row: number) => void;
  /** The grid scrolls to the top when this changes. */
  resetKey?: unknown;
  className?: string;
}

/** Shows rows. Only visible ones are in the page, so large pages stay fast. */
export function DataGrid({
  columns,
  rows,
  firstRow = 1,
  sort,
  onSort,
  onOpen,
  onToggleRow,
  resetKey,
  className,
}: DataGridProps) {
  const scroller = useRef<HTMLDivElement>(null);
  const copyCell = useRef<CopyCellHandle>(null);
  const [selected, setSelected] = useState<[row: number, column: number]>();
  const virtual = useVirtualizer({
    count: rows.length,
    getScrollElement: () => scroller.current,
    estimateSize: () => ROW_HEIGHT,
    overscan: 10,
    scrollPaddingStart: 40, // the header
  });
  // Widths stay while values are edited.
  // eslint-disable-next-line react-hooks/exhaustive-deps
  const template = useMemo(() => columnWidths(columns, rows), [columns, resetKey]);

  // New rows start at the top, but keep the horizontal position.
  useEffect(() => {
    setSelected(undefined);
    scroller.current?.scrollTo({ top: 0 });
  }, [resetKey]);

  const added = rows.at(-1)?.state === "added" ? rows.length : 0;
  useEffect(() => {
    if (added) virtual.scrollToIndex(added - 1);
  }, [added, virtual]);

  // A double click is hard on a touch screen, so one tap is enough there.
  const press = (event: PointerEvent, row: number, column: number) => {
    setSelected([row, column]);
    if (event.pointerType === "touch") onOpen(row, column);
  };

  const move = (event: KeyboardEvent) => {
    if (event.target !== scroller.current || rows.length === 0) return;
    const [row, column] = selected ?? [0, 0];
    const steps: Record<string, [number, number]> = {
      ArrowUp: [-1, 0],
      ArrowDown: [1, 0],
      ArrowLeft: [0, -1],
      ArrowRight: [0, 1],
    };
    if (event.key === "Enter" && selected) {
      event.preventDefault();
      onOpen(row, column);
    } else if (event.key.toLowerCase() === "c" && (event.ctrlKey || event.metaKey)) {
      const cell = scroller.current.querySelector<HTMLElement>("[data-selected]");
      // Marked text is copied by the browser.
      if (!cell || !getSelection()?.isCollapsed) return;
      event.preventDefault();
      copyCell.current?.copy(cell);
    } else if (steps[event.key] && !event.ctrlKey && !event.metaKey) {
      event.preventDefault();
      const [down, right] = selected ? steps[event.key] : [0, 0];
      const next: [number, number] = [
        Math.min(Math.max(row + down, 0), rows.length - 1),
        Math.min(Math.max(column + right, 0), columns.length - 1),
      ];
      setSelected(next);
      virtual.scrollToIndex(next[0]);
      requestAnimationFrame(() =>
        scroller.current
          ?.querySelector("[data-selected]")
          ?.scrollIntoView({ block: "nearest", inline: "nearest" }),
      );
    }
  };

  return (
    <div
      ref={scroller}
      tabIndex={0}
      onKeyDown={move}
      aria-label="Rows"
      className={cn(
        "grid-scrollbar overflow-auto border-t border-border/60 text-xs",
        className ?? "min-h-0 flex-1",
      )}
    >
      <div role="table" className="w-max min-w-full">
        <div
          role="row"
          className="sticky top-0 z-20 grid border-b border-border bg-background"
          style={{ gridTemplateColumns: template }}
        >
          <div className="sticky left-0 z-10 bg-background" />
          {columns.map((column, index) => (
            <button
              key={index}
              type="button"
              role="columnheader"
              disabled={!onSort}
              title={[column.name, column.type, column.comment]
                .filter(Boolean)
                .join("\n")}
              aria-sort={
                sort?.column === column.name
                  ? sort.desc
                    ? "descending"
                    : "ascending"
                  : undefined
              }
              onClick={() => onSort?.(column.name)}
              className="min-w-0 border-l border-border/40 px-2 py-1 text-left enabled:hover:bg-accent/50"
            >
              <span className="flex items-center gap-1 font-semibold">
                {column.primaryKey && (
                  <KeyMinimalisticLinear
                    size={12}
                    className="shrink-0 text-amber-500"
                  />
                )}
                <span className="truncate">{column.name}</span>
                {sort?.column === column.name &&
                  (sort.desc ? (
                    <ArrowDownLinear size={12} className="shrink-0" />
                  ) : (
                    <ArrowUpLinear size={12} className="shrink-0" />
                  ))}
              </span>
              <span className="block truncate font-mono text-[10px] text-muted-foreground">
                {column.type || "any"}
              </span>
            </button>
          ))}
        </div>
        <div className="relative" style={{ height: virtual.getTotalSize() }}>
          {virtual.getVirtualItems().map((item) => {
            const row = rows[item.index];
            return (
              <div
                key={item.index}
                role="row"
                className={cn(
                  "group absolute inset-x-0 top-0 grid border-b border-border/40 hover:bg-accent/40",
                  row.state === "added" && "bg-emerald-500/10",
                  row.state === "deleted" && "bg-rose-500/10 line-through",
                )}
                style={{
                  gridTemplateColumns: template,
                  height: ROW_HEIGHT,
                  transform: `translateY(${item.start}px)`,
                }}
              >
                <RowNumber
                  label={
                    row.state === "added" ? "new" : String(firstRow + item.index)
                  }
                  state={row.state}
                  onToggle={
                    onToggleRow && !row.fixed
                      ? () => onToggleRow(item.index)
                      : undefined
                  }
                />
                {row.cells.map((cell, column) => {
                  const isSelected =
                    selected?.[0] === item.index && selected[1] === column;
                  return (
                    <div
                      key={column}
                      role="cell"
                      data-cell={`${item.index}:${column}`}
                      data-selected={isSelected || undefined}
                      onPointerUp={(event) => press(event, item.index, column)}
                      onDoubleClick={() => onOpen(item.index, column)}
                      className={cn(
                        "relative flex min-w-0 scroll-ml-14 items-center border-l border-border/40 px-2",
                        row.changed?.has(column) && "bg-amber-500/15",
                        isSelected &&
                          "bg-blue-500/10 ring-1 ring-blue-500 ring-inset",
                      )}
                    >
                      <CellText cell={cell} hint={row.hints?.[column]} />
                    </div>
                  );
                })}
              </div>
            );
          })}
        </div>
        {rows.length === 0 && (
          <p className="sticky left-0 w-fit p-4 text-muted-foreground">
            No rows
          </p>
        )}
        <CopyCell
          ref={copyCell}
          scroller={scroller}
          valueOf={(cell) => {
            const [row, column] = cell.split(":").map(Number);
            return rows[row]?.cells[column];
          }}
        />
      </div>
    </div>
  );
}

interface RowNumberProps {
  label: string;
  state?: GridRow["state"];
  onToggle?: () => void;
}

function RowNumber({ label, state, onToggle }: RowNumberProps) {
  const className =
    "sticky left-0 z-10 flex items-center justify-end bg-background px-2 text-muted-foreground/60 tabular-nums select-none";
  if (!onToggle) return <div className={className}>{label}</div>;
  const Icon = state === "deleted" ? UndoLeftLinear : TrashBinMinimalisticLinear;
  const action =
    state === "deleted"
      ? `Keep row ${label}`
      : state === "added"
        ? "Remove the new row"
        : `Delete row ${label}`;
  return (
    <button
      type="button"
      title={action}
      aria-label={action}
      onClick={onToggle}
      className={cn(
        className,
        "group/number hover:text-rose-500 focus-visible:text-rose-500",
        state === "added" && "text-emerald-500",
        state === "deleted" && "text-rose-500",
      )}
    >
      <span className="group-hover/number:hidden">{label}</span>
      <Icon size={14} className="hidden group-hover/number:block" />
    </button>
  );
}

/** Always plain text: the value may come from anywhere. */
function CellText({ cell, hint }: { cell: Cell | undefined; hint?: string }) {
  if (cell === undefined) {
    return (
      <span
        className={cn(
          "truncate italic",
          hint === "required" ? "text-amber-500" : "text-muted-foreground/50",
        )}
      >
        {hint}
      </span>
    );
  }
  if (cell === null) {
    return <span className="text-muted-foreground/50 italic">NULL</span>;
  }
  if (typeof cell !== "string" && cell.kind === "binary") {
    return (
      <span className="truncate font-mono text-blue-500">
        {formatSize(cell.size)} · {cell.hex.slice(0, 32)}
      </span>
    );
  }
  const text = typeof cell === "string" ? cell : cell.text;
  if (text === "") {
    return <span className="text-muted-foreground/50 italic">empty</span>;
  }
  return (
    <span className="truncate font-mono whitespace-pre">
      {text.slice(0, MAX_SHOWN).replace(/\r\n|\r|\n/g, "↵")}
      {(typeof cell !== "string" || text.length > MAX_SHOWN) && "…"}
    </span>
  );
}

/** Column widths from the first rows, wide enough for typical values. */
function columnWidths(columns: GridColumn[], rows: GridRow[]): string {
  const widths = columns.map((column, i) => {
    const lengths = rows.slice(0, 50).map(({ cells }) => {
      const cell = cells[i];
      if (cell === null || cell === undefined) return 4;
      return typeof cell === "string" ? cell.length : 40;
    });
    const longest = Math.max(
      column.name.length + 3,
      column.type.length * 0.85,
      ...lengths,
    );
    return `${Math.round(Math.min(Math.max(longest * 7.4 + 20, 70), 340))}px`;
  });
  return `56px ${widths.join(" ")}`;
}
