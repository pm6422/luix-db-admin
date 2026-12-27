import { useQuery, useQueryClient } from "@tanstack/react-query";
import {
  BaseDialog,
  Button,
  cn,
  ConfirmDialog,
  Dialog,
  InlineLoading,
  getErrorMessage,
} from "@luixtech/ui";
import { toast } from "sonner";
import { ErrorText } from "@/components/error-text";
import { countRows } from "@/components/query-results";
import { type CurrentUser } from "@/lib/api";
import { useAuth } from "@/lib/auth-context";
import { clearHistory, historyQuery, type HistoryEntry } from "@/lib/queries";

const SOURCES: Record<HistoryEntry["source"], string> = {
  editor: "",
  row_edit: "Row edit",
  create_database: "New database",
  drop_database: "Deleted database",
};

const STATUS = {
  ok: "text-emerald-500",
  failed: "text-rose-500",
  cancelled: "text-amber-500",
};

interface HistoryDialogProps {
  connection: string;
  onOpen: (sql: string) => void;
  onClose: () => void;
}

export function HistoryDialog({
  connection,
  onOpen,
  onClose,
}: HistoryDialogProps) {
  const client = useQueryClient();
  const { user } = useAuth();
  const history = useQuery(historyQuery(connection));
  const clear = async () => {
    try {
      await clearHistory(connection);
      await client.invalidateQueries({
        queryKey: historyQuery(connection).queryKey,
      });
    } catch (error) {
      toast.error(getErrorMessage(error, "The history could not be cleared."));
    }
  };
  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <BaseDialog
        size="lg"
        className="max-h-[90dvh]"
        title="History"
        description="Your latest 100 executions on this connection"
        footer={
          history.data?.length ? (
            <ConfirmDialog
              title="Clear History"
              message="Delete your whole history of this connection?"
              confirmText="Clear"
              variant="destructive"
              onClickYes={clear}
            >
              <Button variant="outline">Clear</Button>
            </ConfirmDialog>
          ) : undefined
        }
      >
        {history.isPending && <InlineLoading text="Loading..." />}
        {history.isError && <ErrorText error={history.error} />}
        {history.data?.length === 0 && (
          <p className="py-6 text-center text-sm text-muted-foreground">
            Nothing yet
          </p>
        )}
        <ul className="max-h-[60svh] space-y-2 overflow-y-auto">
          {history.data?.map((entry) => (
            <li key={entry.id}>
              <button
                type="button"
                aria-label="Open in the editor"
                onClick={() => onOpen(entry.sql)}
                className="w-full min-w-0 rounded-lg border border-border/60 p-2 text-left text-xs hover:bg-accent/50"
              >
                <span className="flex flex-wrap gap-x-3 text-muted-foreground tabular-nums">
                  <span>{formatTime(entry.createdAt, user)}</span>
                  <span className={cn("font-semibold", STATUS[entry.status])}>
                    {entry.status}
                  </span>
                  {entry.database && <span>{entry.database}</span>}
                  <span>{SOURCES[entry.source]}</span>
                  <span className="ml-auto">
                    {countRows(entry.rows)} · {entry.durationMs} ms
                  </span>
                </span>
                <span className="mt-1 line-clamp-3 font-mono break-all whitespace-pre-wrap">
                  {entry.sql}
                </span>
                {entry.error && (
                  <span className="mt-1 line-clamp-2 text-rose-500">
                    {entry.error}
                  </span>
                )}
              </button>
            </li>
          ))}
        </ul>
      </BaseDialog>
    </Dialog>
  );
}

function formatTime(value: string, user: CurrentUser): string {
  const zone = user.timeZoneId || undefined;
  const time = new Date(value);
  if (user.timeFormatId === "12H") {
    return time.toLocaleString("en-US", { timeZone: zone });
  }
  // Swedish writes dates like ISO 8601.
  return time.toLocaleString("sv-SE", { timeZone: zone });
}
