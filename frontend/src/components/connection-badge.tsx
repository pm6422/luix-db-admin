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

/** The name behind a dot in the color of the connection, if it has one. */
export function ConnectionName({
  connection: { name, color },
}: {
  connection: Connection;
}) {
  return (
    <span className="flex min-w-0 items-center gap-2">
      {color && <ColorDot color={color} className="size-2" />}
      <span className="truncate">{name}</span>
    </span>
  );
}

export function ReadOnlyBadge({ connection }: { connection: Connection }) {
  return connection.readOnly ? <Badge variant="secondary">Read-only</Badge> : null;
}
