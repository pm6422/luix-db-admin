import { useState, type FormEvent } from "react";
import { useSearchParams } from "react-router-dom";
import {
  AuthErrorBanner,
  Button,
  Input,
  Label,
  LoadingButton,
} from "@luixtech/ui";
import { authApi, errorMessage, type AuthConfig } from "@/lib/api";

const ERROR_MESSAGES = {
  access_denied: "This account is not allowed to use this application.",
  account_disabled: "This account no longer has access.",
  provider_unavailable:
    "The identity provider is unavailable right now. Please try again shortly.",
};

interface SignInPageProps {
  config: AuthConfig;
  onSignedIn: () => void;
}

export function SignInPage({ config, onSignedIn }: SignInPageProps) {
  const [params] = useSearchParams();

  return (
    <main className="flex min-h-svh flex-col items-center justify-center gap-6 bg-[radial-gradient(60%_50%_at_50%_30%,var(--accent),transparent)] p-4">
      <div className="flex flex-col items-center gap-3 text-center">
        <img src="/logo.svg" alt="" className="size-16" />
        <h1 className="text-2xl font-bold tracking-tight">Luix DB Admin</h1>
        <p className="text-sm text-muted-foreground">
          PostgreSQL, MySQL and SQLite in your browser
        </p>
      </div>
      <AuthErrorBanner
        errorCode={params.get("error")}
        messages={ERROR_MESSAGES}
      />
      <div className="w-full max-w-sm rounded-2xl border border-border bg-card p-5 shadow-sm sm:p-6">
        {config.mode === "local" ? (
          <LocalForm onSignedIn={onSignedIn} />
        ) : (
          <Button asChild className="w-full">
            <a href={config.oidcLoginUrl ?? ""}>Sign In with SSO</a>
          </Button>
        )}
      </div>
    </main>
  );
}

function LocalForm({ onSignedIn }: { onSignedIn: () => void }) {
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
      setError(errorMessage(err, "Signing in failed. Please try again."));
    } finally {
      setSubmitting(false);
    }
  };

  return (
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
  );
}
