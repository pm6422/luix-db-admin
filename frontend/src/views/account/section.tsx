import type { ReactNode } from "react";
import { Separator } from "@luixtech/ui";

export function AccountSection({
  title,
  description,
  children,
}: {
  title: string;
  description: string;
  children: ReactNode;
}) {
  return (
    <section className="space-y-6">
      <div className="space-y-1">
        <h2 className="text-xl sm:text-2xl font-black tracking-tight text-foreground">
          {title}
        </h2>
        <p className="text-xs md:text-sm text-muted-foreground">
          {description}
        </p>
      </div>
      <Separator />
      {children}
    </section>
  );
}
