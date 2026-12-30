import { useEffect, useId, useRef, useState, type FormEvent } from "react";
import {
  BaseDialog,
  Button,
  Checkbox,
  Dialog,
  Label,
  LoadingButton,
  Select,
  SelectItem,
  SelectTrigger,
  SelectValue,
  getErrorMessage,
} from "@luixtech/ui";
import { DangerTriangleIcon as DangerTriangleBoldDuotone } from "@solar-icons/react/bold-duotone";
import { SelectList } from "@/components/select-list";
import type { Filter, Place, Sort } from "@/lib/databases";
import { download, prepareExport, type ExportFormat } from "@/lib/export";

export interface ExportSource {
  place: Place;
  /** A table or view. Without it and without sql, everything in the place. */
  name?: string;
  isView?: boolean;
  filters?: Filter[];
  sort?: Sort[];
  /** A single statement, which runs again. */
  sql?: string;
}

interface ExportDialogProps {
  source: ExportSource;
  onClose: () => void;
}

const CONTENTS = {
  both: "Structure and data",
  structure: "Structure only",
  data: "Data only",
};
const DELIMITERS = { ",": "Comma", ";": "Semicolon", "\t": "Tab" };

export function ExportDialog({ source, onClose }: ExportDialogProps) {
  const { place, name, isView, filters, sort, sql } = source;
  const single = name !== undefined || sql !== undefined;
  const [format, setFormat] = useState<ExportFormat>(single ? "csv" : "sql");
  const [content, setContent] = useState<keyof typeof CONTENTS>(
    isView ? "structure" : "both",
  );
  const [delimiter, setDelimiter] = useState<keyof typeof DELIMITERS>(",");
  const [bom, setBom] = useState(false);
  const [protect, setProtect] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const request = useRef<AbortController>(null);
  useEffect(() => () => request.current?.abort(), []);

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    event.stopPropagation();
    const controller = new AbortController();
    request.current = controller;
    setBusy(true);
    setError("");
    try {
      const { id } = await prepareExport(
        place,
        {
          format,
          name,
          filters,
          sort,
          sql,
          structure: content !== "data",
          data: content !== "structure",
          csv: { delimiter, bom, protect },
        },
        controller.signal,
      );
      download(id);
      onClose();
    } catch (failure) {
      if (controller.signal.aborted) return;
      setError(getErrorMessage(failure, "The export failed."));
      setBusy(false);
    }
  };

  const title = sql !== undefined ? "Result" : (name ?? (place.schema || place.database));
  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <BaseDialog
        title={title ? `Export ${title}` : "Export Database"}
        description={
          sql !== undefined
            ? "All rows. The statement runs again, without permission to write."
            : single
              ? undefined
              : "All tables and views, as SQL that can be run on an empty database."
        }
        size="sm"
      >
        <form onSubmit={(e) => void submit(e)} className="space-y-4">
          {error && (
            <div
              role="alert"
              className="flex items-start gap-2.5 rounded-xl border border-destructive/40 bg-destructive/10 px-3.5 py-2.5 text-xs leading-relaxed text-foreground"
            >
              <DangerTriangleBoldDuotone
                size={16}
                className="mt-0.5 shrink-0 text-destructive"
              />
              <span className="break-words whitespace-pre-wrap">{error}</span>
            </div>
          )}
          {name !== undefined && (
            <Choice
              label="Format"
              value={format}
              options={{ csv: "CSV", sql: "SQL" }}
              onChange={setFormat}
            />
          )}
          {format === "sql" ? (
            !isView && (
              <Choice
                label="Content"
                value={content}
                options={CONTENTS}
                onChange={setContent}
              />
            )
          ) : (
            <>
              <Choice
                label="Separator"
                value={delimiter}
                options={DELIMITERS}
                onChange={setDelimiter}
              />
              <Option
                label="Mark as UTF-8 for Excel"
                hint="Without it, Excel shows accents and other scripts wrongly."
                checked={bom}
                onChange={setBom}
              />
              <Option
                label="Do not run formulas"
                hint="Puts an apostrophe before text that a spreadsheet would run. This changes the values."
                checked={protect}
                onChange={setProtect}
              />
            </>
          )}
          {filters && filters.length > 0 && (format === "csv" || content !== "structure") && (
            <p className="text-xs text-amber-500">
              Only rows that match the current filter.
            </p>
          )}
          <div className="flex justify-end gap-2">
            <Button type="button" variant="ghost" onClick={onClose}>
              Cancel
            </Button>
            <LoadingButton type="submit" loading={busy} disabled={busy}>
              Export
            </LoadingButton>
          </div>
        </form>
      </BaseDialog>
    </Dialog>
  );
}

interface ChoiceProps<T extends string> {
  label: string;
  value: T;
  options: Record<T, string>;
  onChange: (value: T) => void;
}

function Choice<T extends string>({
  label,
  value,
  options,
  onChange,
}: ChoiceProps<T>) {
  const id = useId();
  return (
    <div className="flex flex-col gap-1.5">
      <Label htmlFor={id}>{label}</Label>
      <Select value={value} onValueChange={(next) => onChange(next as T)}>
        <SelectTrigger id={id} className="w-full">
          <SelectValue />
        </SelectTrigger>
        <SelectList>
          {(Object.keys(options) as T[]).map((key) => (
            <SelectItem key={key} value={key}>
              {options[key]}
            </SelectItem>
          ))}
        </SelectList>
      </Select>
    </div>
  );
}

interface OptionProps {
  label: string;
  hint: string;
  checked: boolean;
  onChange: (checked: boolean) => void;
}

function Option({ label, hint, checked, onChange }: OptionProps) {
  const id = useId();
  return (
    <div className="flex items-start gap-2">
      <Checkbox
        id={id}
        checked={checked}
        aria-describedby={`${id}-hint`}
        onCheckedChange={(next) => onChange(next === true)}
      />
      <div className="space-y-1">
        <Label htmlFor={id}>{label}</Label>
        <p id={`${id}-hint`} className="text-xs text-muted-foreground">
          {hint}
        </p>
      </div>
    </div>
  );
}
