import { useEffect } from "react";

interface Unsaved {
  /** What would be lost, as a question's first sentence. */
  message: string;
  /** Also lost when the page is left, not only when the tab is closed. */
  leave: boolean;
}

const entries = new Map<string, Unsaved>();

/** Registers what a tab would lose; null when there is nothing. */
export function useUnsaved(tab: string, message: string | null, leave: boolean) {
  useEffect(() => {
    if (message === null) return;
    entries.set(tab, { message, leave });
    return () => void entries.delete(tab);
  }, [tab, message, leave]);
}

export const unsavedInTab = (tab: string) => entries.get(tab)?.message;

export const losesOnLeave = () => [...entries.values()].some((e) => e.leave);
