import { StatusBadge, cn } from "@luixtech/ui";
import type { Connection } from "@/lib/databases";

// Without green, which means "connected".
export const COLORS: Record<string, string> = {
  "": "text-muted-foreground/70",
  red: "text-rose-500",
  amber: "text-amber-500",
  purple: "text-purple-500", // luix-style-ignore: a mark the user picks, not a status
  blue: "text-blue-500",
};

/** An upright capsule, to tell it from the round dot of a connected database. */
export function ColorMark({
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
        "inline-block h-3.5 w-1.5 shrink-0 rounded-full bg-current",
        COLORS[color] ?? COLORS[""],
        className,
      )}
    />
  );
}

/** The name behind a mark in the color of the connection, if it has one. */
export function ConnectionName({
  connection: { name, color },
}: {
  connection: Connection;
}) {
  return (
    <span className="flex min-w-0 items-center gap-2">
      {color && <ColorMark color={color} />}
      <span className="truncate">{name}</span>
    </span>
  );
}

export function ReadOnlyBadge({ connection }: { connection: Connection }) {
  return connection.readOnly ? <StatusBadge>Read-only</StatusBadge> : null;
}
