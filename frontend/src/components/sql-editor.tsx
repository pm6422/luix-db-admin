import { useEffect, useRef, type RefObject } from "react";
import { closeCompletion } from "@codemirror/autocomplete";
import { MySQL, PostgreSQL, sql, SQLite } from "@codemirror/lang-sql";
import { HighlightStyle, syntaxHighlighting } from "@codemirror/language";
import { Compartment, EditorState, Prec } from "@codemirror/state";
import { EditorView, keymap } from "@codemirror/view";
import { tags } from "@lezer/highlight";
import { basicSetup } from "codemirror";
import type { EngineName } from "@/lib/databases";

const DIALECTS = { postgres: PostgreSQL, mysql: MySQL, sqlite: SQLite };

/** Only colors of the theme, which follow light and dark. */
const theme = EditorView.theme({
  "&": { height: "100%", backgroundColor: "transparent", fontSize: "13px" },
  "&.cm-focused": { outline: "none" },
  ".cm-scroller": { fontFamily: "var(--font-mono, monospace)" },
  ".cm-content": { caretColor: "var(--foreground)" },
  ".cm-cursor": { borderLeftColor: "var(--foreground)" },
  ".cm-gutters": {
    // Long lines scroll below the numbers.
    backgroundColor: "var(--background)",
    color: "var(--muted-foreground)",
    border: "none",
  },
  ".cm-activeLine, .cm-activeLineGutter": {
    backgroundColor: "color-mix(in oklab, var(--accent) 40%, transparent)",
  },
  "&.cm-focused > .cm-scroller > .cm-selectionLayer .cm-selectionBackground, .cm-selectionBackground":
    {
      backgroundColor:
        "color-mix(in oklab, var(--color-blue-500) 30%, transparent)",
    },
  ".cm-tooltip, .cm-panels": {
    backgroundColor: "var(--popover)",
    color: "var(--popover-foreground)",
    border: "1px solid var(--border)",
  },
  // Below dialogs
  ".cm-tooltip": { zIndex: 40 },
  ".cm-tooltip-autocomplete ul li[aria-selected]": {
    backgroundColor: "var(--accent)",
    color: "var(--accent-foreground)",
  },
});

const colors = HighlightStyle.define([
  { tag: tags.keyword, color: "var(--color-blue-500)" },
  { tag: [tags.string, tags.special(tags.string)], color: "var(--color-emerald-500)" },
  { tag: [tags.number, tags.bool, tags.null], color: "var(--color-amber-500)" },
  { tag: tags.comment, color: "var(--muted-foreground)", fontStyle: "italic" },
]);

export interface SqlEditorHandle {
  /** The selected text, or everything, and the line where it starts. */
  read: () => { sql: string; line: number };
  replace: (sql: string) => void;
}

interface SqlEditorProps {
  handle: RefObject<SqlEditorHandle | null>;
  engine: EngineName;
  /** Columns by table, for completion. */
  schema?: Record<string, string[]>;
  initial: string;
  onChange: (sql: string) => void;
  onRun: () => void;
}

export function SqlEditor({
  handle,
  engine,
  schema,
  initial,
  onChange,
  onRun,
}: SqlEditorProps) {
  const parent = useRef<HTMLDivElement>(null);
  const view = useRef<EditorView>(null);
  const language = useRef(new Compartment());
  const callbacks = useRef({ onChange, onRun });
  useEffect(() => {
    callbacks.current = { onChange, onRun };
  });

  useEffect(() => {
    const editor = new EditorView({
      parent: parent.current!,
      state: EditorState.create({
        doc: initial,
        extensions: [
          Prec.highest(
            keymap.of([
              {
                key: "Mod-Enter",
                run: (editor) => {
                  closeCompletion(editor);
                  callbacks.current.onRun();
                  return true;
                },
              },
            ]),
          ),
          basicSetup,
          // Scrolling sideways is tedious on a phone.
          matchMedia("(max-width: 767px)").matches ? EditorView.lineWrapping : [],
          language.current.of(sql({ dialect: DIALECTS[engine] })),
          theme,
          syntaxHighlighting(colors),
          EditorView.contentAttributes.of({
            "aria-label": "SQL",
            autocapitalize: "off",
          }),
          EditorView.updateListener.of((update) => {
            if (update.docChanged) {
              callbacks.current.onChange(update.state.doc.toString());
            }
          }),
        ],
      }),
    });
    view.current = editor;
    handle.current = {
      read: () => {
        const { doc, selection } = editor.state;
        const { from, to, empty } = selection.main;
        return empty
          ? { sql: doc.toString(), line: 1 }
          : { sql: doc.sliceString(from, to), line: doc.lineAt(from).number };
      },
      replace: (text) =>
        editor.dispatch({
          changes: { from: 0, to: editor.state.doc.length, insert: text },
        }),
    };
    editor.focus();
    return () => {
      handle.current = null;
      editor.destroy();
    };
    // The text belongs to the editor once it exists.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [engine]);

  useEffect(() => {
    view.current?.dispatch({
      effects: language.current.reconfigure(
        sql({ dialect: DIALECTS[engine], schema: schema ?? {} }),
      ),
    });
  }, [engine, schema]);

  return <div ref={parent} className="h-full min-h-0" />;
}
