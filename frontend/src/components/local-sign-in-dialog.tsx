import { useState, type FormEvent } from "react";
import {
  BaseDialog,
  Dialog,
  Input,
  Label,
  LoadingButton,
  getErrorMessage,
} from "@luixtech/ui";
import { authApi } from "@/lib/api";

interface LocalSignInDialogProps {
  onSignedIn: () => void;
  onClose: () => void;
}

export function LocalSignInDialog({
  onSignedIn,
  onClose,
}: LocalSignInDialogProps) {
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);

  const submit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    setError(null);
    setSubmitting(true);
    try {
      await authApi.login({
        username: String(data.get("username")).trim(),
        password: String(data.get("password")),
      });
      onSignedIn();
    } catch (err) {
      setError(getErrorMessage(err, "Signing in failed. Please try again."));
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <BaseDialog size="sm" title="Sign In">
        <form onSubmit={submit} className="space-y-4">
          <div className="space-y-1.5">
            <Label htmlFor="username">Username</Label>
            <Input
              id="username"
              name="username"
              autoComplete="username"
              autoCapitalize="none"
              autoFocus
              required
            />
          </div>
          <div className="space-y-1.5">
            <Label htmlFor="password">Password</Label>
            <Input
              id="password"
              name="password"
              type="password"
              autoComplete="current-password"
              required
            />
          </div>
          {error && (
            <p role="alert" className="text-sm font-medium text-rose-500">
              {error}
            </p>
          )}
          <LoadingButton type="submit" loading={submitting} className="w-full">
            Sign In
          </LoadingButton>
        </form>
      </BaseDialog>
    </Dialog>
  );
}
