import { Badge, cn } from "@luixtech/ui";
import type { Connection } from "@/lib/databases";

export const COLORS: Record<string, string> = {
  "": "bg-muted-foreground/40",
  red: "bg-rose-500",
  amber: "bg-amber-500",
  green: "bg-emerald-500",
  blue: "bg-blue-500",
};

export function ColorDot({
  color,
  className,
}: {
  color: string;
  className?: string;
}) {
  return (
    <span
      aria-hidden="true"
      className={cn(
        "inline-block size-2.5 shrink-0 rounded-full",
        COLORS[color] ?? COLORS[""],
        className,
      )}
    />
  );
}

const NAME_COLORS: Record<string, string> = {
  red: "bg-rose-500/15 text-rose-600 dark:text-rose-400",
  amber: "bg-amber-500/15 text-amber-600 dark:text-amber-400",
  green: "bg-emerald-500/15 text-emerald-600 dark:text-emerald-400",
  blue: "bg-blue-500/15 text-blue-600 dark:text-blue-400",
};

/** The name on its color. A dot would look like a second status. */
export function ConnectionName({
  connection: { name, color },
}: {
  connection: Connection;
}) {
  const tint = NAME_COLORS[color];
  return (
    <span className={cn("block truncate", tint && "rounded-md px-1.5 py-0.5", tint)}>
      {name}
    </span>
  );
}

/** Whether the last request reached the database. */
export function StatusDot({ connected }: { connected: boolean }) {
  return (
    <span
      title={connected ? "Connected" : "Not connected"}
      className={cn(
        "size-2 shrink-0 rounded-full",
        connected
          ? "bg-emerald-500 shadow-[0_0_8px_2px] shadow-emerald-500/60"
          : "bg-rose-500 shadow-[0_0_8px_2px] shadow-rose-500/60",
      )}
    />
  );
}

export function ReadOnlyBadge({ connection }: { connection: Connection }) {
  return connection.readOnly ? <Badge variant="secondary">Read-only</Badge> : null;
}
