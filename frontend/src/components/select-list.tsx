import type { ComponentProps } from "react";
import { cn, SelectContent } from "@luixtech/ui";

/** The options of a select. Opens below it if there is room, and shows a scrollbar when it is long. */
export function SelectList({
  className,
  ...props
}: ComponentProps<typeof SelectContent>) {
  return (
    <SelectContent
      position="popper"
      align="start"
      collisionPadding={8}
      className={cn(
        "select-list max-h-[min(20rem,var(--radix-select-content-available-height))] max-w-[calc(100vw-1rem)]",
        className,
      )}
      {...props}
    />
  );
}
