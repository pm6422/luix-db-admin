import type { ReactNode } from "react";
import { useQuery } from "@tanstack/react-query";
import { InlineLoading } from "@luixtech/ui";
import { ErrorText } from "@/components/error-text";
import { tableQuery, type TableDetails, type TableRef } from "@/lib/databases";

interface DetailsProps {
  table: TableRef;
  children: (details: TableDetails) => ReactNode;
}

function Details({ table, children }: DetailsProps) {
  const details = useQuery(tableQuery(table));
  if (details.isPending) return <InlineLoading text="Loading structure..." />;
  if (details.isError) {
    return (
      <ErrorText
        error={details.error}
        onRetry={() => void details.refetch()}
      />
    );
  }
  return children(details.data);
}

export function DdlView({ table }: { table: TableRef }) {
  return (
    <Details table={table}>
      {({ ddl }) => (
        <div className="space-y-3 p-3">
          {ddl.note && (
            <p className="text-xs text-muted-foreground">{ddl.note}</p>
          )}
          {ddl.sql && (
            <pre className="overflow-x-auto rounded-lg border border-border bg-muted/30 p-3 font-mono text-xs">
              {ddl.sql}
            </pre>
          )}
        </div>
      )}
    </Details>
  );
}

export function StructureView({ table }: { table: TableRef }) {
  return (
    <Details table={table}>
      {(t) => (
        <div className="space-y-6 p-3">
          {t.comment && (
            <p className="text-sm text-muted-foreground">{t.comment}</p>
          )}
          <Section
            title="Columns"
            head={["Name", "Type", "Nullable", "Default", "Details", "Comment"]}
            rows={t.columns.map((c) => [
              c.name,
              c.type || "any",
              c.nullable ? "yes" : "no",
              c.default ?? "",
              [c.primaryKey && "Primary key", c.extra].filter(Boolean).join(", "),
              c.comment ?? "",
            ])}
          />
          <Section
            title="Indexes"
            head={["Name", "Columns", "Kind", "Condition"]}
            rows={t.indexes.map((i) => [
              i.name,
              i.columns.join(", "),
              i.primary ? "Primary key" : i.unique ? "Unique" : "Index",
              i.where ?? "",
            ])}
          />
          <Section
            title="Foreign keys"
            head={["Name", "Columns", "References", "On update", "On delete"]}
            rows={t.foreignKeys.map((f) => [
              f.name,
              f.columns.join(", "),
              `${f.refSchema && f.refSchema !== (table.schema || table.database) ? `${f.refSchema}.` : ""}${f.refTable}${f.refColumns.length ? ` (${f.refColumns.join(", ")})` : ""}`,
              f.onUpdate,
              f.onDelete,
            ])}
          />
          <Section
            title="Checks"
            head={["Name", "Definition"]}
            rows={t.checks.map((c) => [c.name, c.definition])}
          />
        </div>
      )}
    </Details>
  );
}

interface SectionProps {
  title: string;
  head: string[];
  rows: string[][];
}

function Section({ title, head, rows }: SectionProps) {
  if (rows.length === 0) return null;
  return (
    <section className="space-y-2">
      <h2 className="text-sm font-semibold">{title}</h2>
      <div className="overflow-x-auto rounded-lg border border-border">
        <table className="w-full text-xs">
          <thead>
            <tr className="border-b border-border text-left text-muted-foreground">
              {head.map((label) => (
                <th key={label} className="px-3 py-2 font-medium">
                  {label}
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {rows.map((row, i) => (
              <tr key={i} className="border-b border-border/40 last:border-0">
                {row.map((value, j) => (
                  <td
                    key={j}
                    className="max-w-96 px-3 py-2 font-mono break-words"
                  >
                    {value}
                  </td>
                ))}
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </section>
  );
}
