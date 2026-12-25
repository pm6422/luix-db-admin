/** The key that runs a query, or confirms a text of several lines: Command on Apple devices, Control elsewhere. */
export const RUN_KEY = /Mac|iPhone|iPad/.test(navigator.userAgent)
  ? "⌘Enter"
  : "Ctrl+Enter";
