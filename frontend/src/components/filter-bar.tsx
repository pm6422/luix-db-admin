import { useState, type FormEvent } from "react";
import {
  ActionIconButton,
  Button,
  Input,
  Select,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@luixtech/ui";
import {
  AddCircleIcon as AddCircleLinear,
  CloseCircleIcon as CloseCircleLinear,
} from "@solar-icons/react/linear";
import { SelectList } from "@/components/select-list";
import type { Column, Filter, FilterOp } from "@/lib/databases";

const OPERATORS: Record<FilterOp, string> = {
  eq: "=",
  ne: "≠",
  lt: "<",
  le: "≤",
  gt: ">",
  ge: "≥",
  contains: "contains",
  null: "is NULL",
  not_null: "is not NULL",
};

const needsValue = (op: FilterOp) => op !== "null" && op !== "not_null";

interface FilterBarProps {
  columns: Column[];
  filters: Filter[];
  onApply: (filters: Filter[]) => void;
}

export function FilterBar({ columns, filters, onApply }: FilterBarProps) {
  const empty: Filter = { column: columns[0]?.name ?? "", op: "eq", value: "" };
  const [draft, setDraft] = useState<Filter[]>(
    filters.length ? filters : [empty],
  );
  const change = (index: number, values: Partial<Filter>) =>
    setDraft(draft.map((f, i) => (i === index ? { ...f, ...values } : f)));

  const submit = (event: FormEvent) => {
    event.preventDefault();
    onApply(draft);
  };
  return (
    <form
      onSubmit={submit}
      className="shrink-0 space-y-2 border-t border-border/60 p-2 sm:px-3"
    >
      {draft.map((filter, index) => (
        <div key={index} className="flex max-w-3xl items-center gap-1.5">
          <Select
            value={filter.column}
            onValueChange={(column) => change(index, { column })}
          >
            <SelectTrigger
              aria-label="Column"
              size="sm"
              className="w-32 min-w-0 text-xs sm:w-48"
            >
              <SelectValue />
            </SelectTrigger>
            <SelectList>
              {columns.map((c) => (
                <SelectItem key={c.name} value={c.name}>
                  {c.name}
                </SelectItem>
              ))}
            </SelectList>
          </Select>
          <Select
            value={filter.op}
            onValueChange={(op: FilterOp) => change(index, { op })}
          >
            <SelectTrigger
              aria-label="Condition"
              size="sm"
              className="shrink-0 text-xs"
            >
              <SelectValue />
            </SelectTrigger>
            <SelectList>
              {Object.entries(OPERATORS).map(([op, label]) => (
                <SelectItem key={op} value={op}>
                  {label}
                </SelectItem>
              ))}
            </SelectList>
          </Select>
          {needsValue(filter.op) && (
            <Input
              aria-label="Value"
              value={filter.value}
              onChange={(e) => change(index, { value: e.target.value })}
              className="h-8 min-w-0 flex-1 text-xs"
            />
          )}
          <ActionIconButton
            label="Remove condition"
            onClick={() => setDraft(draft.filter((_, i) => i !== index))}
          >
            <CloseCircleLinear />
          </ActionIconButton>
        </div>
      ))}
      <div className="flex gap-1.5">
        <Button type="submit" size="sm">
          Apply
        </Button>
        <Button
          type="button"
          size="sm"
          variant="outline"
          onClick={() => setDraft([...draft, empty])}
        >
          <AddCircleLinear size={16} />
          Condition
        </Button>
        {filters.length > 0 && (
          <Button
            type="button"
            size="sm"
            variant="ghost"
            onClick={() => {
              setDraft([empty]);
              onApply([]);
            }}
          >
            Clear
          </Button>
        )}
      </div>
    </form>
  );
}
