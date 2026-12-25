import { useState, type KeyboardEvent, type ReactNode } from "react";
import { useQuery } from "@tanstack/react-query";
import {
  BaseDialog,
  Button,
  Dialog,
  InlineLoading,
  Textarea,
} from "@luixtech/ui";
import { toast } from "sonner";
import { ErrorText } from "@/components/error-text";
import type { Value } from "@/lib/changes";
import {
  databaseKey,
  formatSize,
  loadCell,
  type Cell,
  type TableRef,
} from "@/lib/databases";
import { RUN_KEY } from "@/lib/platform";

/** Longer text would block the page. */
const MAX_SHOWN = 1_000_000;

export interface OpenCell {
  column: { name: string; type: string; binary?: boolean };
  /** undefined: a value of a new row that was not entered yet. */
  cell: Cell | undefined;
  rowKey: string[] | null;
  /** Missing when the value cannot be changed. */
  edit?: {
    nullable: boolean;
    /** The value can be left to the database. */
    canOmit: boolean;
    /** Receives the new value and the complete one that was shown. */
    onChange: (value: Value | undefined, shown: Value | undefined) => void;
  };
}

interface CellDialogProps {
  /** Where to load incomplete values from. Results of a query have no such place. */
  table?: TableRef;
  open: OpenCell;
  onClose: () => void;
}

const isPartial = (cell: Cell | undefined) =>
  typeof cell === "object" &&
  cell !== null &&
  (cell.kind === "truncated" || cell.size * 2 > cell.hex.length);

const toHex = (bytes: Uint8Array) =>
  Array.from(bytes, (b) => b.toString(16).padStart(2, "0")).join("");

const fromHex = (hex: string) =>
  Uint8Array.from(hex.match(/../g) ?? [], (byte) => parseInt(byte, 16));

function toValue(cell: Cell | undefined): Value | undefined {
  if (typeof cell !== "object" || cell === null) return cell;
  return cell.kind === "binary" ? { hex: cell.hex } : cell.text;
}

export function CellDialog({ table, open, onClose }: CellDialogProps) {
  const { column, cell, rowKey, edit } = open;
  const partial = isPartial(cell);
  const binary =
    typeof cell === "object" && cell !== null && cell.kind === "binary";
  const canLoad = partial && table !== undefined && rowKey !== null;
  const tooLarge =
    typeof cell === "object" && cell !== null && cell.size > MAX_SHOWN;
  const full = useQuery({
    queryKey: [
      ...databaseKey(table?.connection ?? ""),
      "cell",
      table,
      column.name,
      rowKey,
    ],
    queryFn: async (): Promise<Value> => {
      const blob = await loadCell(table!, column.name, rowKey!);
      const bytes = new Uint8Array(await blob.arrayBuffer());
      if (binary) return { hex: toHex(bytes) };
      return new TextDecoder("utf-8", { ignoreBOM: true }).decode(bytes);
    },
    enabled: canLoad && !(binary && (tooLarge || !edit)),
    staleTime: 0,
    gcTime: 0, // may be large
  });
  const complete = !partial || full.data !== undefined;
  const value = full.data === undefined ? toValue(cell) : full.data;

  const download = async () => {
    try {
      const blob = !complete
        ? await loadCell(table!, column.name, rowKey!)
        : new Blob([
            typeof value === "string" ? value : fromHex(value?.hex ?? ""),
          ]);
      const link = document.createElement("a");
      link.href = URL.createObjectURL(blob);
      link.download = `${table?.name ?? "result"}-${column.name}${binary ? ".bin" : ".txt"}`;
      link.click();
      URL.revokeObjectURL(link.href);
    } catch {
      toast.error("The value could not be loaded.");
    }
  };
  const actions = (
    <>
      {value !== null && value !== undefined && (complete || canLoad) && (
        <Button
          variant="outline"
          onClick={() => void download()}
          className="mr-auto"
        >
          Download
        </Button>
      )}
      {typeof value === "string" && (
        <Button
          variant="outline"
          onClick={() => void copy(value)}
          disabled={full.isFetching}
        >
          Copy
        </Button>
      )}
    </>
  );
  const editing = edit && complete && !tooLarge && !full.isFetching;
  const shell = (footer: ReactNode, children: ReactNode) => (
    <Dialog open onOpenChange={(isOpen) => !isOpen && onClose()}>
      <BaseDialog
        size="lg"
        title={column.name}
        description={[
          column.type,
          typeof cell === "object" && cell !== null && formatSize(cell.size),
        ]
          .filter(Boolean)
          .join(" · ")}
        footer={footer}
        className="max-h-[90dvh]"
        footerClassName="flex-wrap px-4 max-sm:gap-1.5 max-sm:[&>button]:px-3"
        closeOnOutsideClick={!editing}
      >
        {children}
      </BaseDialog>
    </Dialog>
  );

  if (editing) {
    return (
      <CellEditor
        shown={value}
        binary={binary || Boolean(column.binary)}
        edit={edit}
        actions={actions}
        shell={shell}
        onClose={onClose}
      />
    );
  }
  return shell(
    actions,
    <div className="space-y-3">
      {partial && !canLoad && (
        <p className="text-xs text-amber-500">
          {table
            ? "Only the beginning can be shown, because no key identifies this row."
            : "Results of a query contain only the beginning of long values. Open the table to see all of it."}
        </p>
      )}
      {edit && tooLarge && (
        <p className="text-xs text-amber-500">
          This value is too large to be edited here.
        </p>
      )}
      {full.isFetching && <InlineLoading text="Loading the value..." />}
      {full.isError && <ErrorText error={full.error} />}
      <pre className="max-h-[60svh] overflow-auto rounded-lg border border-border bg-muted/30 p-3 font-mono text-xs break-words whitespace-pre-wrap">
        {value === null || value === undefined ? (
          <span className="text-muted-foreground italic">
            {value === null ? "NULL" : "default"}
          </span>
        ) : typeof value === "string" ? (
          value.slice(0, MAX_SHOWN)
        ) : (
          (value.hex.match(/../g) ?? []).join(" ") + (complete ? "" : " …")
        )}
      </pre>
      {typeof value === "string" && value.length > MAX_SHOWN && (
        <p className="text-xs text-muted-foreground">
          Download the value to see all of it.
        </p>
      )}
    </div>,
  );
}

interface CellEditorProps {
  shown: Value | undefined;
  binary: boolean;
  edit: NonNullable<OpenCell["edit"]>;
  actions: ReactNode;
  shell: (footer: ReactNode, children: ReactNode) => ReactNode;
  onClose: () => void;
}

function CellEditor({
  shown,
  binary,
  edit,
  actions,
  shell,
  onClose,
}: CellEditorProps) {
  const original = typeof shown === "object" ? (shown?.hex ?? "") : (shown ?? "");
  // A text field knows only one kind of line break.
  const normal = original.replace(/\r\n?/g, "\n");
  const windows = !/(^|[^\r])\n|\r(?!\n)/.test(original) && /\r\n/.test(original);
  const mixed = normal !== original && !windows;
  const [text, setText] = useState(normal);
  // NULL or the default, until something is typed.
  const [none, setNone] = useState<"null" | "default" | null>(
    shown === null ? "null" : shown === undefined ? "default" : null,
  );
  const hex = text.replace(/\s/g, "").toLowerCase();
  const invalid = none === null && binary && !/^([0-9a-f]{2})*$/.test(hex);

  const change = (value: Value | undefined) => {
    edit.onChange(value, shown);
    onClose();
  };
  const submit = () => {
    if (invalid) return;
    if (none) return change(none === "null" ? null : undefined);
    if (binary) return change({ hex });
    if (text === normal && typeof shown === "string") return onClose();
    change(windows ? text.replace(/\n/g, "\r\n") : text);
  };
  const onKeyDown = (event: KeyboardEvent) => {
    // Enter also confirms the words of an input method.
    if (event.key !== "Enter" || event.nativeEvent.isComposing) return;
    if (event.ctrlKey || event.metaKey || (!event.shiftKey && !text.includes("\n"))) {
      event.preventDefault();
      submit();
    }
  };

  return shell(
    <>
      {actions}
      <Button variant="ghost" onClick={onClose}>
        Cancel
      </Button>
      <Button onClick={submit} disabled={invalid}>
        OK
      </Button>
    </>,
    <div className="space-y-3">
      <Textarea
        aria-label="Value"
        autoFocus
        spellCheck={false}
        value={text}
        placeholder={none === "null" ? "NULL" : none ? "default" : "empty"}
        onChange={(e) => {
          setText(e.target.value);
          setNone(null);
        }}
        onKeyDown={onKeyDown}
        className="max-h-[50svh] min-h-24 font-mono text-xs"
      />
      <div className="flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
        {edit.nullable && (
          <Button
            size="sm"
            variant={none === "null" ? "secondary" : "outline"}
            aria-pressed={none === "null"}
            onClick={() => {
              setText("");
              setNone("null");
            }}
          >
            NULL
          </Button>
        )}
        {edit.canOmit && (
          <Button
            size="sm"
            variant={none === "default" ? "secondary" : "outline"}
            aria-pressed={none === "default"}
            onClick={() => {
              setText("");
              setNone("default");
            }}
          >
            Default
          </Button>
        )}
        {none !== null && (
          <Button size="sm" variant="outline" onClick={() => setNone(null)}>
            Empty
          </Button>
        )}
        <span>
          {invalid ? (
            <span className="text-rose-500">
              Please enter bytes in hexadecimal, e.g. 00 ff
            </span>
          ) : binary ? (
            "Bytes in hexadecimal"
          ) : text.includes("\n") ? (
            <span className="pointer-coarse:hidden">{RUN_KEY}: OK</span>
          ) : (
            <span className="pointer-coarse:hidden">
              Enter: OK · Shift+Enter: new line
            </span>
          )}
        </span>
      </div>
      {mixed && (
        <p className="text-xs text-amber-500">
          This text mixes different line breaks. After a change all of them
          become \n.
        </p>
      )}
    </div>,
  );
}

async function copy(text: string) {
  try {
    await navigator.clipboard.writeText(text);
    toast.success("Copied");
  } catch {
    // Browsers allow it only over HTTPS and on localhost.
    toast.error("The browser does not allow copying here.");
  }
}
