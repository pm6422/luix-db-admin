import { useId, useState, type FormEvent } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import {
  ActionIconButton,
  BaseDialog,
  Button,
  ConfirmDialog,
  Dialog,
  InlineLoading,
  Input,
  Label,
  LoadingButton,
  getErrorMessage,
  EmptyState,
} from "@luixtech/ui";
import { DangerTriangleIcon as DangerTriangleBoldDuotone } from "@solar-icons/react/bold-duotone";
import { TrashBinMinimalisticIcon as TrashBinMinimalisticLinear } from "@solar-icons/react/linear";
import { toast } from "sonner";
import { ErrorText } from "@/components/error-text";
import { ENGINE_LABELS, type EngineName } from "@/lib/databases";
import {
  savedQueriesApi,
  savedQueriesQuery,
  type SavedQuery,
} from "@/lib/queries";

interface SavedQueriesDialogProps {
  onOpen: (sql: string) => void;
  onClose: () => void;
}

export function SavedQueriesDialog({
  onOpen,
  onClose,
}: SavedQueriesDialogProps) {
  const client = useQueryClient();
  const saved = useQuery(savedQueriesQuery);
  const remove = async (query: SavedQuery) => {
    try {
      await savedQueriesApi.remove(query.id);
    } catch (error) {
      toast.error(getErrorMessage(error, "The query could not be deleted."));
    }
    await client.invalidateQueries({ queryKey: savedQueriesQuery.queryKey });
  };
  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <BaseDialog size="lg" title="Saved Queries">
        {saved.isPending && <InlineLoading text="Loading..." />}
        {saved.isError && <ErrorText error={saved.error} />}
        {saved.data?.length === 0 && (
          <EmptyState>
            Nothing saved yet
          </EmptyState>
        )}
        <ul className="max-h-[60svh] space-y-2 overflow-y-auto">
          {saved.data?.map((query) => (
            <li
              key={query.id}
              className="flex items-center gap-1 rounded-lg border border-border/60 pr-1 text-xs hover:bg-accent/50"
            >
              <button
                type="button"
                onClick={() => onOpen(query.sql)}
                className="min-w-0 flex-1 p-2 text-left"
              >
                <span className="flex gap-2">
                  <span className="truncate font-semibold">{query.name}</span>
                  <span className="shrink-0 text-muted-foreground">
                    {ENGINE_LABELS[query.engine]}
                  </span>
                </span>
                <span className="mt-1 line-clamp-2 font-mono break-all whitespace-pre-wrap text-muted-foreground">
                  {query.sql}
                </span>
              </button>
              <ConfirmDialog
                title="Delete Query"
                message={`Delete ${query.name}?`}
                confirmText="Delete"
                variant="destructive"
                onClickYes={() => remove(query)}
              >
                <ActionIconButton label={`Delete ${query.name}`}>
                  <TrashBinMinimalisticLinear />
                </ActionIconButton>
              </ConfirmDialog>
            </li>
          ))}
        </ul>
      </BaseDialog>
    </Dialog>
  );
}

interface SaveQueryDialogProps {
  engine: EngineName;
  sql: string;
  onSaved: () => void;
  onClose: () => void;
}

export function SaveQueryDialog({
  engine,
  sql,
  onSaved,
  onClose,
}: SaveQueryDialogProps) {
  const client = useQueryClient();
  const id = useId();
  const { data: saved = [] } = useQuery(savedQueriesQuery);
  const [name, setName] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const existing = saved.find((q) => q.name === name.trim());

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    setBusy(true);
    setError("");
    try {
      await savedQueriesApi.save({ id: existing?.id ?? "", name, engine, sql });
      await client.invalidateQueries({ queryKey: savedQueriesQuery.queryKey });
      toast.success("Saved");
      onSaved();
      onClose();
    } catch (failure) {
      setError(getErrorMessage(failure, "The query could not be saved."));
      setBusy(false);
    }
  };
  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <BaseDialog size="sm" title="Save Query">
        <form onSubmit={(e) => void submit(e)} className="space-y-4">
          {error && (
            <div
              role="alert"
              className="flex items-start gap-2.5 rounded-xl border border-destructive/40 bg-destructive/10 px-3.5 py-2.5 text-xs leading-relaxed text-foreground"
            >
              <DangerTriangleBoldDuotone
                size={16}
                className="mt-0.5 shrink-0 text-destructive"
              />
              <span className="break-words">{error}</span>
            </div>
          )}
          <div className="space-y-1.5">
            <Label htmlFor={id}>Name</Label>
            <Input
              id={id}
              list={`${id}-names`}
              value={name}
              onChange={(e) => setName(e.target.value)}
              autoComplete="off"
              autoFocus
              required
            />
            <datalist id={`${id}-names`}>
              {saved.map((q) => (
                <option key={q.id} value={q.name} />
              ))}
            </datalist>
          </div>
          <div className="flex justify-end gap-2">
            <Button type="button" variant="ghost" onClick={onClose}>
              Cancel
            </Button>
            <LoadingButton type="submit" loading={busy} disabled={busy}>
              {existing ? "Replace" : "Save"}
            </LoadingButton>
          </div>
        </form>
      </BaseDialog>
    </Dialog>
  );
}
