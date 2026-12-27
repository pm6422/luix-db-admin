import {
  useEffect,
  useImperativeHandle,
  useRef,
  useState,
  type Ref,
  type RefObject,
} from "react";
import { createPortal } from "react-dom";
import {
  CheckReadIcon as CheckReadLinear,
  CopyIcon as CopyLinear,
} from "@solar-icons/react/linear";
import { cn, copyText } from "@luixtech/ui";
import { toast } from "sonner";
import type { Cell } from "@/lib/databases";

export interface CopyCellHandle {
  /** Copies the value of a cell, and shows it there. */
  copy: (element: HTMLElement) => void;
}

interface CopyCellProps {
  ref: Ref<CopyCellHandle>;
  /** Contains the cells, which have a `data-cell` attribute. */
  scroller: RefObject<HTMLDivElement | null>;
  /** Finds the value for a `data-cell` attribute. */
  valueOf: (cell: string) => Cell | undefined;
}

interface Target {
  element: HTMLElement;
  /** Keeps the button in view when the end of the cell is not. */
  right: number;
}

/**
 * One button for the whole grid, which moves to the cell under the mouse. It keeps its own state,
 * so moving the mouse does not draw the grid again.
 */
export function CopyCell({ ref, scroller, valueOf }: CopyCellProps) {
  const [target, setTarget] = useState<Target | null>(null);
  const [copied, setCopied] = useState(false);
  const timer = useRef(0);
  const current = useRef<HTMLElement>(null);

  const moveTo = (element: HTMLElement | null) => {
    if (element === current.current) return;
    current.current = element;
    window.clearTimeout(timer.current);
    setCopied(false);
    if (!element || !scroller.current) return setTarget(null);
    const view = scroller.current.getBoundingClientRect();
    const hidden =
      element.getBoundingClientRect().right - view.left - scroller.current.clientWidth;
    setTarget({ element, right: Math.max(hidden, 0) + 4 });
  };

  useEffect(() => {
    const grid = scroller.current;
    if (!grid) return;
    const over = (event: PointerEvent) => {
      if (event.pointerType === "touch") return;
      moveTo((event.target as Element).closest<HTMLElement>("[data-cell]"));
    };
    const leave = () => moveTo(null);
    grid.addEventListener("pointerover", over);
    grid.addEventListener("pointerleave", leave);
    return () => {
      grid.removeEventListener("pointerover", over);
      grid.removeEventListener("pointerleave", leave);
      window.clearTimeout(timer.current);
    };
    // They use only refs and setters.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const copy = async (element: HTMLElement) => {
    const value = valueOf(element.dataset.cell ?? "");
    if (typeof value !== "string") {
      if (value) toast.info("Open this value to copy all of it.");
      return;
    }
    if (!(await copyText(value))) {
      toast.error("Copying failed");
      return;
    }
    moveTo(element);
    setCopied(true);
    window.clearTimeout(timer.current);
    timer.current = window.setTimeout(() => {
      setCopied(false);
      if (!element.matches(":hover")) moveTo(null);
    }, 1200);
  };
  useImperativeHandle(ref, () => ({ copy: (element) => void copy(element) }));

  if (!target) return null;
  // Longer values are incomplete here, so they are copied from the dialog.
  const value = valueOf(target.element.dataset.cell ?? "");
  if (typeof value !== "string" || value === "") return null;
  return createPortal(
    <button
      type="button"
      tabIndex={-1}
      title="Copy"
      aria-label="Copy value"
      // The grid keeps the focus for its keys.
      onMouseDown={(event) => event.preventDefault()}
      onClick={() => void copy(target.element)}
      style={{ right: target.right }}
      className={cn(
        "absolute top-1/2 flex size-6 -translate-y-1/2 items-center justify-center rounded-md bg-accent text-muted-foreground hover:text-foreground",
        copied && "text-emerald-500 hover:text-emerald-500",
      )}
    >
      {copied ? <CheckReadLinear size={14} /> : <CopyLinear size={14} />}
    </button>,
    target.element,
  );
}
