import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import {
  BaseDialog,
  Button,
  Dialog,
  InlineLoading,
  LoadingButton,
} from "@luixtech/ui";
import { ErrorText } from "@/components/error-text";
import type { Change } from "@/lib/changes";
import type { TableRef } from "@/lib/databases";
import { applyChanges, previewChanges } from "@/lib/queries";

interface ChangesDialogProps {
  table: TableRef;
  changes: Change[];
  onSaved: () => void;
  onClose: () => void;
}

/** Shows the statements before they run. */
export function ChangesDialog({
  table,
  changes,
  onSaved,
  onClose,
}: ChangesDialogProps) {
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<unknown>();
  const preview = useQuery({
    queryKey: ["changes", table, changes],
    queryFn: () => previewChanges(table, changes),
    staleTime: 0,
    gcTime: 0,
  });
  const save = async () => {
    setSaving(true);
    setError(undefined);
    try {
      await applyChanges(table, changes);
      onSaved();
    } catch (failure) {
      setError(failure);
      setSaving(false);
    }
  };
  return (
    <Dialog open onOpenChange={(open) => !open && !saving && onClose()}>
      <BaseDialog
        size="lg"
        className="max-h-[90dvh]"
        title="Save Changes"
        description="All of these statements take effect, or none."
        footer={
          <>
            <Button variant="ghost" onClick={onClose} disabled={saving}>
              Cancel
            </Button>
            <LoadingButton
              loading={saving}
              disabled={!preview.data || saving}
              onClick={() => void save()}
            >
              Save
            </LoadingButton>
          </>
        }
      >
        {preview.isPending && <InlineLoading text="Loading..." />}
        {preview.isError && <ErrorText error={preview.error} />}
        {preview.data && (
          <pre className="max-h-[50svh] overflow-auto rounded-lg border border-border bg-muted/30 p-3 font-mono text-xs break-words whitespace-pre-wrap">
            {preview.data
              .map((s) => (s.length > 5000 ? `${s.slice(0, 5000)}…` : s) + ";")
              .join("\n")}
          </pre>
        )}
        {error !== undefined && <ErrorText error={error} />}
      </BaseDialog>
    </Dialog>
  );
}
