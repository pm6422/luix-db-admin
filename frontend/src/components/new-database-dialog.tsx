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
import { toast } from "sonner";
import { overviewQuery } from "@/lib/databases";
import { createDatabase } from "@/lib/queries";

interface NewDatabaseDialogProps {
  connection: string;
  onCreated: (name: string) => void;
  onClose: () => void;
}

export function NewDatabaseDialog({
  connection,
  onCreated,
  onClose,
}: NewDatabaseDialogProps) {
  const client = useQueryClient();
  const id = useId();
  const [name, setName] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    event.stopPropagation();
    setBusy(true);
    setError("");
    try {
      await createDatabase(connection, name);
      await client.invalidateQueries({
        queryKey: overviewQuery(connection).queryKey,
      });
      toast.success(`Created ${name}`);
      onCreated(name);
      onClose();
    } catch (failure) {
      setError(getErrorMessage(failure, "The database could not be created."));
      setBusy(false);
    }
  };
  return (
    <Dialog open onOpenChange={(open) => !open && !busy && onClose()}>
      <BaseDialog
        title="New Database"
        description="With the default settings of the server. For others, run CREATE DATABASE in a query."
        size="sm"
      >
        <form onSubmit={(e) => void submit(e)} className="space-y-4">
          <div className="space-y-1.5">
            <Label htmlFor={id}>Name</Label>
            <Input
              className="font-mono" // some system fonts cut off underscores in input fields
              id={id}
              value={name}
              onChange={(e) => setName(e.target.value)}
              autoCapitalize="none"
              autoComplete="off"
              autoFocus
              required
            />
          </div>
          {error && (
            <p role="alert" className="text-sm break-words text-rose-500">
              {error}
            </p>
          )}
          <div className="flex justify-end gap-2">
            <Button type="button" variant="ghost" onClick={onClose}>
              Cancel
            </Button>
            <LoadingButton type="submit" loading={busy} disabled={busy}>
              Create
            </LoadingButton>
          </div>
        </form>
      </BaseDialog>
    </Dialog>
  );
}
