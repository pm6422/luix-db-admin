import { cn } from "@luixtech/ui";

export function Brand({ className }: { className?: string }) {
  return (
    <img
      src="/logo-with-text.svg"
      alt="Luix DB Admin"
      draggable={false}
      className={cn("h-7 w-auto shrink-0 select-none", className)}
    />
  );
}
