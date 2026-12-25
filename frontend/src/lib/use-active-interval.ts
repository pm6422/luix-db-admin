import { useEffect, useEffectEvent } from "react";

const IDLE_AFTER = 10 * 60_000;

/**
 * Calls back regularly while the page is visible and in use. It stops when nobody is there, because
 * every request extends the session, which has to end on an abandoned computer.
 */
export function useActiveInterval(callback: () => void, milliseconds: number) {
  const tick = useEffectEvent(callback);

  useEffect(() => {
    let lastUse = Date.now();
    const used = () => {
      lastUse = Date.now();
    };
    const events = ["pointermove", "pointerdown", "keydown", "wheel"] as const;
    for (const event of events) {
      window.addEventListener(event, used, { passive: true });
    }
    const timer = setInterval(() => {
      if (!document.hidden && Date.now() - lastUse < IDLE_AFTER) tick();
    }, milliseconds);
    return () => {
      clearInterval(timer);
      for (const event of events) window.removeEventListener(event, used);
    };
  }, [milliseconds]);
}
