import { useId, useState, type FormEvent } from "react";
import { useQueryClient } from "@tanstack/react-query";
import {
  BaseDialog,
  Button,
  Dialog,
  Input,
  Label,
  LoadingButton,
  getErrorMessage,
} from "@luixtech/ui";
import { DangerTriangleIcon as DangerTriangleBoldDuotone } from "@solar-icons/react/bold-duotone";
import { toast } from "sonner";
import { errorCode } from "@/lib/api";
import { databaseKey, overviewQuery } from "@/lib/databases";
import { dropDatabase } from "@/lib/queries";

interface DropDatabaseDialogProps {
  connection: string;
  name: string;
  onDropped: () => void;
  onClose: () => void;
}

export function DropDatabaseDialog({
  connection,
  name,
  onDropped,
  onClose,
}: DropDatabaseDialogProps) {
  const client = useQueryClient();
  const id = useId();
  const [typed, setTyped] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [inUse, setInUse] = useState(false);

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    event.stopPropagation();
    setBusy(true);
    setError("");
    try {
      await dropDatabase(connection, name, inUse);
    } catch (failure) {
      setInUse(errorCode(failure) === "IN_USE");
      setError(getErrorMessage(failure, "The database could not be deleted."));
      setBusy(false);
      return;
    }
    toast.success(`Deleted ${name}`);
    onDropped();
    onClose();
    // A new database with the same name must not show the old tables.
    client.removeQueries({
      queryKey: databaseKey(connection),
      predicate: ({ queryKey }) => {
        const place = queryKey[3] as string | { database?: string } | undefined;
        return (typeof place === "object" ? place.database : place) === name;
      },
    });
    void client.invalidateQueries({
      queryKey: overviewQuery(connection).queryKey,
    });
  };
  return (
    <Dialog open onOpenChange={(open) => !open && !busy && onClose()}>
      <BaseDialog
        title="Delete Database"
        description="Deletes all its tables and data. This cannot be undone."
        size="sm"
      >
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
              <span className="break-words whitespace-pre-wrap">{error}</span>
            </div>
          )}
          <div className="space-y-1.5">
            <Label htmlFor={id} className="block leading-normal break-words">
              Enter <span className="font-mono text-rose-500">{name}</span> to
              confirm
            </Label>
            <Input
              className="font-mono" // some system fonts cut off underscores in input fields
              id={id}
              value={typed}
              onChange={(e) => setTyped(e.target.value)}
              autoCapitalize="none"
              autoComplete="off"
              spellCheck={false}
              autoFocus
            />
          </div>
          {inUse && (
            <p className="text-sm text-amber-500">
              Another program still uses it. You can disconnect it and delete
              the database anyway.
            </p>
          )}
          <div className="flex justify-end gap-2">
            <Button
              type="button"
              variant="ghost"
              disabled={busy}
              onClick={onClose}
            >
              Cancel
            </Button>
            <LoadingButton
              type="submit"
              variant="destructive"
              loading={busy}
              disabled={busy || typed !== name}
            >
              {inUse ? "Disconnect and Delete" : "Delete"}
            </LoadingButton>
          </div>
        </form>
      </BaseDialog>
    </Dialog>
  );
}
